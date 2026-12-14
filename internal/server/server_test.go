package server

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/tls"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Kangaro0o/AI_Lession/internal/state"
	"github.com/Kangaro0o/AI_Lession/internal/store"
	"github.com/Kangaro0o/AI_Lession/web"
	"github.com/coder/websocket"
)

func newTestServer(t *testing.T) (*Server, *httptest.Server, string) {
	t.Helper()
	base := t.TempDir()
	st, err := store.Open(filepath.Join(base, "data", "classroom.db"))
	if err != nil {
		t.Fatal(err)
	}
	mgr, err := state.NewManager(st)
	if err != nil {
		t.Fatal(err)
	}
	mgr.ResetEphemeral()
	mgr.SetServerInfo("http://192.0.2.10:8100", state.SiteName, state.GroupMax)
	s, err := New(Config{
		WebFS:          web.FS,
		BaseDir:        base,
		DataDir:        filepath.Join(base, "data"),
		PhotosDir:      filepath.Join(base, "photos"),
		Site:           state.SiteName,
		GroupMax:       state.GroupMax,
		HTTPPort:       8100,
		Manager:        mgr,
		DefaultSaveDir: filepath.Join(base, "exports"),
		AnnotWait:      300 * time.Millisecond,
		CastAskWait:    100 * time.Millisecond,
	})
	if err != nil {
		t.Fatal(err)
	}
	s.SetHTTPSURL("https://192.0.2.10:8443")
	ts := httptest.NewServer(s)
	t.Cleanup(func() {
		ts.Close()
		st.Close()
	})
	return s, ts, base
}

func postJSON(t *testing.T, ts *httptest.Server, path string, body any) map[string]any {
	t.Helper()
	raw, _ := json.Marshal(body)
	resp, err := http.Post(ts.URL+path, "application/json", bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(resp.Body)
	var out map[string]any
	if err := json.Unmarshal(data, &out); err != nil {
		t.Fatalf("POST %s: bad json %q: %v", path, string(data), err)
	}
	return out
}

func getJSON(t *testing.T, ts *httptest.Server, path string) map[string]any {
	t.Helper()
	resp, err := http.Get(ts.URL + path)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(resp.Body)
	var out map[string]any
	if err := json.Unmarshal(data, &out); err != nil {
		t.Fatalf("GET %s: bad json %q: %v", path, string(data), err)
	}
	return out
}

func getState(t *testing.T, ts *httptest.Server) map[string]any {
	return getJSON(t, ts, "/api/state")
}

func imageDataURL(n int) string {
	b := make([]byte, n)
	b[0], b[1], b[2] = 0xFF, 0xD8, 0xFF
	for i := 3; i < n; i++ {
		b[i] = byte(i)
	}
	return "data:image/jpeg;base64," + base64.StdEncoding.EncodeToString(b)
}

func TestStaticRoutesMIMEAndRange(t *testing.T) {
	_, ts, _ := newTestServer(t)
	cases := map[string]string{
		"/":                       "text/html",
		"/student.html":           "text/html",
		"/teacher":                "text/html",
		"/teacher/":               "text/html",
		"/teacher.html":           "text/html",
		"/cast":                   "text/html",
		"/cast.html":              "text/html",
		"/diag.html":              "text/html",
		"/task1-mock.html":        "text/html",
		"/assets/style.css":       "text/css",
		"/assets/teacher.js":      "javascript",
		"/assets/earth.html":      "text/html",
		"/assets/hero.png":        "image/png",
		"/assets/task3_setup.jpg": "image/jpeg",
		"/assets/night.mp4":       "video/mp4",
		"/cast.apk":               "application/vnd.android.package-archive",
		"/scan.apk":               "application/vnd.android.package-archive",
		"/qr.svg":                 "image/svg+xml",
	}
	for p, want := range cases {
		resp, err := http.Get(ts.URL + p)
		if err != nil {
			t.Fatalf("%s: %v", p, err)
		}
		ct := resp.Header.Get("Content-Type")
		resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("%s: status %d", p, resp.StatusCode)
		}
		if !strings.Contains(ct, want) {
			t.Fatalf("%s: content-type %q, want %q", p, ct, want)
		}
	}

	// /teacher/ redirects to /teacher so the page's relative assets resolve (M-51).
	noFollow := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}}
	tr, err := noFollow.Get(ts.URL + "/teacher/")
	if err != nil {
		t.Fatal(err)
	}
	tr.Body.Close()
	if tr.StatusCode != http.StatusPermanentRedirect || tr.Header.Get("Location") != "/teacher" {
		t.Fatalf("/teacher/: status=%d location=%q", tr.StatusCode, tr.Header.Get("Location"))
	}

	req, _ := http.NewRequest(http.MethodGet, ts.URL+"/assets/night.mp4", nil)
	req.Header.Set("Range", "bytes=0-99")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusPartialContent {
		t.Fatalf("range status %d", resp.StatusCode)
	}
	if len(body) != 100 {
		t.Fatalf("range length %d", len(body))
	}
	if !strings.HasPrefix(resp.Header.Get("Content-Range"), "bytes 0-99/") {
		t.Fatalf("content-range %q", resp.Header.Get("Content-Range"))
	}

	// Teacher has all six entries; student has the pause overlay markup.
	for _, probe := range []struct{ path, want string }{
		{"/teacher", "id=\"homeBtn\""}, {"/teacher/", "id=\"homeBtn\""}, {"/teacher", "id=\"introBtn\""},
		{"/teacher", "data-view=\"task1\""}, {"/teacher", "data-view=\"task3\""},
		{"/teacher", "data-view=\"task4\""}, {"/teacher", "id=\"castBtn\""},
		{"/student.html", "id=\"pause1\""}, {"/student.html", "id=\"pickGrid\""},
	} {
		r, err := http.Get(ts.URL + probe.path)
		if err != nil {
			t.Fatal(err)
		}
		b, _ := io.ReadAll(r.Body)
		r.Body.Close()
		if !strings.Contains(string(b), probe.want) {
			t.Fatalf("%s missing %s", probe.path, probe.want)
		}
	}

	// The three teacher entry pages and the offline courseware must be real.
	for _, p := range []string{"/teacher", "/assets/task1.html", "/assets/task3.html", "/assets/task4.html", "/assets/earth.html"} {
		r, err := http.Get(ts.URL + p)
		if err != nil {
			t.Fatal(err)
		}
		b, _ := io.ReadAll(r.Body)
		r.Body.Close()
		if r.StatusCode != 200 || len(b) < 500 {
			t.Fatalf("%s: status=%d len=%d", p, r.StatusCode, len(b))
		}
	}
}

func TestPathTraversalRejected(t *testing.T) {
	s, _, _ := newTestServer(t)
	for _, p := range []string{"/assets/../teacher.html", "/..%2fteacher.html", "/assets/%2e%2e/teacher.html"} {
		req := httptest.NewRequest(http.MethodGet, p, nil)
		rr := httptest.NewRecorder()
		s.ServeHTTP(rr, req)
		if rr.Code != http.StatusNotFound {
			t.Fatalf("%s: status %d, want 404", p, rr.Code)
		}
	}
}

