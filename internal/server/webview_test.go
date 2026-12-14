package server

import (
	"context"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/Kangaro0o/AI_Lession/web"
	"github.com/coder/websocket"
)

// 学生端平板曾出现分块/错位渲染（大面积 backdrop-filter + 固定背景 + iframe/WebGL
// 共用合成层时 Android WebView 的栅格化异常），以及 WebSocket 半开连接时收不到
// 暂停/切任务推送。以下测试锁住这两类修复，防止回退。

func readWebAsset(t *testing.T, name string) string {
	t.Helper()
	b, err := web.FS.ReadFile(name)
	if err != nil {
		t.Fatalf("read %s: %v", name, err)
	}
	return string(b)
}

var (
	cssCommentRe     = regexp.MustCompile(`(?s)/\*.*?\*/`)
	cssBackdropRe    = regexp.MustCompile(`(?i)(?:-webkit-)?backdrop-filter\s*:\s*([^;}]+)`)
	cssFixedBgRe     = regexp.MustCompile(`(?i)background-attachment\s*:\s*([^;}]+)`)
	cssInsetPropRe   = regexp.MustCompile(`(?i)(?:^|[;{\s])inset\s*:`)
	teacherOnlySelRe = regexp.MustCompile(`^(?:body\.teacher|\.t-|\.t1loading|\.concept-card|\.ans-banner|\.home-|\.cast-|\.dlg-|\.group-pop|\.saves-|\.annot-|#sec1\b|#ansBanner1\b)`)
)

// selectorBefore returns the selector list of the CSS rule containing declIdx.
func selectorBefore(css string, declIdx int) string {
	open := strings.LastIndex(css[:declIdx], "{")
	if open < 0 {
		return ""
	}
	prev := strings.LastIndexAny(css[:open], "{}")
	return strings.TrimSpace(css[prev+1 : open])
}

func assertTeacherScopedDecl(t *testing.T, file, kind, sel string) {
	t.Helper()
	for _, part := range strings.Split(sel, ",") {
		part = strings.TrimSpace(part)
		if part == "" || teacherOnlySelRe.MatchString(part) {
			continue
		}
		t.Fatalf("%s: %s declaration reaches student page via selector %q (scope it to body.teacher)", file, kind, part)
	}
}

func TestStudentPagesHaveNoWebViewCompositingHazards(t *testing.T) {
	// Pages loaded directly by student.html or inside its iframes must not use
	// backdrop-filter or fixed-attachment backgrounds.
	studentPages := []string{
		"student.html",
		"assets/earth.html",
		"assets/task1.html",
		"assets/task3.html",
		"assets/task4.html",
	}
	for _, name := range studentPages {
		css := cssCommentRe.ReplaceAllString(readWebAsset(t, name), "")
		if m := cssBackdropRe.FindStringSubmatch(css); m != nil && !strings.EqualFold(strings.TrimSpace(m[1]), "none") {
			t.Fatalf("%s still uses backdrop-filter (%s)", name, strings.TrimSpace(m[0]))
		}
		if m := cssFixedBgRe.FindStringSubmatch(css); m != nil && strings.Contains(strings.ToLower(m[1]), "fixed") {
			t.Fatalf("%s still uses background-attachment:fixed", name)
		}
		if cssInsetPropRe.MatchString(css) {
			t.Fatalf("%s still uses CSS inset shorthand (old Android WebView ignores it; pause overlay would not cover)", name)
		}
	}

	// style.css is shared with the teacher page.  Any remaining blur / fixed
	// background there must be explicitly scoped to the teacher page.
	css := cssCommentRe.ReplaceAllString(readWebAsset(t, "assets/style.css"), "")
	if cssInsetPropRe.MatchString(css) {
		t.Fatal("assets/style.css still uses CSS inset shorthand (old Chromium ignores it)")
	}
	for _, loc := range cssBackdropRe.FindAllStringSubmatchIndex(css, -1) {
		val := css[loc[2]:loc[3]]
		if strings.EqualFold(strings.TrimSpace(val), "none") {
			continue
		}
		sel := selectorBefore(css, loc[0])
		assertTeacherScopedDecl(t, "assets/style.css", "backdrop-filter", sel)
	}
	for _, loc := range cssFixedBgRe.FindAllStringSubmatchIndex(css, -1) {
		val := css[loc[2]:loc[3]]
		if !strings.Contains(strings.ToLower(val), "fixed") {
			continue
		}
		sel := selectorBefore(css, loc[0])
		assertTeacherScopedDecl(t, "assets/style.css", "background-attachment:fixed", sel)
	}
	// The student page itself must also not build fixed full-screen overlays
	// from inline styles.
	if strings.Contains(readWebAsset(t, "student.html"), "backdrop-filter") {
		t.Fatal("student.html contains backdrop-filter")
	}
}

