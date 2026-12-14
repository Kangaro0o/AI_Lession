package server

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Kangaro0o/AI_Lession/internal/state"
	"github.com/Kangaro0o/AI_Lession/web"
)

func newServerWithManager(t *testing.T, mgr *state.Manager, base string) (*Server, *httptest.Server) {
	t.Helper()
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
		AnnotWait:      100 * time.Millisecond,
		CastAskWait:    80 * time.Millisecond,
	})
	if err != nil {
		t.Fatal(err)
	}
	ts := httptest.NewServer(s)
	t.Cleanup(ts.Close)
	return s, ts
}

// failPersister fails every Save while fail is true.
type failPersister struct {
	mu    sync.Mutex
	fail  bool
	saved *state.State
}

func (p *failPersister) Load() (*state.State, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.saved == nil {
		return nil, nil
	}
	c := p.saved.Clone()
	return &c, nil
}

func (p *failPersister) Save(s *state.State) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.fail {
		return fmt.Errorf("disk full")
	}
	c := s.Clone()
	p.saved = &c
	return nil
}

func (p *failPersister) setFail(v bool) {
	p.mu.Lock()
	p.fail = v
	p.mu.Unlock()
}

func TestPersistFailureIsReportedNotSwallowed(t *testing.T) {
	p := &failPersister{}
	mgr, err := state.NewManager(p)
	if err != nil {
		t.Fatal(err)
	}
	_, ts := newServerWithManager(t, mgr, t.TempDir())

	postJSON(t, ts, "/api/start", map[string]any{"started": true})
	postJSON(t, ts, "/api/pause", map[string]any{"paused": false})
	postJSON(t, ts, "/api/view", map[string]any{"view": "task1"})

	p.setFail(true)
	if got := postJSON(t, ts, "/api/pick", map[string]any{"group": "1", "dev": "pad-A"}); got["ok"] != false || got["error"] != "persist" {
		t.Fatalf("pick on failing store: %v", got)
	}
	if picked := getState(t, ts)["picked"].(map[string]any); len(picked) != 0 {
		t.Fatalf("failed pick leaked into memory: %v", picked)
	}
	if got := postJSON(t, ts, "/api/submit", map[string]any{"group": "1", "task": "task1", "answer": map[string]any{}}); got["error"] != "persist" {
		t.Fatalf("submit on failing store: %v", got)
	}
	if subs := getState(t, ts)["submissions"].(map[string]any); len(subs) != 0 {
		t.Fatalf("failed submit leaked into memory: %v", subs)
	}
	if got := postJSON(t, ts, "/api/save", map[string]any{"group": "1", "task": "task1"}); got["error"] != "persist" {
		t.Fatalf("save on failing store: %v", got)
	}
	if got := postJSON(t, ts, "/api/finish", map[string]any{}); got["error"] != "persist" {
		t.Fatalf("finish on failing store: %v", got)
	}
	st := getState(t, ts)
	if st["finished"] == true {
		t.Fatalf("failed finish reported finished=true: %v", st)
	}
}

func TestFinishDuringConcurrentSubmitsIsConsistent(t *testing.T) {
	_, ts, base := newTestServer(t)
	for iter := 0; iter < 8; iter++ {
		postJSON(t, ts, "/api/start", map[string]any{"started": true})
		postJSON(t, ts, "/api/pause", map[string]any{"paused": false})
		postJSON(t, ts, "/api/view", map[string]any{"view": "task1"})
		for g := 1; g <= 14; g++ {
			if got := postJSON(t, ts, "/api/submit", map[string]any{
				"group": fmt.Sprint(g), "task": "task1", "time": "10:00",
			}); got["ok"] != true {
				t.Fatalf("iteration %d group %d: %v", iter, g, got)
			}
		}

		var wg sync.WaitGroup
		var submitRes, finishRes map[string]any
		wg.Add(2)
		go func() {
			defer wg.Done()
			submitRes = postJSON(t, ts, "/api/submit", map[string]any{
				"group": "15", "task": "task1", "time": "10:01", "answer": map[string]any{"yes": []any{"late"}},
			})
		}()
		go func() {
			defer wg.Done()
			finishRes = postJSON(t, ts, "/api/finish", map[string]any{
				"dir": filepath.Join(base, "exports"),
			})
		}()
		wg.Wait()

		if finishRes["ok"] != true {
			t.Fatalf("iteration %d finish: %v", iter, finishRes)
		}
		target := finishRes["dir"].(string)
		raw, err := os.ReadFile(filepath.Join(target, "提交记录.json"))
		if err != nil {
			t.Fatal(err)
		}
		if submitRes["ok"] == true {
			if !bytes.Contains(raw, []byte(`"task1#15"`)) {
				t.Fatalf("iteration %d acknowledged a submit that is missing from the export", iter)
			}
		} else if submitRes["error"] != "not_started" {
			t.Fatalf("iteration %d late submit: %v", iter, submitRes)
		}
	}
}