func TestStudentFlowAndOverwrite(t *testing.T) {
	_, ts, base := newTestServer(t)

	if got := postJSON(t, ts, "/api/submit", map[string]any{"group": "1", "task": "task1"}); got["error"] != "not_started" {
		t.Fatalf("submit before start: %v", got)
	}
	if got := postJSON(t, ts, "/api/pick", map[string]any{"group": "1", "dev": "pad-A"}); got["ok"] != true {
		t.Fatalf("pick: %v", got)
	}
	if got := postJSON(t, ts, "/api/pick", map[string]any{"group": "1", "dev": "pad-B"}); got["error"] != "taken" {
		t.Fatalf("conflict: %v", got)
	}
	if got := postJSON(t, ts, "/api/pick", map[string]any{"group": "1", "dev": "pad-A"}); got["ok"] != true {
		t.Fatalf("same pad re-pick: %v", got)
	}
	if got := postJSON(t, ts, "/api/start", map[string]any{"started": true}); got["ok"] != true {
		t.Fatalf("start: %v", got)
	}
	postJSON(t, ts, "/api/pause", map[string]any{"paused": false})
	postJSON(t, ts, "/api/view", map[string]any{"view": "task1"})

	shot := imageDataURL(600)
	if got := postJSON(t, ts, "/api/submit", map[string]any{
		"group": "01", "task": "task1", "answer": map[string]any{"yes": []any{"台灯"}},
		"layout": map[string]any{"page": 2}, "shot": shot, "time": "10:01",
	}); got["ok"] != true {
		t.Fatalf("submit: %v", got)
	}
	state1 := getState(t, ts)
	subs := state1["submissions"].(map[string]any)
	rec, ok := subs["task1#1"].(map[string]any)
	if !ok {
		t.Fatalf("submission missing (group 01 should normalise to 1): %v", subs)
	}
	if rec["group"] != "1" {
		t.Fatalf("stored group = %v", rec["group"])
	}
	if _, hasShot := rec["shot"]; hasShot {
		t.Fatalf("shot leaked into /api/state")
	}
	ver1 := state1["version"].(float64)

	// The original Python handler assigns STATE['submissions'][task#group],
	// so a second submit replaces the first item (latest wins).
	if got := postJSON(t, ts, "/api/submit", map[string]any{
		"group": "1", "task": "task1", "answer": map[string]any{"yes": []any{"别的"}},
		"shot": imageDataURL(700), "time": "10:02",
	}); got["ok"] != true {
		t.Fatalf("overwrite submit: %v", got)
	} else if _, hasDup := got["duplicate"]; hasDup {
		t.Fatalf("duplicate field should be gone: %v", got)
	}
	state2 := getState(t, ts)
	rec2 := state2["submissions"].(map[string]any)["task1#1"].(map[string]any)
	if !strings.Contains(fmt.Sprint(rec2["answer"]), "别的") {
		t.Fatalf("latest submit should win: %v", rec2["answer"])
	}
	if state2["version"].(float64) <= ver1 {
		t.Fatalf("overwrite did not bump version: %v -> %v", ver1, state2["version"])
	}
	photos, err := os.ReadDir(filepath.Join(base, "photos"))
	if err != nil || len(photos) != 1 {
		t.Fatalf("overwrite should keep one photo, got %d (%v)", len(photos), err)
	}

	// Snapshot endpoints (query group "01" must resolve to the normalised key).
	resp, err := http.Get(ts.URL + "/api/shot?t=task1&g=01")
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != 200 || len(body) != 700 || resp.Header.Get("Content-Type") != "image/jpeg" {
		t.Fatalf("shot: %d len=%d ct=%s", resp.StatusCode, len(body), resp.Header.Get("Content-Type"))
	}

	// Switching tasks makes a late submission for the old task fail.
	postJSON(t, ts, "/api/view", map[string]any{"view": "task3"})
	if got := postJSON(t, ts, "/api/submit", map[string]any{"group": "2", "task": "task1"}); got["error"] != "not_current" {
		t.Fatalf("not_current: %v", got)
	}
	if got := postJSON(t, ts, "/api/submit", map[string]any{"group": "2", "task": "task3", "answer": map[string]any{}}); got["ok"] != true {
		t.Fatalf("task3 submit: %v", got)
	}

	// Save / list / view saved shot.
	if got := postJSON(t, ts, "/api/save", map[string]any{
		"group": "2", "task": "task3", "shot": imageDataURL(520), "layout": map[string]any{}, "time": "10:05",
	}); got["ok"] != true || got["count"].(float64) != 1 {
		t.Fatalf("save: %v", got)
	}
	saves := getJSON(t, ts, "/api/saves?t=task3&g=2")
	items := saves["items"].([]any)
	if len(items) != 1 || items[0].(map[string]any)["has"] != true {
		t.Fatalf("saves: %v", saves)
	}
	resp, err = http.Get(ts.URL + "/api/saveShot?t=task3&g=2&i=0")
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != 200 || len(b) != 520 {
		t.Fatalf("saveShot: %d len=%d", resp.StatusCode, len(b))
	}

	// Annotations, including the long-poll path used when WebSocket is down.
	if got := postJSON(t, ts, "/api/annot", map[string]any{
		"op": "add", "stroke": map[string]any{"color": "#ff3b30", "width": 5, "pts": []any{[]any{0.1, 0.2}, []any{0.3, 0.4}}},
	}); got["ok"] != true {
		t.Fatalf("annot add: %v", got)
	}
	ask := getJSON(t, ts, "/api/annotAsk?after=0&locked=0")
	if n, _ := ask["seq"].(float64); n <= 0 {
		t.Fatalf("annotAsk: %v", ask)
	}
	if strokes, _ := ask["strokes"].([]any); len(strokes) != 1 {
		t.Fatalf("annotAsk strokes: %v", ask)
	}
	postJSON(t, ts, "/api/annot", map[string]any{"op": "undo"})
	if got := getState(t, ts); len(got["annot"].([]any)) != 0 {
		t.Fatalf("undo failed: %v", got["annot"])
	}

	// Pause then continue archives the current round and clears answers.
	postJSON(t, ts, "/api/pause", map[string]any{"paused": true})
	st := getState(t, ts)
	if st["paused"] != true {
		t.Fatalf("paused: %v", st["paused"])
	}
	postJSON(t, ts, "/api/pause", map[string]any{"paused": false})
	st = getState(t, ts)
	if len(st["submissions"].(map[string]any)) != 0 {
		t.Fatalf("continue should clear current submissions: %v", st)
	}
	if st["round"].(float64) != 2 {
		t.Fatalf("round: %v", st["round"])
	}
	rounds := st["rounds"].(map[string]any)
	if len(rounds["1"].(map[string]any)) != 2 {
		t.Fatalf("round archive: %v", rounds)
	}
}

