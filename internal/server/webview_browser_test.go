package server

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
)

// The legacy WebView flex-gap probe has to actually detect missing flex gap
// and the .no-flex-gap fallback margins have to restore spacing.  This test
// drives a real headless Chrome over CDP; it is skipped when Chrome is absent.

type cdpPage struct {
	ctx    context.Context
	cancel context.CancelFunc
	conn   *websocket.Conn
	nextID int
}

func findChromeBinary() string {
	if p := os.Getenv("CHROME_BIN"); p != "" {
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	for _, p := range []string{
		"/Applications/Google Chrome.app/Contents/MacOS/Google Chrome",
		"/Applications/Chromium.app/Contents/MacOS/Chromium",
		"/Applications/Microsoft Edge.app/Contents/MacOS/Microsoft Edge",
	} {
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	for _, name := range []string{"google-chrome", "google-chrome-stable", "chromium", "chromium-browser"} {
		if p, err := exec.LookPath(name); err == nil {
			return p
		}
	}
	return ""
}

func freeLocalPort(t *testing.T) int {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	return l.Addr().(*net.TCPAddr).Port
}

func startHeadlessChrome(t *testing.T) int {
	t.Helper()
	bin := findChromeBinary()
	if bin == "" {
		t.Skip("Chrome/Chromium not found; skipping browser behavior test")
	}
	port := freeLocalPort(t)
	var out bytes.Buffer
	cmd := exec.Command(bin,
		"--headless=new",
		fmt.Sprintf("--remote-debugging-port=%d", port),
		"--user-data-dir="+t.TempDir(),
		"--no-first-run",
		"--disable-default-apps",
		"--hide-scrollbars",
		"--window-size=1280,800",
		"about:blank",
	)
	cmd.Stdout = &out
	cmd.Stderr = &out
	if err := cmd.Start(); err != nil {
		t.Fatalf("start chrome: %v", err)
	}
	t.Cleanup(func() {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
	})
	client := &http.Client{Timeout: 400 * time.Millisecond}
	deadline := time.Now().Add(12 * time.Second)
	for time.Now().Before(deadline) {
		resp, err := client.Get(fmt.Sprintf("http://127.0.0.1:%d/json/version", port))
		if err == nil {
			resp.Body.Close()
			if resp.StatusCode == http.StatusOK {
				return port
			}
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatalf("headless chrome did not start on port %d:\n%s", port, out.String())
	return 0
}

func newCDPPage(t *testing.T, port int) *cdpPage {
	t.Helper()
	req, err := http.NewRequest(http.MethodPut, fmt.Sprintf("http://127.0.0.1:%d/json/new?about:blank", port), nil)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("create chrome target: %v", err)
	}
	defer resp.Body.Close()
	var info struct {
		WebSocketDebuggerURL string `json:"webSocketDebuggerUrl"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&info); err != nil || info.WebSocketDebuggerURL == "" {
		t.Fatalf("chrome target websocket missing: err=%v info=%+v", err, info)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	conn, _, err := websocket.Dial(ctx, info.WebSocketDebuggerURL, nil)
	if err != nil {
		cancel()
		t.Fatalf("dial chrome devtools: %v", err)
	}
	p := &cdpPage{ctx: ctx, cancel: cancel, conn: conn}
	t.Cleanup(func() {
		_ = conn.Close(websocket.StatusNormalClosure, "done")
		cancel()
	})
	p.call(t, "Page.enable", nil)
	p.call(t, "Runtime.enable", nil)
	return p
}

func (p *cdpPage) call(t *testing.T, method string, params map[string]any) map[string]any {
	t.Helper()
	p.nextID++
	msg := map[string]any{"id": p.nextID, "method": method}
	if params != nil {
		msg["params"] = params
	}
	raw, _ := json.Marshal(msg)
	if err := p.conn.Write(p.ctx, websocket.MessageText, raw); err != nil {
		t.Fatalf("cdp write %s: %v", method, err)
	}
	for {
		_, data, err := p.conn.Read(p.ctx)
		if err != nil {
			t.Fatalf("cdp read %s: %v", method, err)
		}
		var m map[string]any
		if err := json.Unmarshal(data, &m); err != nil {
			continue
		}
		id, ok := m["id"].(float64)
		if !ok || int(id) != p.nextID {
			continue // event
		}
		if e, ok := m["error"]; ok {
			t.Fatalf("cdp %s error: %v", method, e)
		}
		res, _ := m["result"].(map[string]any)
		return res
	}
}

func (p *cdpPage) addInitScript(t *testing.T, source string) {
	t.Helper()
	p.call(t, "Page.addScriptToEvaluateOnNewDocument", map[string]any{"source": source})
}

func (p *cdpPage) eval(t *testing.T, expr string) any {
	t.Helper()
	res := p.call(t, "Runtime.evaluate", map[string]any{
		"expression":    expr,
		"returnByValue": true,
		"awaitPromise":  true,
	})
	if ex, ok := res["exceptionDetails"]; ok {
		t.Fatalf("js exception for %q: %v", expr, ex)
	}
	obj, _ := res["result"].(map[string]any)
	return obj["value"]
}

func (p *cdpPage) evalJSON(t *testing.T, expr string, out any) {
	t.Helper()
	v := p.eval(t, "JSON.stringify("+expr+")")
	s, ok := v.(string)
	if !ok {
		t.Fatalf("evalJSON(%s): non-string result %#v", expr, v)
	}
	if err := json.Unmarshal([]byte(s), out); err != nil {
		t.Fatalf("evalJSON(%s): %v (raw %s)", expr, err, s)
	}
}

func (p *cdpPage) waitFor(t *testing.T, expr string) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	var last any
	for time.Now().Before(deadline) {
		last = p.eval(t, expr)
		if b, ok := last.(bool); ok && b {
			return
		}
		time.Sleep(80 * time.Millisecond)
	}
	t.Fatalf("timeout waiting for %q (last=%#v)", expr, last)
}

func (p *cdpPage) navigate(t *testing.T, url string) {
	t.Helper()
	p.call(t, "Page.navigate", map[string]any{"url": url})
}

// legacyGapSim makes the page's probe see a 1px child-to-child distance, which
// is what a Chromium < 84 flex container without gap support reports.
const legacyGapSim = `(function () {
  var orig = Element.prototype.getBoundingClientRect;
  Element.prototype.getBoundingClientRect = function () {
    var r = orig.apply(this, arguments);
    var p = this.parentNode;
    if (p && p.style && /gap:\s*1px/.test(p.style.cssText || '') &&
        p.children && p.children.length === 2 && p.children[1] === this) {
      return {left: r.left - 1, top: r.top, right: r.right - 1, bottom: r.bottom,
              width: r.width, height: r.height, x: r.x - 1, y: r.y};
    }
    return r;
  };
})();`

const disableRealGaps = `(function () {
  var s = document.createElement('style');
  s.id = 'legacy-gap-off';
  // transition:none 必须一起加：prefers-reduced-motion 下 style.css 给
  // * 设了 transition-duration:.01ms，而 transition-property 默认是 all，
  // gap 会从 4px 开始过渡，紧接着读到的计算值仍是 4px。
  s.textContent = '*{gap:0 !important;row-gap:0 !important;column-gap:0 !important;transition:none !important;}';
  document.head.appendChild(s);
  var els = document.querySelectorAll('*');
  for (var i = 0; i < els.length; i++) {
    els[i].style.setProperty('gap', '0px', 'important');
    els[i].style.setProperty('row-gap', '0px', 'important');
    els[i].style.setProperty('column-gap', '0px', 'important');
  }
  return true;
})();`

type gapResult struct {
	Gap       float64 `json:"gap"`
	Count     int     `json:"count"`
	Parent    string  `json:"parent"`
	ColumnGap string  `json:"columnGap"`
	RowGap    string  `json:"rowGap"`
}

func assertGapsDisabled(t *testing.T, what string, got gapResult) {
	t.Helper()
	if got.ColumnGap != "0px" || got.RowGap != "0px" {
		t.Fatalf("%s: gap simulation did not zero %s: columnGap=%q rowGap=%q", what, got.Parent, got.ColumnGap, got.RowGap)
	}
}

func assertGap(t *testing.T, what string, got gapResult, want float64) {
	t.Helper()
	if got.Count < 2 {
		t.Fatalf("%s (%s): expected at least 2 visible children, got %d", what, got.Parent, got.Count)
	}
	if diff := got.Gap - want; diff < -0.8 || diff > 0.8 {
		t.Fatalf("%s (%s): gap=%vpx, want ~%vpx (computed columnGap=%s rowGap=%s)", what, got.Parent, got.Gap, want, got.ColumnGap, got.RowGap)
	}
}

func TestLegacyFlexGapProbeAndFallbackBehavior(t *testing.T) {
	port := startHeadlessChrome(t)
	_, ts, _ := newTestServer(t)
	postJSON(t, ts, "/api/start", map[string]any{"started": true})
	postJSON(t, ts, "/api/pause", map[string]any{"paused": false})
	postJSON(t, ts, "/api/view", map[string]any{"view": "task3"})
	initGroup := `try{localStorage.setItem('ic_group','2');}catch(e){}`

	// 1. Normal engine: gap is supported, probe must NOT add no-flex-gap.
	normal := newCDPPage(t, port)
	normal.addInitScript(t, initGroup)
	normal.navigate(t, ts.URL+"/student.html")
	normal.waitFor(t, `!!document.querySelector('.task.active#task3') && !!document.querySelector('#task3 .task-actions button[data-act="save"]')`)
	if cls, _ := normal.eval(t, `document.documentElement.className`).(string); strings.Contains(cls, "no-flex-gap") {
		t.Fatalf("normal browser wrongly flagged no-flex-gap: %q", cls)
	}
	var normalTabs gapResult
	normal.evalJSON(t, `(function(){
	  var k=Array.prototype.filter.call(document.querySelectorAll('.topbar .tabs > *'),function(e){return getComputedStyle(e).display!=='none';});
	  var p=k[0].parentNode, cs=getComputedStyle(p);
	  var sel=p.tagName.toLowerCase()+(p.id?'#'+p.id:'')+(p.className?'.'+String(p.className).trim().split(/\s+/).join('.'):'');
	  return {gap:k[1].getBoundingClientRect().left-k[0].getBoundingClientRect().right, count:k.length, parent:sel, columnGap:cs.columnGap, rowGap:cs.rowGap};
	})()`, &normalTabs)
	assertGap(t, "normal student topbar tabs", normalTabs, 4)

	// 2. Simulated old engine (no flex gap): student topbar + task-actions spacing recovers.
	legacyStudent := newCDPPage(t, port)
	legacyStudent.addInitScript(t, legacyGapSim)
	legacyStudent.addInitScript(t, initGroup)
	legacyStudent.navigate(t, ts.URL+"/student.html")
	legacyStudent.waitFor(t, `!!document.querySelector('.task.active#task3') && !!document.querySelector('#task3 .task-actions button[data-act="save"]')`)
	if cls, _ := legacyStudent.eval(t, `document.documentElement.className`).(string); !strings.Contains(cls, "no-flex-gap") {
		t.Fatalf("no-flex-gap was not added under simulated old engine: %q", cls)
	}
	legacyStudent.eval(t, disableRealGaps)
	var tabs gapResult
	legacyStudent.evalJSON(t, `(function(){
	  var k=Array.prototype.filter.call(document.querySelectorAll('.topbar .tabs > *'),function(e){return getComputedStyle(e).display!=='none';});
	  var p=k[0].parentNode, cs=getComputedStyle(p);
	  var sel=p.tagName.toLowerCase()+(p.id?'#'+p.id:'')+(p.className?'.'+String(p.className).trim().split(/\s+/).join('.'):'');
	  return {gap:k[1].getBoundingClientRect().left-k[0].getBoundingClientRect().right, count:k.length, parent:sel, columnGap:cs.columnGap, rowGap:cs.rowGap};
	})()`, &tabs)
	assertGapsDisabled(t, "legacy student topbar tabs", tabs)
	assertGap(t, "legacy student topbar tabs", tabs, 4)
	var actions gapResult
	legacyStudent.evalJSON(t, `(function(){
	  var k=Array.prototype.filter.call(document.querySelectorAll('#task3 .task-actions > *'),function(e){return getComputedStyle(e).display!=='none';});
	  var p=k[0].parentNode, cs=getComputedStyle(p);
	  var sel=p.tagName.toLowerCase()+(p.id?'#'+p.id:'')+(p.className?'.'+String(p.className).trim().split(/\s+/).join('.'):'');
	  return {gap:k[1].getBoundingClientRect().left-k[0].getBoundingClientRect().right, count:k.length, parent:sel, columnGap:cs.columnGap, rowGap:cs.rowGap};
	})()`, &actions)
	assertGapsDisabled(t, "legacy student task-actions", actions)
	assertGap(t, "legacy student task-actions", actions, 14)

	// 3. task1.html (辨光) inside simulated old engine: pfootmid fallback spacing recovers.
	legacyTask1 := newCDPPage(t, port)
	legacyTask1.addInitScript(t, legacyGapSim)
	legacyTask1.navigate(t, ts.URL+"/assets/task1.html?mini=1")
	legacyTask1.waitFor(t, `document.readyState==='complete' && !!document.querySelector('.pfootmid .lock')`)
	if cls, _ := legacyTask1.eval(t, `document.documentElement.className`).(string); !strings.Contains(cls, "no-flex-gap") {
		t.Fatalf("task1 no-flex-gap was not added under simulated old engine: %q", cls)
	}
	legacyTask1.eval(t, disableRealGaps)
	var task1Gap gapResult
	legacyTask1.evalJSON(t, `(function(){
	  var k=Array.prototype.filter.call(document.querySelectorAll('.pfootmid > *'),function(e){return getComputedStyle(e).display!=='none';});
	  var p=k[0].parentNode, cs=getComputedStyle(p);
	  var sel=p.tagName.toLowerCase()+(p.id?'#'+p.id:'')+(p.className?'.'+String(p.className).trim().split(/\s+/).join('.'):'');
	  return {gap:k[1].getBoundingClientRect().left-k[0].getBoundingClientRect().right, count:k.length, parent:sel, columnGap:cs.columnGap, rowGap:cs.rowGap};
	})()`, &task1Gap)
	assertGapsDisabled(t, "legacy task1 pfootmid", task1Gap)
	assertGap(t, "legacy task1 pfootmid", task1Gap, 10)

	// 4. task3.html (通电) inside simulated old engine: page still boots without the
	// removed in-page title/status, and the enlarged 16:9 frame stays inside the viewport.
	legacyTask3 := newCDPPage(t, port)
	legacyTask3.addInitScript(t, legacyGapSim)
	legacyTask3.navigate(t, ts.URL+"/assets/task3.html?mini=1")
	legacyTask3.waitFor(t, `document.readyState==='complete' && !!document.querySelector('.bar #resetBtn')`)
	if cls, _ := legacyTask3.eval(t, `document.documentElement.className`).(string); !strings.Contains(cls, "no-flex-gap") {
		t.Fatalf("task3 no-flex-gap was not added under simulated old engine: %q", cls)
	}
	legacyTask3.eval(t, disableRealGaps)
	var task3Layout struct {
		ResetVisible bool    `json:"resetVisible"`
		RemovedNodes int     `json:"removedNodes"`
		Left         float64 `json:"left"`
		Top          float64 `json:"top"`
		Width        float64 `json:"width"`
		Height       float64 `json:"height"`
		VW           float64 `json:"vw"`
		VH           float64 `json:"vh"`
		ScrollW      float64 `json:"scrollW"`
		ScrollH      float64 `json:"scrollH"`
	}
	legacyTask3.evalJSON(t, `(function(){
	  var r=document.getElementById('resetBtn').getBoundingClientRect();
	  var f=document.querySelector('.frame').getBoundingClientRect();
	  return {
	    resetVisible: r.width>0 && r.height>0 && getComputedStyle(document.getElementById('resetBtn')).display!=='none',
	    removedNodes: document.querySelectorAll('.ttl, .foot, #status, .status').length,
	    left: f.left, top: f.top, width: f.width, height: f.height,
	    vw: innerWidth, vh: innerHeight,
	    scrollW: document.documentElement.scrollWidth, scrollH: document.documentElement.scrollHeight
	  };
	})()`, &task3Layout)
	if !task3Layout.ResetVisible {
		t.Fatal("task3 reset button is not visible under simulated old engine")
	}
	if task3Layout.RemovedNodes != 0 {
		t.Fatalf("task3 still renders removed title/status nodes: %d", task3Layout.RemovedNodes)
	}
	if ratio := task3Layout.Width / task3Layout.Height; ratio < 16.0/9-0.02 || ratio > 16.0/9+0.02 {
		t.Fatalf("task3 frame aspect ratio = %.4f, want 16:9", ratio)
	}
	if task3Layout.Left < -0.5 || task3Layout.Top < -0.5 ||
		task3Layout.Left+task3Layout.Width > task3Layout.VW+0.5 ||
		task3Layout.Top+task3Layout.Height > task3Layout.VH+0.5 {
		t.Fatalf("task3 frame overflows viewport: %+v", task3Layout)
	}
	if task3Layout.ScrollW > task3Layout.VW+0.5 || task3Layout.ScrollH > task3Layout.VH+0.5 {
		t.Fatalf("task3 page scrolls: %+v", task3Layout)
	}
	if cx, cy := task3Layout.Left+task3Layout.Width/2, task3Layout.Top+task3Layout.Height/2; cx < task3Layout.VW/2-1.5 || cx > task3Layout.VW/2+1.5 ||
		cy < task3Layout.VH/2-1.5 || cy > task3Layout.VH/2+1.5 {
		t.Fatalf("task3 frame is not centered: center=(%.1f,%.1f) viewport=(%.1f,%.1f) layout=%+v", cx, cy, task3Layout.VW, task3Layout.VH, task3Layout)
	}

}