func TestFinishIsIdempotent(t *testing.T) {
	_, ts, base := newTestServer(t)
	postJSON(t, ts, "/api/start", map[string]any{"started": true})
	postJSON(t, ts, "/api/pause", map[string]any{"paused": false})
	postJSON(t, ts, "/api/view", map[string]any{"view": "task1"})
	postJSON(t, ts, "/api/submit", map[string]any{"group": "1", "task": "task1", "answer": map[string]any{}})

	exportRoot := filepath.Join(base, "exports")
	const n = 6
	results := make([]map[string]any, n)
	var wg sync.WaitGroup
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			results[i] = postJSON(t, ts, "/api/finish", map[string]any{"dir": exportRoot})
		}(i)
	}
	wg.Wait()

	first := ""
	for i, res := range results {
		if res["ok"] != true {
			t.Fatalf("finish %d: %v", i, res)
		}
		dir := res["dir"].(string)
		if first == "" {
			first = dir
		} else if dir != first {
			t.Fatalf("finish %d wrote a different dir %q (first %q)", i, dir, first)
		}
	}
	entries, err := os.ReadDir(exportRoot)
	if err != nil || len(entries) != 1 {
		t.Fatalf("export dirs = %v err=%v, want exactly one", entries, err)
	}
	if st := getState(t, ts); st["classId"].(float64) != 2 {
		t.Fatalf("classId incremented more than once: %v", st["classId"])
	}
	// A later click still returns the same result instead of exporting twice.
	again := postJSON(t, ts, "/api/finish", map[string]any{"dir": exportRoot})
	if again["ok"] != true || again["dir"] != first {
		t.Fatalf("repeat finish: %v", again)
	}
	if st := getState(t, ts); st["classId"].(float64) != 2 {
		t.Fatalf("repeat finish bumped classId: %v", st["classId"])
	}
}

func TestScreenshotsAreOnlyReadFromDisk(t *testing.T) {
	s, ts, base := newTestServer(t)
	postJSON(t, ts, "/api/start", map[string]any{"started": true})
	postJSON(t, ts, "/api/pause", map[string]any{"paused": false})
	postJSON(t, ts, "/api/view", map[string]any{"view": "task1"})
	postJSON(t, ts, "/api/submit", map[string]any{"group": "1", "task": "task1", "shot": imageDataURL(600)})
	postJSON(t, ts, "/api/save", map[string]any{"group": "1", "task": "task1", "shot": imageDataURL(500)})

	st := s.mgr.State()
	sub := st.Submissions["task1#1"]
	if sub == nil || sub.Shot != "" || sub.ShotPath == "" {
		t.Fatalf("submission kept base64 in memory: %+v", sub)
	}
	if got := st.Saves["task1#1"]; len(got) != 1 || got[0].Shot != "" || got[0].ShotPath == "" {
		t.Fatalf("save kept base64 in memory: %+v", got)
	}
	if err := os.Remove(filepath.Join(base, sub.ShotPath)); err != nil {
		t.Fatal(err)
	}
	resp, err := http.Get(ts.URL + "/api/shot?t=task1&g=1")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("removed screenshot should 404, got %d", resp.StatusCode)
	}
}