func TestGroupNormalizationAPI(t *testing.T) {
	_, ts, _ := newTestServer(t)
	got := postJSON(t, ts, "/api/pick", map[string]any{"group": "01", "dev": "pad-A"})
	if got["ok"] != true || got["group"] != "1" {
		t.Fatalf("pick 01: %v", got)
	}
	if got := postJSON(t, ts, "/api/pick", map[string]any{"group": "1", "dev": "pad-B"}); got["error"] != "taken" {
		t.Fatalf("01 and 1 should be the same group: %v", got)
	}
	resp, err := http.Post(ts.URL+"/api/pick", "application/json", strings.NewReader(`{"group":"abc","dev":"x"}`))
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("non-numeric pick status %d", resp.StatusCode)
	}
	resp, err = http.Post(ts.URL+"/api/pick", "application/json", strings.NewReader(`{"group":"16","dev":"x"}`))
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("out-of-range pick status %d", resp.StatusCode)
	}

	postJSON(t, ts, "/api/start", map[string]any{"started": true})
	postJSON(t, ts, "/api/pause", map[string]any{"paused": false})
	postJSON(t, ts, "/api/view", map[string]any{"view": "task1"})
	resp, err = http.Post(ts.URL+"/api/submit", "application/json",
		strings.NewReader(`{"group":"1a","task":"task1"}`))
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("non-numeric submit status %d", resp.StatusCode)
	}
	if got := postJSON(t, ts, "/api/submit", map[string]any{"group": "01", "task": "task1"}); got["ok"] != true {
		t.Fatalf("submit 01: %v", got)
	}
	if _, ok := getState(t, ts)["submissions"].(map[string]any)["task1#1"]; !ok {
		t.Fatalf("submission key not normalised")
	}
}

func TestPageAPI(t *testing.T) {
	_, ts, _ := newTestServer(t)
	postJSON(t, ts, "/api/start", map[string]any{"started": true})
	postJSON(t, ts, "/api/view", map[string]any{"view": "task1"})

	got := postJSON(t, ts, "/api/page", map[string]any{"page": 2})
	if got["ok"] != true || got["page"].(float64) != 2 {
		t.Fatalf("page 2: %v", got)
	}
	if _, ok := got["version"].(float64); !ok {
		t.Fatalf("page response missing version: %v", got)
	}
	if st := getState(t, ts); st["taskPage"].(float64) != 2 {
		t.Fatalf("state taskPage = %v", st["taskPage"])
	}

	// WebSocket snapshots and pushes use the same StateView.
	wsURL := "ws" + strings.TrimPrefix(ts.URL, "http") + "/ws"
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	c, _, err := websocket.Dial(ctx, wsURL, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close(websocket.StatusNormalClosure, "bye")
	first := readWS(t, ctx, c)
	if st := first["state"].(map[string]any); st["taskPage"].(float64) != 2 {
		t.Fatalf("ws snapshot taskPage = %v", st["taskPage"])
	}
	if push := postJSON(t, ts, "/api/page", map[string]any{"page": 4}); push["ok"] != true {
		t.Fatalf("page 4: %v", push)
	}
	pushed := readWS(t, ctx, c)
	if st := pushed["state"].(map[string]any); st["taskPage"].(float64) != 4 {
		t.Fatalf("ws push taskPage = %v", st["taskPage"])
	}

	// Invalid page values / bodies.
	badBodies := []struct {
		name string
		body string
	}{
		{"zero", `{"page":0}`},
		{"five", `{"page":5}`},
		{"missing", `{}`},
		{"fraction", `{"page":2.5}`},
		{"string", `{"page":"2"}`},
		{"bad json", `{`},
	}
	for _, tc := range badBodies {
		resp, err := http.Post(ts.URL+"/api/page", "application/json", strings.NewReader(tc.body))
		if err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		data, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		if resp.StatusCode != http.StatusBadRequest {
			t.Fatalf("%s: status %d body %s", tc.name, resp.StatusCode, data)
		}
		if tc.name != "bad json" && !strings.Contains(string(data), `"bad page"`) {
			t.Fatalf("%s: error body %s", tc.name, data)
		}
	}

	// Non-POST is rejected.
	resp, err := http.Get(ts.URL + "/api/page")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusMethodNotAllowed {
		t.Fatalf("GET /api/page status %d", resp.StatusCode)
	}

	// Re-clicking the current 任务二 tab must not reset the page.
	postJSON(t, ts, "/api/view", map[string]any{"view": "task1"})
	if st := getState(t, ts); st["taskPage"].(float64) != 4 {
		t.Fatalf("repeat task1 view reset page: %v", st["taskPage"])
	}
	// Leaving task1 clears it.
	postJSON(t, ts, "/api/view", map[string]any{"view": "task3"})
	if st := getState(t, ts); st["taskPage"].(float64) != 0 {
		t.Fatalf("leaving task1 did not clear page: %v", st["taskPage"])
	}
}

func TestEmptyGroupSubmitAndSave(t *testing.T) {
	_, ts, base := newTestServer(t)
	postJSON(t, ts, "/api/start", map[string]any{"started": true})
	postJSON(t, ts, "/api/pause", map[string]any{"paused": false})
	postJSON(t, ts, "/api/view", map[string]any{"view": "task1"})

	groups := []any{nil, "", "   "}
	for i, g := range groups {
		body := map[string]any{"task": "task1", "shot": imageDataURL(500 + i), "time": "11:00"}
		if g != nil {
			body["group"] = g
		}
		if got := postJSON(t, ts, "/api/submit", body); got["ok"] != true {
			t.Fatalf("empty-group submit %d: %v", i, got)
		}
	}
	st := getState(t, ts)
	subs := st["submissions"].(map[string]any)
	if len(subs) != 1 {
		t.Fatalf("empty group submissions: %v", subs)
	}
	if _, ok := subs["task1#未编号"]; !ok {
		t.Fatalf("empty submit key: %v", subs)
	}
	photos, _ := os.ReadDir(filepath.Join(base, "photos"))
	if len(photos) != 1 {
		t.Fatalf("empty-group re-submits should keep one photo, got %d", len(photos))
	}
	resp, err := http.Get(ts.URL + "/api/shot?t=task1&g=")
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != 200 || len(body) != 502 {
		t.Fatalf("empty-group shot: %d len=%d", resp.StatusCode, len(body))
	}

	postJSON(t, ts, "/api/view", map[string]any{"view": "task3"})
	for i, g := range groups {
		body := map[string]any{"task": "task3", "shot": imageDataURL(520 + i), "time": "11:01"}
		if g != nil {
			body["group"] = g
		}
		got := postJSON(t, ts, "/api/save", body)
		if got["ok"] != true || got["count"].(float64) != float64(i+1) {
			t.Fatalf("empty-group save %d: %v", i, got)
		}
	}
	saves := getJSON(t, ts, "/api/saves?t=task3&g=")
	if items := saves["items"].([]any); len(items) != 3 {
		t.Fatalf("empty-group saves: %v", saves)
	}
	// The original server also allows a blank group for save; snapshots remain
	// addressable through the normalised query.
	resp, err = http.Get(ts.URL + "/api/saveShot?t=task3&g=&i=0")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != 200 {
		t.Fatalf("empty-group saveShot: %d", resp.StatusCode)
	}
}

func TestRejectedRequestsDoNotWritePhotos(t *testing.T) {
	_, ts, base := newTestServer(t)
	postJSON(t, ts, "/api/start", map[string]any{"started": true})
	postJSON(t, ts, "/api/pause", map[string]any{"paused": false})
	postJSON(t, ts, "/api/view", map[string]any{"view": "task1"})

	for _, group := range []string{"abc", "16", "1a"} {
		resp, err := http.Post(ts.URL+"/api/submit", "application/json", bytes.NewReader([]byte(
			`{"group":"`+group+`","task":"task1","shot":"`+imageDataURL(400)+`"}`)))
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusBadRequest {
			t.Fatalf("submit group %q status %d", group, resp.StatusCode)
		}
		resp, err = http.Post(ts.URL+"/api/save", "application/json", bytes.NewReader([]byte(
			`{"group":"`+group+`","task":"task1","shot":"`+imageDataURL(400)+`"}`)))
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusBadRequest {
			t.Fatalf("save group %q status %d", group, resp.StatusCode)
		}
	}
	photos, err := os.ReadDir(filepath.Join(base, "photos"))
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	if len(photos) != 0 {
		t.Fatalf("rejected requests left %d photo(s)", len(photos))
	}
}

func TestOverwriteWithoutShotRemovesOldPhotoAndExportHasNoOrphans(t *testing.T) {
	_, ts, base := newTestServer(t)
	postJSON(t, ts, "/api/start", map[string]any{"started": true})
	postJSON(t, ts, "/api/pause", map[string]any{"paused": false})
	postJSON(t, ts, "/api/view", map[string]any{"view": "task1"})

	postJSON(t, ts, "/api/submit", map[string]any{"group": "1", "task": "task1", "shot": imageDataURL(600)})
	photos, _ := os.ReadDir(filepath.Join(base, "photos"))
	if len(photos) != 1 {
		t.Fatalf("initial photo count %d", len(photos))
	}
	// Latest submit has no shot: the old screenshot must not stay referenced.
	if got := postJSON(t, ts, "/api/submit", map[string]any{"group": "1", "task": "task1", "answer": map[string]any{}}); got["ok"] != true {
		t.Fatalf("no-shot overwrite: %v", got)
	}
	photos, _ = os.ReadDir(filepath.Join(base, "photos"))
	if len(photos) != 0 {
		t.Fatalf("obsolete photo was not removed: %v", photos)
	}
	resp, err := http.Get(ts.URL + "/api/shot?t=task1&g=1")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("no-shot submission should 404: %d", resp.StatusCode)
	}

	// Put a fresh shot back, then add an unrelated orphan file.
	postJSON(t, ts, "/api/submit", map[string]any{"group": "1", "task": "task1", "shot": imageDataURL(700)})
	orphan := filepath.Join(base, "photos", "orphan.jpg")
	if err := os.WriteFile(orphan, []byte("orphan"), 0o644); err != nil {
		t.Fatal(err)
	}
	res := postJSON(t, ts, "/api/finish", map[string]any{
		"school": "小学", "className": "一（1）班", "teacher": "老师", "dir": filepath.Join(base, "export"),
	})
	if res["ok"] != true {
		t.Fatalf("finish: %v", res)
	}
	target := res["dir"].(string)
	exported, err := os.ReadDir(filepath.Join(target, "photos"))
	if err != nil {
		t.Fatal(err)
	}
	if len(exported) != 1 {
		t.Fatalf("export should contain only referenced photos, got %v", exported)
	}
	if exported[0].Name() == "orphan.jpg" {
		t.Fatalf("orphan photo leaked into export")
	}
	data, _ := os.ReadFile(filepath.Join(target, "photos", exported[0].Name()))
	if len(data) != 700 {
		t.Fatalf("exported photo is not the latest shot: %d", len(data))
	}
}