func TestStudentSyncDoesNotDependOnWebSocketDelivery(t *testing.T) {
	js := readWebAsset(t, "assets/student.js")

	pollStart := strings.Index(js, "function pollState()")
	pollEnd := strings.Index(js, "function handleState(st)")
	if pollStart < 0 || pollEnd <= pollStart {
		t.Fatal("cannot locate pollState() in student.js")
	}
	poll := js[pollStart:pollEnd]
	if regexp.MustCompile(`if\s*\(\s*wsOk\s*\)\s*\{\s*schedulePoll`).MatchString(poll) {
		t.Fatal("pollState() skips HTTP fetch while wsOk is true; a half-open WebSocket freezes the tablet")
	}
	for _, want := range []string{
		"fetch('/api/state'",
		"schedulePoll(wsOk ? 5000 : 2000)",
		"applyAnnotFromState(st)",
	} {
		if !strings.Contains(poll, want) {
			t.Fatalf("pollState() missing HTTP fallback piece %q", want)
		}
	}

	// WebSocket open must pull state over HTTP immediately, and heartbeats must
	// close a silent/half-open socket so polling/annotations resume.
	onopenStart := strings.Index(js, "sock.onopen = function ()")
	if onopenStart < 0 {
		t.Fatal("cannot locate sock.onopen in student.js")
	}
	onopenEnd := strings.Index(js[onopenStart:], "sock.onmessage")
	if onopenEnd < 0 {
		t.Fatal("cannot locate sock.onmessage in student.js")
	}
	onopen := js[onopenStart : onopenStart+onopenEnd]
	if !strings.Contains(onopen, "pollState()") {
		t.Fatal("sock.onopen does not immediately pollState()")
	}
	for _, want := range []string{
		"ws.send('ping')",
		"Date.now() - wsLastMsg <= 25000",
		"pollState()",
	} {
		if !strings.Contains(js, want) {
			t.Fatalf("student.js missing WebSocket heartbeat/fallback piece %q", want)
		}
	}
	if !strings.Contains(js, "cv.style.visibility = annotStrokes.length ? 'visible' : 'hidden'") {
		t.Fatal("student.js should hide the empty full-screen annotation canvas")
	}
	if !strings.Contains(js, "no-flex-gap") {
		t.Fatal("student.js should detect legacy WebViews without flex gap support")
	}
	if !strings.Contains(readWebAsset(t, "assets/style.css"), ".no-flex-gap .task-actions") {
		t.Fatal("style.css missing legacy flex-gap fallback for student controls")
	}
	task3 := readWebAsset(t, "assets/task3.html")
	for _, want := range []string{"width:92vw", "supports('aspect-ratio'", "fitFrame"} {
		if !strings.Contains(task3, want) {
			t.Fatalf("task3.html missing old-WebView aspect-ratio/min() fallback %q", want)
		}
	}
}

func TestWebSocketApplicationPingPong(t *testing.T) {
	_, ts, _ := newTestServer(t)
	wsURL := "ws" + strings.TrimPrefix(ts.URL, "http") + "/ws"
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	c, _, err := websocket.Dial(ctx, wsURL, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close(websocket.StatusNormalClosure, "bye")

	if first := readWS(t, ctx, c); first["type"] != "state" {
		t.Fatalf("first message type = %v, want state", first["type"])
	}
	if err := c.Write(ctx, websocket.MessageText, []byte("ping")); err != nil {
		t.Fatalf("write ping: %v", err)
	}
	if pong := readWS(t, ctx, c); pong["type"] != "pong" {
		t.Fatalf("reply to ping = %v, want pong", pong)
	}
	// Normal state pushes must keep working after heartbeat traffic.
	if res := postJSON(t, ts, "/api/start", map[string]any{"started": true}); res["ok"] != true {
		t.Fatalf("start: %v", res)
	}
	pushed := readWS(t, ctx, c)
	if pushed["type"] != "state" {
		t.Fatalf("push after ping = %v, want state", pushed)
	}
	if st := pushed["state"].(map[string]any); st["started"] != true {
		t.Fatalf("pushed state missing started=true: %v", st)
	}
}