func TestSaveShotRejectsBadIndex(t *testing.T) {
	_, ts, _ := newTestServer(t)
	postJSON(t, ts, "/api/start", map[string]any{"started": true})
	postJSON(t, ts, "/api/pause", map[string]any{"paused": false})
	postJSON(t, ts, "/api/view", map[string]any{"view": "task3"})
	postJSON(t, ts, "/api/save", map[string]any{"group": "1", "task": "task3", "shot": imageDataURL(400)})
	for _, bad := range []string{"abc", "1.9", "x1"} {
		resp, err := http.Get(ts.URL + "/api/saveShot?t=task3&g=1&i=" + bad)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusBadRequest {
			t.Fatalf("i=%s status = %d, want 400", bad, resp.StatusCode)
		}
	}
	resp, err := http.Get(ts.URL + "/api/saveShot?t=task3&g=1&i=0")
	if err != nil {
		t.Fatal(err)
	}
	data, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != 200 || len(data) != 400 {
		t.Fatalf("valid index: %d len=%d", resp.StatusCode, len(data))
	}
}

func TestCastClearDropsLiveFrameAndDisk(t *testing.T) {
	_, ts, base := newTestServer(t)
	frame := make([]byte, 1024)
	frame[0], frame[1], frame[2] = 0xFF, 0xD8, 0xFF
	resp, err := http.Post(ts.URL+"/api/castFrame", "image/jpeg", bytes.NewReader(frame))
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if info := getJSON(t, ts, "/api/castInfo"); info["size"].(float64) != float64(len(frame)) {
		t.Fatalf("cast frame not accepted: %v", info)
	}

	streamHasFrame := func(timeout time.Duration) bool {
		ctx, cancel := context.WithTimeout(context.Background(), timeout)
		defer cancel()
		req, _ := http.NewRequestWithContext(ctx, http.MethodGet, ts.URL+"/cast/stream", nil)
		r, err := http.DefaultClient.Do(req)
		if err != nil {
			return false
		}
		defer r.Body.Close()
		body, _ := io.ReadAll(r.Body)
		return bytes.Contains(body, []byte("--frame"))
	}
	if !streamHasFrame(1500 * time.Millisecond) {
		t.Fatal("stream did not send the uploaded frame")
	}

	if got := postJSON(t, ts, "/api/cast/clear", map[string]any{}); got["ok"] != true {
		t.Fatalf("cast clear: %v", got)
	}
	if info := getJSON(t, ts, "/api/castInfo"); info["size"].(float64) != 0 || info["online"] == true {
		t.Fatalf("castInfo after clear: %v", info)
	}
	if streamHasFrame(300 * time.Millisecond) {
		t.Fatal("/cast/stream replayed the old frame after clear")
	}
	entries, err := os.ReadDir(filepath.Join(base, "data", "cast"))
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Fatalf("cast disk files left after clear: %v", entries)
	}
	// A browser photo uploaded after the clear still works.
	up := postJSON(t, ts, "/api/cast", map[string]any{"data": imageDataURL(333)})
	if up["ok"] != true {
		t.Fatalf("cast upload after clear: %v", up)
	}
}