func TestRejectNonImageUpload(t *testing.T) {
	_, ts, _ := newTestServer(t)
	postJSON(t, ts, "/api/start", map[string]any{"started": true})
	postJSON(t, ts, "/api/pause", map[string]any{"paused": false})
	postJSON(t, ts, "/api/view", map[string]any{"view": "task1"})
	raw, _ := json.Marshal(map[string]any{
		"group": "1", "task": "task1", "shot": "data:text/html;base64,PGgxPmhpPC9oMT4=",
	})
	resp, err := http.Post(ts.URL+"/api/submit", "application/json", bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("status %d", resp.StatusCode)
	}
	if got := getState(t, ts); len(got["submissions"].(map[string]any)) != 0 {
		t.Fatalf("invalid upload stored")
	}
}

func TestRequestBodyLimit(t *testing.T) {
	_, ts, _ := newTestServer(t)
	postJSON(t, ts, "/api/start", map[string]any{"started": true})
	large := bytes.Repeat([]byte(" "), maxJSONBody+1024)
	resp, err := http.Post(ts.URL+"/api/submit", "application/json", bytes.NewReader(large))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest && resp.StatusCode != http.StatusRequestEntityTooLarge {
		t.Fatalf("large body status %d", resp.StatusCode)
	}
}

func TestWebSocketInitialPushAndReconnect(t *testing.T) {
	_, ts, _ := newTestServer(t)
	wsURL := "ws" + strings.TrimPrefix(ts.URL, "http") + "/ws"
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	c, _, err := websocket.Dial(ctx, wsURL, nil)
	if err != nil {
		t.Fatal(err)
	}
	msg := readWS(t, ctx, c)
	if msg["type"] != "state" {
		t.Fatalf("first message: %v", msg)
	}
	st := msg["state"].(map[string]any)
	if st["version"].(float64) != 0 {
		t.Fatalf("initial version: %v", st["version"])
	}
	// A state change is pushed immediately.
	pickRes := postJSON(t, ts, "/api/pick", map[string]any{"group": "7", "dev": "pad-7"})
	if pickRes["ok"] != true {
		t.Fatalf("pick response: %v", pickRes)
	}
	pushed := readWS(t, ctx, c)
	ps := pushed["state"].(map[string]any)
	picked, _ := ps["picked"].(map[string]any)
	if picked == nil {
		t.Fatalf("pushed state has no picked: %v", ps)
	}
	if _, ok := picked["7"]; !ok {
		t.Fatalf("pick not pushed: %v", ps)
	}
	c.Close(websocket.StatusNormalClosure, "bye")

	// Reconnect: the first message contains the complete current state.
	c2, _, err := websocket.Dial(ctx, wsURL, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer c2.Close(websocket.StatusNormalClosure, "bye")
	again := readWS(t, ctx, c2)
	ast := again["state"].(map[string]any)
	if _, ok := ast["picked"].(map[string]any)["7"]; !ok {
		t.Fatalf("reconnect did not get full state: %v", ast)
	}
	if ast["version"].(float64) < 1 {
		t.Fatalf("reconnect version: %v", ast["version"])
	}
}

func readWS(t *testing.T, ctx context.Context, c *websocket.Conn) map[string]any {
	t.Helper()
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	typ, data, err := c.Read(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if typ != websocket.MessageText {
		t.Fatalf("message type %v", typ)
	}
	var m map[string]any
	if err := json.Unmarshal(data, &m); err != nil {
		t.Fatal(err)
	}
	return m
}

func TestFinishExportZipAndClear(t *testing.T) {
	_, ts, base := newTestServer(t)
	postJSON(t, ts, "/api/start", map[string]any{"started": true})
	postJSON(t, ts, "/api/pause", map[string]any{"paused": false})
	postJSON(t, ts, "/api/view", map[string]any{"view": "task1"})
	postJSON(t, ts, "/api/submit", map[string]any{
		"group": "4", "task": "task1", "answer": map[string]any{"yes": []any{"太阳"}},
		"shot": imageDataURL(800), "time": "09:30",
	})
	exportRoot := filepath.Join(base, "exports")
	res := postJSON(t, ts, "/api/finish", map[string]any{
		"school": "某某小学", "className": "四（2）班", "teacher": "施老师", "dir": exportRoot,
	})
	if res["ok"] != true {
		t.Fatalf("finish: %v", res)
	}
	target, _ := res["dir"].(string)
	if target == "" {
		t.Fatalf("no target: %v", res)
	}
	if _, err := os.Stat(filepath.Join(target, "提交记录.txt")); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(target, "提交记录.json")); err != nil {
		t.Fatal(err)
	}
	photos, err := os.ReadDir(filepath.Join(target, "photos"))
	if err != nil || len(photos) != 1 {
		t.Fatalf("export photos: %v %v", photos, err)
	}
	txt, _ := os.ReadFile(filepath.Join(target, "提交记录.txt"))
	if !strings.Contains(string(txt), "施老师") || !strings.Contains(string(txt), "第 4 组") {
		t.Fatalf("txt content: %s", txt)
	}
	js, _ := os.ReadFile(filepath.Join(target, "提交记录.json"))
	if !strings.Contains(string(js), "各轮提交") {
		t.Fatalf("json content: %s", js)
	}

	st := getState(t, ts)
	if st["finished"] != true || len(st["submissions"].(map[string]any)) != 0 {
		t.Fatalf("state after finish: %v", st)
	}
	if st["classId"].(float64) != 2 {
		t.Fatalf("classId: %v", st["classId"])
	}
	// The working photo area is cleared, and the ZIP download still works.
	left, _ := os.ReadDir(filepath.Join(base, "photos"))
	if len(left) != 0 {
		t.Fatalf("photos residue: %v", left)
	}
	resp, err := http.Get(ts.URL + "/api/export.zip")
	if err != nil {
		t.Fatal(err)
	}
	zraw, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != 200 || resp.Header.Get("Content-Type") != "application/zip" {
		t.Fatalf("zip: %d %s", resp.StatusCode, resp.Header.Get("Content-Type"))
	}
	zr, err := zip.NewReader(bytes.NewReader(zraw), int64(len(zraw)))
	if err != nil {
		t.Fatal(err)
	}
	var hasTxt, hasPhoto bool
	for _, f := range zr.File {
		if strings.HasSuffix(f.Name, "提交记录.txt") {
			hasTxt = true
		}
		if strings.Contains(f.Name, "/photos/") && strings.HasSuffix(f.Name, ".jpg") {
			hasPhoto = true
		}
	}
	if !hasTxt || !hasPhoto {
		t.Fatalf("zip entries missing: %+v", zr.File)
	}
}

func TestDefaultSaveDirDesktopLayouts(t *testing.T) {
	base := t.TempDir()
	dataDir := filepath.Join(base, "data")
	mkdir := func(p string) {
		if err := os.MkdirAll(p, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	cases := []struct {
		name string
		set  func(home string) (want string, oneDrive string)
	}{
		{"macOS Desktop", func(home string) (string, string) {
			p := filepath.Join(home, "Desktop")
			mkdir(p)
			return p, ""
		}},
		{"Chinese 桌面", func(home string) (string, string) {
			p := filepath.Join(home, "桌面")
			mkdir(p)
			return p, ""
		}},
		{"OneDrive env Desktop", func(home string) (string, string) {
			od := filepath.Join(home, "od-root")
			mkdir(filepath.Join(od, "Desktop"))
			return filepath.Join(od, "Desktop"), od
		}},
		{"OneDrive env 桌面", func(home string) (string, string) {
			od := filepath.Join(home, "od-root")
			mkdir(filepath.Join(od, "桌面"))
			return filepath.Join(od, "桌面"), od
		}},
		{"home OneDrive Desktop", func(home string) (string, string) {
			p := filepath.Join(home, "OneDrive", "Desktop")
			mkdir(p)
			return p, ""
		}},
		{"home OneDrive 桌面", func(home string) (string, string) {
			p := filepath.Join(home, "OneDrive", "桌面")
			mkdir(p)
			return p, ""
		}},
		{"fallback data/exports", func(home string) (string, string) {
			return filepath.Join(dataDir, "exports"), ""
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			home := t.TempDir()
			t.Setenv("HOME", home)
			t.Setenv("USERPROFILE", home)
			t.Setenv("OneDrive", "")
			t.Setenv("OneDriveConsumer", "")
			want, od := tc.set(home)
			if od != "" {
				t.Setenv("OneDrive", od)
			}
			if got := DefaultSaveDir(base, dataDir); got != want {
				t.Fatalf("DefaultSaveDir = %q, want %q", got, want)
			}
		})
	}
}

func TestFinishUsesChineseDesktop(t *testing.T) {
	s, ts, _ := newTestServer(t)
	s.cfg.DefaultSaveDir = "" // force the real desktop-candidate path
	home := t.TempDir()
	desk := filepath.Join(home, "桌面")
	if err := os.MkdirAll(desk, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("OneDrive", "")
	t.Setenv("OneDriveConsumer", "")
	t.Setenv("OneDriveCommercial", "")

	postJSON(t, ts, "/api/start", map[string]any{"started": true})
	postJSON(t, ts, "/api/pause", map[string]any{"paused": false})
	postJSON(t, ts, "/api/view", map[string]any{"view": "task1"})
	postJSON(t, ts, "/api/submit", map[string]any{"group": "1", "task": "task1", "answer": map[string]any{}})
	res := postJSON(t, ts, "/api/finish", map[string]any{"school": "测试小学", "className": "一（1）班", "teacher": "老师"})
	if res["ok"] != true {
		t.Fatalf("finish: %v", res)
	}
	target, _ := res["dir"].(string)
	if !strings.HasPrefix(target, desk+string(os.PathSeparator)) {
		t.Fatalf("export target %q is not under Chinese desktop %q", target, desk)
	}
}

func TestDesktopCandidatesOrder(t *testing.T) {
	home := t.TempDir()
	od := filepath.Join(home, "od-root")
	got := desktopCandidates(home, func(k string) string {
		if k == "OneDrive" {
			return od
		}
		return ""
	})
	want := []string{
		filepath.Join(home, "Desktop"),
		filepath.Join(home, "桌面"),
		filepath.Join(od, "Desktop"),
		filepath.Join(od, "桌面"),
		filepath.Join(home, "OneDrive", "Desktop"),
		filepath.Join(home, "OneDrive", "桌面"),
	}
	if len(got) != len(want) {
		t.Fatalf("candidates = %#v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("candidate[%d] = %q, want %q", i, got[i], want[i])
		}
	}
}

func TestFindRunningAndPortFallback(t *testing.T) {
	_, ts, _ := newTestServer(t)
	u, _ := url.Parse(ts.URL)
	port := 0
	fmt.Sscanf(u.Port(), "%d", &port)
	kind, p := FindRunning(port, port)
	if kind != "self" || p != port {
		t.Fatalf("FindRunning: %q %d", kind, p)
	}
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"submissions":{},"studentUrl":"http://x","site":"other"}`))
	}))
	defer other.Close()
	u2, _ := url.Parse(other.URL)
	p2 := 0
	fmt.Sscanf(u2.Port(), "%d", &p2)
	if kind, _ := FindRunning(p2, p2); kind != "other" {
		t.Fatalf("other instance: %q", kind)
	}

	// Occupy a free port and make sure ListenHTTP moves to the next one.
	occupied, err := net.Listen("tcp", "0.0.0.0:0")
	if err != nil {
		t.Fatal(err)
	}
	defer occupied.Close()
	blocked := occupied.Addr().(*net.TCPAddr).Port
	ln, got, err := ListenHTTP(blocked, blocked+1)
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	if got != blocked+1 {
		t.Fatalf("port fallback: got %d, blocked %d", got, blocked)
	}
}

func TestHTTPSOnlyCastingSurface(t *testing.T) {
	s, ts, base := newTestServer(t)
	_ = ts
	cert, key, err := EnsureCert(base, []string{"127.0.0.1"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tls.LoadX509KeyPair(cert, key); err != nil {
		t.Fatal(err)
	}
	port, srv, err := StartHTTPS(s.HTTPSHandler(), 0, 0, cert, key)
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close()
	client := &http.Client{Transport: &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: true}}}
	resp, err := client.Get(fmt.Sprintf("https://127.0.0.1:%d/cast", port))
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != 200 || !strings.Contains(string(body), "课堂投屏手机") {
		t.Fatalf("https cast: %d", resp.StatusCode)
	}
	resp, err = client.Get(fmt.Sprintf("https://127.0.0.1:%d/api/castInfo", port))
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != 200 {
		t.Fatalf("https castInfo: %d", resp.StatusCode)
	}
	resp, err = client.Get(fmt.Sprintf("https://127.0.0.1:%d/api/state", port))
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("https should restrict /api/state: %d", resp.StatusCode)
	}
	for _, restricted := range []string{"/teacher", "/student.html", "/api/info", "/scan-app.apk"} {
		resp, err = client.Get(fmt.Sprintf("https://127.0.0.1:%d%s", port, restricted))
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusNotFound {
			t.Fatalf("https should restrict %s: %d", restricted, resp.StatusCode)
		}
	}
	// /scan.apk is on the HTTPS whitelist like /cast.apk: full download must work.
	wantScan, err := web.FS.ReadFile("assets/scan-app.apk")
	if err != nil {
		t.Fatal(err)
	}
	resp, err = client.Get(fmt.Sprintf("https://127.0.0.1:%d/scan.apk", port))
	if err != nil {
		t.Fatal(err)
	}
	scanBody, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != 200 {
		t.Fatalf("https scan.apk: %d", resp.StatusCode)
	}
	if !bytes.Equal(scanBody, wantScan) || !bytes.HasPrefix(scanBody, []byte("PK")) {
		t.Fatalf("https scan.apk body mismatch: got %d bytes, want %d", len(scanBody), len(wantScan))
	}
	// The browser cast page uploads photos through /api/cast over HTTPS.
	upBody, _ := json.Marshal(map[string]any{"name": "p.jpg", "data": imageDataURL(400)})
	resp, err = client.Post(fmt.Sprintf("https://127.0.0.1:%d/api/cast", port), "application/json", bytes.NewReader(upBody))
	if err != nil {
		t.Fatal(err)
	}
	up, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != 200 || !strings.Contains(string(up), `"ok":true`) {
		t.Fatalf("https /api/cast: %d %s", resp.StatusCode, up)
	}
}

func TestE2ETeacherFifteenStudentsAndCast(t *testing.T) {
	_, ts, _ := newTestServer(t)
	postJSON(t, ts, "/api/start", map[string]any{"started": true})
	postJSON(t, ts, "/api/pause", map[string]any{"paused": false})
	postJSON(t, ts, "/api/view", map[string]any{"view": "task1"})

	// 1 teacher + 15 student tablets.
	for g := 1; g <= 15; g++ {
		group := fmt.Sprint(g)
		if got := postJSON(t, ts, "/api/pick", map[string]any{"group": group, "dev": "pad-" + group}); got["ok"] != true {
			t.Fatalf("student %d pick: %v", g, got)
		}
		if got := postJSON(t, ts, "/api/submit", map[string]any{
			"group": group, "task": "task1",
			"answer": map[string]any{"yes": []any{fmt.Sprintf("答案%d", g)}},
			"layout": []any{map[string]any{"g": g}}, "shot": imageDataURL(400 + g), "time": "11:00",
		}); got["ok"] != true {
			t.Fatalf("student %d submit: %v", g, got)
		}
	}
	st := getState(t, ts)
	subs := st["submissions"].(map[string]any)
	if len(subs) != 15 {
		t.Fatalf("teacher sees %d submissions", len(subs))
	}
	picked := st["picked"].(map[string]any)
	if len(picked) != 15 {
		t.Fatalf("teacher sees %d picked groups", len(picked))
	}

	// Phone handshake: the Android app expects on/askSeq/online/seq.
	handshake := getJSON(t, ts, "/api/castAsk?after=0")
	for _, k := range []string{"on", "askSeq", "online", "seq"} {
		if _, ok := handshake[k]; !ok {
			t.Fatalf("handshake missing %s: %v", k, handshake)
		}
	}
	postJSON(t, ts, "/api/castAsk", map[string]any{"action": "start"})
	started := getJSON(t, ts, "/api/castAsk?after=0")
	if started["on"].(float64) != 1 || started["action"] != "start" {
		t.Fatalf("cast start: %v", started)
	}

	frame := make([]byte, 1024)
	frame[0], frame[1], frame[2] = 0xFF, 0xD8, 0xFF
	resp, err := http.Post(ts.URL+"/api/castFrame", "image/jpeg", bytes.NewReader(frame))
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != 200 {
		t.Fatalf("castFrame: %d", resp.StatusCode)
	}
	info := getJSON(t, ts, "/api/castInfo")
	if info["online"] != true || info["seq"].(float64) < 1 {
		t.Fatalf("castInfo: %v", info)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, ts.URL+"/cast/stream", nil)
	stream, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer stream.Body.Close()
	buf := make([]byte, 256)
	n, _ := io.ReadAtLeast(stream.Body, buf, 100)
	if !strings.Contains(string(buf[:n]), "--frame") || !strings.Contains(string(buf[:n]), "image/jpeg") {
		t.Fatalf("stream head: %q", string(buf[:n]))
	}

	// Browser fallback upload + teacher's latest photo endpoint.
	up := postJSON(t, ts, "/api/cast", map[string]any{"name": "p.jpg", "data": imageDataURL(333)})
	if up["ok"] != true {
		t.Fatalf("cast upload: %v", up)
	}
	lr, err := http.Get(ts.URL + "/cast/latest?t=1")
	if err != nil {
		t.Fatal(err)
	}
	lb, _ := io.ReadAll(lr.Body)
	lr.Body.Close()
	if lr.StatusCode != 200 || len(lb) != 333 {
		t.Fatalf("cast latest: %d len=%d", lr.StatusCode, len(lb))
	}
}

// M-33: the teacher's cast wall reads count/recent from /api/castInfo and
// loads each photo from /cast/latest?f=<name>.
func TestCastInfoPhotoWallCountRecentAndClear(t *testing.T) {
	_, ts, _ := newTestServer(t)

	info := getJSON(t, ts, "/api/castInfo")
	if info["count"].(float64) != 0 {
		t.Fatalf("initial count = %v", info["count"])
	}
	recent, ok := info["recent"].([]any)
	if !ok || recent == nil || len(recent) != 0 {
		t.Fatalf("initial recent = %#v, want empty array", info["recent"])
	}
	// Existing castInfo fields must stay in place.
	for _, k := range []string{"ok", "online", "seq", "size", "http", "https", "apk"} {
		if _, exists := info[k]; !exists {
			t.Fatalf("castInfo lost field %q: %v", k, info)
		}
	}

	names := make([]string, 0, 4)
	for i := 0; i < 2; i++ {
		up := postJSON(t, ts, "/api/cast", map[string]any{"data": imageDataURL(300 + i)})
		if up["ok"] != true {
			t.Fatalf("cast upload %d: %v", i, up)
		}
		names = append(names, up["file"].(string))
	}
	info = getJSON(t, ts, "/api/castInfo")
	if got := info["count"].(float64); got != 2 {
		t.Fatalf("count after 2 uploads = %v, want 2", got)
	}
	recent, ok = info["recent"].([]any)
	if !ok || len(recent) != 2 {
		t.Fatalf("recent after 2 uploads = %#v", info["recent"])
	}
	for i, raw := range recent {
		name, ok := raw.(string)
		if !ok || name != names[i] {
			t.Fatalf("recent[%d] = %#v, want %q", i, raw, names[i])
		}
		resp, err := http.Get(ts.URL + "/cast/latest?f=" + url.QueryEscape(name))
		if err != nil {
			t.Fatalf("GET recent[%d]: %v", i, err)
		}
		body, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		if resp.StatusCode != 200 || len(body) != 300+i {
			t.Fatalf("recent[%d] %q: status=%d len=%d", i, name, resp.StatusCode, len(body))
		}
	}

	// Only the last three photos are exposed, oldest→newest.
	for i := 2; i < 4; i++ {
		up := postJSON(t, ts, "/api/cast", map[string]any{"data": imageDataURL(300 + i)})
		if up["ok"] != true {
			t.Fatalf("cast upload %d: %v", i, up)
		}
		names = append(names, up["file"].(string))
	}
	info = getJSON(t, ts, "/api/castInfo")
	if got := info["count"].(float64); got != 4 {
		t.Fatalf("count after 4 uploads = %v, want 4", got)
	}
	recent = info["recent"].([]any)
	if len(recent) != 3 {
		t.Fatalf("recent after 4 uploads = %#v, want 3 items", recent)
	}
	for i, raw := range recent {
		if want := names[len(names)-3+i]; raw.(string) != want {
			t.Fatalf("recent[%d] = %v, want %q", i, raw, want)
		}
	}

	if got := postJSON(t, ts, "/api/cast/clear", map[string]any{}); got["ok"] != true {
		t.Fatalf("cast clear: %v", got)
	}
	info = getJSON(t, ts, "/api/castInfo")
	if got := info["count"].(float64); got != 0 {
		t.Fatalf("count after clear = %v, want 0", got)
	}
	recent, ok = info["recent"].([]any)
	if !ok || recent == nil || len(recent) != 0 {
		t.Fatalf("recent after clear = %#v, want empty array", info["recent"])
	}
}

func TestAPKHeaders(t *testing.T) {
	_, ts, _ := newTestServer(t)
	resp, err := http.Get(ts.URL + "/cast.apk")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		t.Fatalf("status %d", resp.StatusCode)
	}
	if !strings.Contains(resp.Header.Get("Content-Disposition"), "attachment") {
		t.Fatalf("disposition %q", resp.Header.Get("Content-Disposition"))
	}
	b, _ := io.ReadAll(resp.Body)
	if len(b) < 1000 || !bytes.HasPrefix(b, []byte("PK")) {
		t.Fatalf("not an apk: len=%d", len(b))
	}
}

func TestScanAPKHeaders(t *testing.T) {
	_, ts, _ := newTestServer(t)
	want, err := web.FS.ReadFile("assets/scan-app.apk")
	if err != nil {
		t.Fatal(err)
	}
	const wantDisp = `attachment; filename="scan.apk"`
	const wantType = "application/vnd.android.package-archive"

	resp, err := http.Get(ts.URL + "/scan.apk")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		t.Fatalf("GET /scan.apk status %d", resp.StatusCode)
	}
	if got := resp.Header.Get("Content-Type"); got != wantType {
		t.Fatalf("Content-Type %q, want %q", got, wantType)
	}
	if got := resp.Header.Get("Content-Disposition"); got != wantDisp {
		t.Fatalf("Content-Disposition %q, want %q", got, wantDisp)
	}
	b, _ := io.ReadAll(resp.Body)
	if len(b) != len(want) {
		t.Fatalf("GET /scan.apk body length %d, want %d", len(b), len(want))
	}
	if !bytes.Equal(b, want) || !bytes.HasPrefix(b, []byte("PK")) {
		t.Fatalf("GET /scan.apk body does not match embedded assets/scan-app.apk")
	}

	head, err := http.Head(ts.URL + "/scan.apk")
	if err != nil {
		t.Fatal(err)
	}
	head.Body.Close()
	if head.StatusCode != 200 {
		t.Fatalf("HEAD /scan.apk status %d", head.StatusCode)
	}
	if got := head.Header.Get("Content-Type"); got != wantType {
		t.Fatalf("HEAD Content-Type %q, want %q", got, wantType)
	}
	if got := head.Header.Get("Content-Disposition"); got != wantDisp {
		t.Fatalf("HEAD Content-Disposition %q, want %q", got, wantDisp)
	}
	if got := head.Header.Get("Content-Length"); got != fmt.Sprint(len(want)) {
		t.Fatalf("HEAD Content-Length %q, want %d", got, len(want))
	}
}

func TestEmbeddedAPKMatchesArchive(t *testing.T) {
	pairs := []struct {
		embedded string
		archive  string
		sha256   string
	}{
		{"assets/scan-app.apk", "扫一扫.apk", "97455b2a2267aa0777d06011804801492b8c410523f173a410e31c2b00749540"},
		{"assets/cast-app.apk", "课堂投屏手机.apk", "ede4d06a8670609cd301e73a1a5c9a695c94071b1ef139d27fffb6ff8de3e0bf"},
	}
	for _, p := range pairs {
		embedded, err := web.FS.ReadFile(p.embedded)
		if err != nil {
			t.Fatalf("read embedded %s: %v", p.embedded, err)
		}
		archivePath := filepath.Join("..", "..", "apk", p.archive)
		archive, err := os.ReadFile(archivePath)
		if err != nil {
			t.Fatalf("read archive %s: %v", archivePath, err)
		}
		if !bytes.Equal(embedded, archive) {
			t.Fatalf("%s is not byte-identical to apk/%s", p.embedded, p.archive)
		}
		sum := fmt.Sprintf("%x", sha256.Sum256(embedded))
		if sum != p.sha256 {
			t.Fatalf("%s sha256 = %s, want %s", p.embedded, sum, p.sha256)
		}
	}
}

func TestAPKInfoFields(t *testing.T) {
	_, ts, _ := newTestServer(t)
	info := getJSON(t, ts, "/api/info")
	if info["scanApk"] != "/scan.apk" {
		t.Fatalf("/api/info scanApk = %v, want /scan.apk", info["scanApk"])
	}
	if info["apk"] != "/cast.apk" {
		t.Fatalf("/api/info apk = %v, want /cast.apk", info["apk"])
	}
	cast := getJSON(t, ts, "/api/castInfo")
	if _, exists := cast["scanApk"]; exists {
		t.Fatalf("/api/castInfo must not expose scanApk: %v", cast)
	}
	if cast["apk"] != "/cast.apk" {
		t.Fatalf("/api/castInfo apk = %v, want /cast.apk", cast["apk"])
	}
}

func TestAPKDownloadEntryPoints(t *testing.T) {
	teacher := readWebAsset(t, "teacher.html")
	qrStart := strings.Index(teacher, `<div class="qr-layer" id="qrLayer">`)
	if qrStart < 0 {
		t.Fatal("cannot locate #qrLayer in teacher.html")
	}
	qrEnd := strings.Index(teacher[qrStart:], `<div class="t-head">`)
	if qrEnd < 0 {
		t.Fatal("cannot locate end of #qrLayer in teacher.html")
	}
	qrLayer := teacher[qrStart : qrStart+qrEnd]
	if !strings.Contains(qrLayer, `学生打不开？装「扫一扫」App 扫这个码：<a href="/scan.apk">下载 APK</a>`) {
		t.Fatalf("teacher #qrLayer missing scan app download line:\n%s", qrLayer)
	}

	student := readWebAsset(t, "student.html")
	footStart := strings.Index(student, `class="stu-foot"`)
	if footStart < 0 {
		t.Fatal("student.html missing footer entry")
	}
	foot := student[footStart:]
	if !strings.Contains(foot, `href="/scan.apk"`) || !strings.Contains(foot, `下载「扫一扫」App`) {
		t.Fatalf("student.html footer missing scan app download link")
	}

	// Existing teacher cast-layer download link stays on /cast.apk.
	if !strings.Contains(teacher, `id="castApkLink" href="/cast.apk"`) {
		t.Fatal("teacher #castApkLink regressed")
	}
}

// Drives real headless Chrome to confirm both page entries are visible and
// clickable (the student footer must sit above the initial group-pick mask).
func TestScanAPKPageLinksClickable(t *testing.T) {
	port := startHeadlessChrome(t)
	_, ts, _ := newTestServer(t)

	teacher := newCDPPage(t, port)
	teacher.navigate(t, ts.URL+"/teacher")
	teacher.waitFor(t, `document.readyState==='complete' && !!document.querySelector('#homeQrBtn')`)
	teacher.eval(t, `document.querySelector('#homeQrBtn').click()`)
	teacher.waitFor(t, `document.querySelector('#qrLayer').classList.contains('show')`)
	var link struct {
		Href  string  `json:"href"`
		Text  string  `json:"text"`
		W     float64 `json:"w"`
		H     float64 `json:"h"`
		Click bool    `json:"click"`
	}
	teacher.evalJSON(t, `(function(){
	  var a=document.querySelector('#qrLayer .qr-big-app a');
	  if(!a) return {href:'',text:'',w:0,h:0,click:false};
	  var r=a.getBoundingClientRect();
	  var hit=document.elementFromPoint(r.left+r.width/2,r.top+r.height/2);
	  return {href:a.getAttribute('href'),text:a.parentNode.textContent,
	          w:r.width,h:r.height,click:!!hit && (hit===a || a.contains(hit))};
	})()`, &link)
	if link.Href != "/scan.apk" || !link.Click || link.W < 1 || link.H < 1 {
		t.Fatalf("teacher #qrLayer scan link not visible/clickable: %+v", link)
	}
	if !strings.Contains(link.Text, "学生打不开？装「扫一扫」App 扫这个码：") || !strings.Contains(link.Text, "下载 APK") {
		t.Fatalf("teacher #qrLayer scan link text = %q", link.Text)
	}

	student := newCDPPage(t, port)
	student.navigate(t, ts.URL+"/student.html")
	student.waitFor(t, `document.readyState==='complete' && !!document.querySelector('.stu-foot a')`)
	student.waitFor(t, `getComputedStyle(document.querySelector('#waitMask')).display==='flex'`)
	var foot struct {
		Href  string  `json:"href"`
		Text  string  `json:"text"`
		W     float64 `json:"w"`
		H     float64 `json:"h"`
		Click bool    `json:"click"`
	}
	student.evalJSON(t, `(function(){
	  var a=document.querySelector('.stu-foot a');
	  if(!a) return {href:'',text:'',w:0,h:0,click:false};
	  var r=a.getBoundingClientRect();
	  var hit=document.elementFromPoint(r.left+r.width/2,r.top+r.height/2);
	  return {href:a.getAttribute('href'),text:a.parentNode.textContent,
	          w:r.width,h:r.height,click:!!hit && (hit===a || a.contains(hit))};
	})()`, &foot)
	if foot.Href != "/scan.apk" || !foot.Click || foot.W < 1 || foot.H < 1 {
		t.Fatalf("student footer scan link not visible/clickable: %+v", foot)
	}
	if !strings.Contains(foot.Text, "扫码进不来？") || !strings.Contains(foot.Text, "下载「扫一扫」App") {
		t.Fatalf("student footer scan link text = %q", foot.Text)
	}
}
