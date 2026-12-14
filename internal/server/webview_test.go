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
	cssCommentRe   = regexp.MustCompile(`(?s)/\*.*?\*/`)
	cssBackdropRe  = regexp.MustCompile(`(?i)(?:-webkit-)?backdrop-filter\s*:\s*([^;}]+)`)
	cssFixedBgRe   = regexp.MustCompile(`(?i)background-attachment\s*:\s*([^;}]+)`)
	cssInsetPropRe = regexp.MustCompile(`(?i)(?:^|[;{\s])inset\s*:`)
)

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
	if strings.Contains(readWebAsset(t, "student.html"), "backdrop-filter") {
		t.Fatal("student.html contains backdrop-filter")
	}

	// style.css is what the student pages import: it must contain no glass blur
	// or fixed-attachment background declarations at all.  Teacher-only effects
	// live in teacher-glass.css, which only teacher.html links.
	style := cssCommentRe.ReplaceAllString(readWebAsset(t, "assets/style.css"), "")
	if m := cssBackdropRe.FindStringSubmatch(style); m != nil {
		t.Fatalf("assets/style.css still contains backdrop-filter (%s); move teacher-only glass to teacher-glass.css", strings.TrimSpace(m[0]))
	}
	if m := cssFixedBgRe.FindStringSubmatch(style); m != nil {
		t.Fatalf("assets/style.css still contains background-attachment (%s)", strings.TrimSpace(m[0]))
	}
	if cssInsetPropRe.MatchString(style) {
		t.Fatal("assets/style.css still uses CSS inset shorthand (old Chromium ignores it)")
	}
	if strings.Contains(readWebAsset(t, "student.html"), "teacher-glass.css") {
		t.Fatal("student.html must not load teacher-glass.css")
	}
	teacher := readWebAsset(t, "teacher.html")
	if !strings.Contains(teacher, `href="assets/teacher-glass.css"`) {
		t.Fatal("teacher.html must load assets/teacher-glass.css to keep teacher glass effects")
	}
	glass := readWebAsset(t, "assets/teacher-glass.css")
	if !strings.Contains(glass, "backdrop-filter:blur") || !strings.Contains(glass, "background-attachment:fixed") {
		t.Fatal("assets/teacher-glass.css lost teacher-only glass/fixed background effects")
	}
}

func TestTask3HasNoInPageTitleOrStatusText(t *testing.T) {
	src := readWebAsset(t, "assets/task3.html")
	// 页内标题（含绿点）与底部状态胶囊已删除；canvas 快照也不再绘制这两段文字。
	for _, banned := range []string{
		"任务三 · 给钢丝通电",
		"钢丝正在发热",
		"连接完成，钢丝正在发热",
		"拖动器材，完成连接",
		"拖动夹头和红色导线，完成连接",
		"继续调整器材位置",
		`class="ttl"`,
		".ttl",
		`class="foot"`,
		`class="status"`,
		`id="status"`,
		"statusEl",
		"missingHint",
		"ctx.fillText('任务三 · 给钢丝通电'",
		"ctx.fillText(label",
	} {
		if strings.Contains(src, banned) {
			t.Fatalf("task3.html still contains removed title/status markup or snapshot text %q", banned)
		}
	}
	for _, want := range []string{
		`id="resetBtn"`, `id="prepBtn"`, `id="prepMask"`, `id="steelTag"`, `id="stage"`,
		"aspect-ratio:16 / 9", "__APP__", "snapshot: snapshot", "ctx.fillText('钢丝'",
	} {
		if !strings.Contains(src, want) {
			t.Fatalf("task3.html missing preserved interactive piece %q", want)
		}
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
	for _, name := range []string{"assets/student.js", "assets/task1.html", "assets/task3.html"} {
		src := readWebAsset(t, name)
		if strings.Contains(src, "getBoundingClientRect().left) >= 1") {
			t.Fatalf("%s flex-gap probe uses >= 1 (always true because child 0 has width 1px)", name)
		}
		if !strings.Contains(src, "getBoundingClientRect().left) > 1") {
			t.Fatalf("%s flex-gap probe must require child distance > 1px", name)
		}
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