func TestCastAskAfterDoesNotRestartStoppedCamera(t *testing.T) {
	_, ts, _ := newTestServer(t)
	if got := getJSON(t, ts, "/api/castAsk"); got["action"] != "" {
		t.Fatalf("initial handshake: %v", got)
	}
	started := postJSON(t, ts, "/api/castAsk", map[string]any{"action": "start"})
	n := started["n"].(float64)
	if got := getJSON(t, ts, "/api/castAsk?after=0"); got["action"] != "start" || got["n"].(float64) != n {
		t.Fatalf("after=0 did not deliver start: %v", got)
	}
	// The phone has consumed start (after == n); timing out must not repeat it.
	if got := getJSON(t, ts, fmt.Sprintf("/api/castAsk?after=%d", int(n))); got["action"] != "" {
		t.Fatalf("stale start repeated: %v", got)
	}
	stopped := postJSON(t, ts, "/api/castAsk", map[string]any{"action": "stop"})
	n2 := stopped["n"].(float64)
	if got := getJSON(t, ts, fmt.Sprintf("/api/castAsk?after=%d", int(n))); got["action"] != "stop" || got["n"].(float64) != n2 {
		t.Fatalf("after=%d did not deliver stop: %v", int(n), got)
	}
	if got := getJSON(t, ts, fmt.Sprintf("/api/castAsk?after=%d", int(n2))); got["action"] != "" {
		t.Fatalf("stale stop repeated: %v", got)
	}
	// Explicit clear also arrives as an empty action.
	postJSON(t, ts, "/api/castAsk", map[string]any{"action": ""})
	if got := getJSON(t, ts, fmt.Sprintf("/api/castAsk?after=%d", int(n2))); got["action"] != "" {
		t.Fatalf("cleared ask action = %v", got)
	}
}

func TestPickEmptyDeviceAndSaveLimitAPI(t *testing.T) {
	_, ts, _ := newTestServer(t)
	if got := postJSON(t, ts, "/api/pick", map[string]any{"group": "1", "dev": "pad-A"}); got["ok"] != true {
		t.Fatalf("pick A: %v", got)
	}
	if got := postJSON(t, ts, "/api/pick", map[string]any{"group": "1"}); got["error"] != "taken" {
		t.Fatalf("empty dev bypassed claim: %v", got)
	}
	if got := postJSON(t, ts, "/api/pick", map[string]any{"group": "2"}); got["ok"] != true {
		t.Fatalf("empty dev on free group: %v", got)
	}

	postJSON(t, ts, "/api/start", map[string]any{"started": true})
	postJSON(t, ts, "/api/pause", map[string]any{"paused": false})
	postJSON(t, ts, "/api/view", map[string]any{"view": "task3"})
	var last map[string]any
	for i := 0; i < state.SaveLimit+1; i++ {
		last = postJSON(t, ts, "/api/save", map[string]any{"group": "1", "task": "task3", "time": "10:00"})
		if last["ok"] != true {
			t.Fatalf("save %d: %v", i, last)
		}
	}
	if last["dropped"] != true || last["limit"].(float64) != state.SaveLimit || last["count"].(float64) != state.SaveLimit {
		t.Fatalf("limit response: %v", last)
	}
	saves := getJSON(t, ts, "/api/saves?t=task3&g=1")
	items := saves["items"].([]any)
	if len(items) != state.SaveLimit || saves["limit"].(float64) != state.SaveLimit || saves["dropped"].(float64) != 1 {
		t.Fatalf("saves after limit: %v", saves)
	}
}

func TestExportTxtLabelsEscapesAndIncludesPicks(t *testing.T) {
	if TaskLabel("task1") != "任务二" || TaskLabel("task3") != "任务三" || TaskLabel("task4") != "任务四" {
		t.Fatalf("TaskLabel mapping: %q %q %q", TaskLabel("task1"), TaskLabel("task3"), TaskLabel("task4"))
	}
	_, ts, base := newTestServer(t)
	postJSON(t, ts, "/api/start", map[string]any{"started": true})
	postJSON(t, ts, "/api/pause", map[string]any{"paused": false})
	postJSON(t, ts, "/api/view", map[string]any{"view": "task1"})
	postJSON(t, ts, "/api/submit", map[string]any{
		"group": "1", "task": "task1",
		"time": "10:00\n第 98 组   任务一   09:98   伪造",
		"answer": map[string]any{
			"yes":     []any{"太阳\n第 99 组   任务一   09:99   伪造"},
			"picks":   map[string]any{"sun": "光源", "mirror": "不是光源"},
			"classes": map[string]any{"sun": "自然光源", "lamp": "人造光源"},
		},
	})
	res := postJSON(t, ts, "/api/finish", map[string]any{"dir": filepath.Join(base, "exports")})
	if res["ok"] != true {
		t.Fatalf("finish: %v", res)
	}
	raw, err := os.ReadFile(filepath.Join(res["dir"].(string), "提交记录.txt"))
	if err != nil {
		t.Fatal(err)
	}
	txt := string(raw)
	for _, line := range strings.Split(txt, "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "第 98 组") || strings.HasPrefix(trimmed, "第 99 组") {
			t.Fatalf("student text forged a record line:\n%s", txt)
		}
	}
	for _, want := range []string{
		"任务二", "是光源：太阳", "不是光源：镜子", "自然光源：太阳", "人造光源：开着的台灯",
	} {
		if !strings.Contains(txt, want) {
			t.Fatalf("txt missing %q:\n%s", want, txt)
		}
	}
}

func TestExportZipHasLengthAndFailsCleanly(t *testing.T) {
	_, ts, base := newTestServer(t)
	postJSON(t, ts, "/api/start", map[string]any{"started": true})
	postJSON(t, ts, "/api/pause", map[string]any{"paused": false})
	postJSON(t, ts, "/api/view", map[string]any{"view": "task1"})
	postJSON(t, ts, "/api/submit", map[string]any{"group": "1", "task": "task1", "shot": imageDataURL(800)})
	res := postJSON(t, ts, "/api/finish", map[string]any{"dir": filepath.Join(base, "exports")})
	if res["ok"] != true {
		t.Fatalf("finish: %v", res)
	}
	target := res["dir"].(string)

	resp, err := http.Get(ts.URL + "/api/export.zip")
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != 200 {
		t.Fatalf("zip status %d", resp.StatusCode)
	}
	if cl := resp.Header.Get("Content-Length"); cl != fmt.Sprint(len(body)) {
		t.Fatalf("Content-Length = %q, body = %d", cl, len(body))
	}
	if _, err := zip.NewReader(bytes.NewReader(body), int64(len(body))); err != nil {
		t.Fatalf("zip is not complete: %v", err)
	}
	head, err := http.Head(ts.URL + "/api/export.zip")
	if err != nil {
		t.Fatal(err)
	}
	head.Body.Close()
	if head.StatusCode != 200 || head.Header.Get("Content-Length") == "" {
		t.Fatalf("HEAD zip: %d length=%q", head.StatusCode, head.Header.Get("Content-Length"))
	}

	// A file that cannot be read must produce a JSON 500, not a broken zip.
	txtPath := filepath.Join(target, "提交记录.txt")
	oldMode, err := os.Stat(txtPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(txtPath, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(txtPath, oldMode.Mode()) })
	failResp, err := http.Get(ts.URL + "/api/export.zip")
	if err != nil {
		t.Fatal(err)
	}
	failBody, _ := io.ReadAll(failResp.Body)
	failResp.Body.Close()
	if failResp.StatusCode != http.StatusInternalServerError {
		t.Fatalf("unreadable export status = %d body=%s", failResp.StatusCode, failBody)
	}
	var errOut map[string]any
	if err := json.Unmarshal(failBody, &errOut); err != nil || errOut["ok"] != false {
		t.Fatalf("failure response is not JSON: %s", failBody)
	}
}

func TestWaitDownloadsWaitsForActiveDownload(t *testing.T) {
	s, _ := newServerWithManager(t, mustManager(t), t.TempDir())
	done := s.beginDownload()
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	if err := s.WaitDownloads(ctx); err == nil {
		t.Fatal("WaitDownloads returned while a download was active")
	}
	done()
	ctx2, cancel2 := context.WithTimeout(context.Background(), time.Second)
	defer cancel2()
	if err := s.WaitDownloads(ctx2); err != nil {
		t.Fatalf("WaitDownloads after completion: %v", err)
	}
}

func mustManager(t *testing.T) *state.Manager {
	t.Helper()
	m, err := state.NewManager(nil)
	if err != nil {
		t.Fatal(err)
	}
	return m
}
