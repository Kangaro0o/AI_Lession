package state

import (
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"testing"
)

func TestDefaults(t *testing.T) {
	s := New()
	s.Normalize()
	if s.ClassID != 1 || s.Round != 1 || !s.Paused || !s.Accepting || s.Started || s.Finished {
		t.Fatalf("unexpected defaults: %+v", s)
	}
	if s.GroupMax != GroupMax || s.Site != SiteName {
		t.Fatalf("bad server defaults: %+v", s)
	}
}

type memPersister struct {
	saved *State
}

func (m *memPersister) Load() (*State, error) { return nil, nil }
func (m *memPersister) Save(s *State) error {
	c := s.Clone()
	m.saved = &c
	return nil
}

func TestStartClearsPreviousLesson(t *testing.T) {
	m, _ := NewManager(&memPersister{})
	m.st.Started = false
	m.st.Submissions["task1#1"] = &Submission{Group: "1", Task: "task1"}
	m.st.Annot = []Stroke{{Color: "#f00", Width: 3, Pts: [][2]float64{{0, 0}, {1, 1}}}}
	ver, _ := m.Start(true)
	if !m.st.Started || m.st.Paused != true || m.st.Accepting {
		t.Fatalf("start flags wrong: %+v", m.st)
	}
	if len(m.st.Submissions) != 0 || len(m.st.Annot) != 0 {
		t.Fatalf("start should clear answers/annotations")
	}
	if m.st.AnnotSeq != 1 {
		t.Fatalf("annotSeq = %d", m.st.AnnotSeq)
	}
	if ver != 1 {
		t.Fatalf("version = %d", ver)
	}
}

func TestPauseArchivesRound(t *testing.T) {
	m, _ := NewManager(&memPersister{})
	m.Start(true)
	m.st.Submissions["task1#1"] = &Submission{Group: "1", Task: "task1"}
	m.Pause(false) // continue with data => archive as round 1
	if len(m.st.Submissions) != 0 {
		t.Fatalf("submissions should be cleared")
	}
	if m.st.Round != 2 || len(m.st.Rounds["1"]) != 1 {
		t.Fatalf("round state: %d %#v", m.st.Round, m.st.Rounds)
	}
	if !m.st.Accepting || m.st.Paused {
		t.Fatalf("continue should unlock")
	}
	m.st.Submissions["task1#2"] = &Submission{Group: "2", Task: "task1"}
	m.Pause(true)
	if m.st.Accepting || !m.st.Paused {
		t.Fatalf("pause should lock")
	}
	if len(m.st.Submissions) != 1 {
		t.Fatalf("pausing must not clear answers")
	}
}

func TestPickConflict(t *testing.T) {
	m, _ := NewManager(&memPersister{})
	if _, code, _ := m.Pick("01", "devA"); code != "" {
		t.Fatalf("pick A: %s", code)
	}
	if _, ok := m.st.Picked["1"]; !ok {
		t.Fatalf("group \"01\" was not normalised: %#v", m.st.Picked)
	}
	if _, code, _ := m.Pick("1", "devA"); code != "" {
		t.Fatalf("same device re-pick: %s", code)
	}
	if _, code, _ := m.Pick("1", "devB"); code != "taken" {
		t.Fatalf("expected taken, got %q", code)
	}
	if _, code, _ := m.Pick("99", "devA"); code != "bad group" {
		t.Fatalf("expected bad group, got %q", code)
	}
	// 同一台平板换组：旧组被释放，只保留新组
	if _, code, _ := m.Pick("2", "devA"); code != "" {
		t.Fatalf("move devA to group 2: %s", code)
	}
	if _, ok := m.st.Picked["1"]; ok {
		t.Fatalf("devA still holds group 1 after moving: %#v", m.st.Picked)
	}
	if p := m.st.Picked["2"]; p == nil || p.Dev != "devA" {
		t.Fatalf("devA did not take group 2: %#v", m.st.Picked)
	}
	// 旧组释放后，别的平板可以选
	if _, code, _ := m.Pick("1", "devB"); code != "" {
		t.Fatalf("pick released group: %s", code)
	}
	m.Kick("1")
	if _, code, _ := m.Pick("1", "devB"); code != "" {
		t.Fatalf("after kick: %s", code)
	}
}

func TestSubmitRulesAndOverwrite(t *testing.T) {
	m, _ := NewManager(&memPersister{})
	if _, code, _ := m.Submit(Submission{Group: "1", Task: "task1"}); code != "not_started" {
		t.Fatalf("expected not_started, got %q", code)
	}
	m.Start(true)
	v := "task1"
	m.SetView(&v)
	m.Pause(false)
	ver1, code, _ := m.Submit(Submission{Group: "01", Task: "task1", Answer: map[string]any{"yes": []any{"a"}}})
	if code != "" || ver1 == 0 {
		t.Fatalf("submit: %d %q", ver1, code)
	}
	if _, ok := m.st.Submissions["task1#1"]; !ok {
		t.Fatalf("group \"01\" was not normalised to \"1\": %#v", m.st.Submissions)
	}
	if _, code, _ := m.Submit(Submission{Group: "2", Task: "task3"}); code != "not_current" {
		t.Fatalf("expected not_current, got %q", code)
	}
	ver2, code, _ := m.Submit(Submission{Group: "1", Task: "task1", Answer: map[string]any{"yes": []any{"b"}}})
	if code != "" {
		t.Fatalf("overwrite submit: %q", code)
	}
	if ver2 <= ver1 {
		t.Fatalf("overwrite did not bump version: %d -> %d", ver1, ver2)
	}
	if len(m.st.Submissions) != 1 {
		t.Fatalf("overwrite added a row")
	}
	got := m.st.Submissions["task1#1"].Answer.(map[string]any)["yes"].([]any)[0]
	if got != "b" {
		t.Fatalf("latest submit should win, got %v", got)
	}
	if _, code, _ := m.Submit(Submission{Group: "abc", Task: "task1"}); code != "bad group" {
		t.Fatalf("non-numeric group: %q", code)
	}
	if _, code, _ := m.Submit(Submission{Group: "16", Task: "task1"}); code != "bad group" {
		t.Fatalf("out-of-range group: %q", code)
	}
	// Empty group keeps the original server's "未编号" fallback, and the
	// sentinel is idempotent when normalisation runs twice.
	if _, code, _ := m.Submit(Submission{Group: "", Task: "task1", Answer: map[string]any{}}); code != "" {
		t.Fatalf("empty group submit: %q", code)
	}
	if _, ok := m.st.Submissions["task1#未编号"]; !ok {
		t.Fatalf("empty group did not use the 未编号 key")
	}
}

func TestGroupNormalization(t *testing.T) {
	for _, in := range []string{"1", "01", " 001 ", "15"} {
		got, err := NormalizeGroup(in)
		if err != nil {
			t.Fatalf("NormalizeGroup(%q): %v", in, err)
		}
		want := in
		switch in {
		case "01":
			want = "1"
		case " 001 ":
			want = "1"
		}
		if got != want {
			t.Fatalf("NormalizeGroup(%q)=%q want %q", in, got, want)
		}
	}
	for _, in := range []string{"", "0", "16", "abc", "1.0", "+1", "-1", "１"} {
		if _, err := NormalizeGroup(in); err == nil {
			t.Fatalf("NormalizeGroup(%q) should fail", in)
		}
	}
	for _, in := range []string{"", "   ", "未编号"} {
		if got, err := NormalizeSubmitGroup(in); err != nil || got != "未编号" {
			t.Fatalf("NormalizeSubmitGroup(%q) = %q, %v", in, got, err)
		}
	}
}

func TestAnnotations(t *testing.T) {
	m, _ := NewManager(&memPersister{})
	seq, count, _ := m.Annot("add", Stroke{Color: "#ff3b30", Width: 3, Pts: [][2]float64{{0.1, 0.2}, {0.3, 0.4}}})
	if seq != 1 || count != 1 {
		t.Fatalf("add: %d %d", seq, count)
	}
	if m.st.Annot[0].Pts[0][0] != 0.1 {
		t.Fatalf("point changed: %#v", m.st.Annot[0])
	}
	m.Annot("add", Stroke{Pts: [][2]float64{{0, 0}}}) // one point is ignored
	if len(m.st.Annot) != 1 {
		t.Fatalf("single-point stroke should be ignored")
	}
	m.Annot("undo", Stroke{})
	if len(m.st.Annot) != 0 {
		t.Fatalf("undo failed")
	}
	m.Annot("add", Stroke{Pts: [][2]float64{{0, 0}, {1, 1}}})
	m.Annot("clear", Stroke{})
	if len(m.st.Annot) != 0 {
		t.Fatalf("clear failed")
	}
}

func TestFinishReset(t *testing.T) {
	m, _ := NewManager(&memPersister{})
	m.Start(true)
	m.st.Submissions["task1#1"] = &Submission{Group: "1", Task: "task1"}
	m.st.Saves["task3#1"] = []Save{{Time: "10:00"}}
	m.FinishReset()
	st := m.st
	if !st.Finished || st.Started || st.ClassID != 2 || st.Round != 1 || len(st.Submissions) != 0 || len(st.Saves) != 0 {
		t.Fatalf("finish reset wrong: %+v", st)
	}
}

func TestToViewStripsShotsAndCountsSaves(t *testing.T) {
	s := New()
	s.Submissions["task1#1"] = &Submission{Group: "1", Task: "task1", Shot: "data:image/jpeg;base64,AAA"}
	s.Saves["task3#1"] = []Save{{Shot: "x"}, {Shot: ""}}
	v := s.ToView()
	if v.Submissions["task1#1"].Shot != "" {
		t.Fatalf("shot leaked")
	}
	if v.Saves["task3#1"] != 2 {
		t.Fatalf("save count = %d", v.Saves["task3#1"])
	}
}

func TestTaskPageSetAndBounds(t *testing.T) {
	m, _ := NewManager(&memPersister{})
	ver, err := m.SetTaskPage(2)
	if err != nil || ver == 0 {
		t.Fatalf("SetTaskPage(2): ver=%d err=%v", ver, err)
	}
	if m.st.TaskPage != 2 {
		t.Fatalf("TaskPage = %d, want 2", m.st.TaskPage)
	}
	for _, p := range []int{0, -1, 5, 100} {
		if _, err := m.SetTaskPage(p); err == nil {
			t.Fatalf("SetTaskPage(%d) should be rejected", p)
		}
	}
	if m.st.TaskPage != 2 {
		t.Fatalf("rejected page changed state: %d", m.st.TaskPage)
	}
	// The same value is still broadcast (version bumps).
	ver2, err := m.SetTaskPage(2)
	if err != nil || ver2 <= ver {
		t.Fatalf("re-broadcast ver=%d (was %d) err=%v", ver2, ver, err)
	}
}

func TestTaskPageResetsWithView(t *testing.T) {
	m, _ := NewManager(&memPersister{})
	task1, task3 := "task1", "task3"

	if _, err := m.SetView(&task1); err != nil {
		t.Fatal(err)
	}
	if m.st.TaskPage != 1 {
		t.Fatalf("entering task1 should set page 1, got %d", m.st.TaskPage)
	}
	m.SetTaskPage(4)

	// Clicking the current 任务二 tab again must not reset the page.
	if _, err := m.SetView(&task1); err != nil {
		t.Fatal(err)
	}
	if m.st.TaskPage != 4 {
		t.Fatalf("repeat same view reset page to %d", m.st.TaskPage)
	}

	// Leaving task1 clears the page.
	if _, err := m.SetView(&task3); err != nil {
		t.Fatal(err)
	}
	if m.st.TaskPage != 0 {
		t.Fatalf("leaving task1 should clear page, got %d", m.st.TaskPage)
	}

	// Re-entering resets to 1, and clearing the view also clears the page.
	m.SetView(&task1)
	if m.st.TaskPage != 1 {
		t.Fatalf("re-entering task1: %d", m.st.TaskPage)
	}
	m.SetTaskPage(3)
	m.SetView(nil)
	if m.st.TaskPage != 0 {
		t.Fatalf("nil view should clear page, got %d", m.st.TaskPage)
	}

	m.SetView(&task1)
	m.SetTaskPage(2)
	m.ResetEphemeral()
	if m.st.TaskPage != 0 {
		t.Fatalf("ResetEphemeral should clear page, got %d", m.st.TaskPage)
	}

	m.SetView(&task1)
	m.SetTaskPage(2)
	m.FinishReset()
	if m.st.TaskPage != 0 {
		t.Fatalf("FinishReset should clear page, got %d", m.st.TaskPage)
	}
}

func TestStateViewIncludesTaskPage(t *testing.T) {
	s := New()
	s.TaskPage = 2
	v := s.ToView()
	if v.TaskPage != 2 {
		t.Fatalf("ToView TaskPage = %d", v.TaskPage)
	}
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), `"taskPage":2`) {
		t.Fatalf("serialised StateView missing taskPage: %s", b)
	}
}

// flakyPersister keeps the latest snapshot in memory and can be told to fail
// the next Save, simulating a full disk / locked database.
type flakyPersister struct {
	mu    sync.Mutex
	saved *State
	fail  bool
}

func (p *flakyPersister) Load() (*State, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.saved == nil {
		return nil, nil
	}
	c := p.saved.Clone()
	return &c, nil
}

func (p *flakyPersister) Save(s *State) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.fail {
		return errors.New("database is locked")
	}
	c := s.Clone()
	p.saved = &c
	return nil
}

func (p *flakyPersister) setFail(v bool) {
	p.mu.Lock()
	p.fail = v
	p.mu.Unlock()
}

func TestRestartKeepsArchivedRounds(t *testing.T) {
	p := &flakyPersister{}
	m, err := NewManager(p)
	if err != nil {
		t.Fatal(err)
	}
	m.Start(true)
	v := "task1"
	m.SetView(&v)
	m.Pause(false)
	if _, code, _ := m.Submit(Submission{Group: "1", Task: "task1", Answer: map[string]any{}}); code != "" {
		t.Fatalf("submit: %s", code)
	}
	if _, err := m.Pause(false); err != nil { // archive round 1, round becomes 2
		t.Fatal(err)
	}
	if len(m.st.Rounds["1"]) != 1 || m.st.Round != 2 {
		t.Fatalf("pre-restart rounds: %#v round=%d", m.st.Rounds, m.st.Round)
	}

	// A fresh Manager loads the persisted snapshot, then main calls
	// ResetEphemeral just like a real restart.
	m2, err := NewManager(p)
	if err != nil {
		t.Fatal(err)
	}
	if err := m2.ResetEphemeral(); err != nil {
		t.Fatal(err)
	}
	st := m2.State()
	if st.Round != 2 {
		t.Fatalf("round after restart = %d, want 2", st.Round)
	}
	if len(st.Rounds["1"]) != 1 {
		t.Fatalf("archived round lost after restart: %#v", st.Rounds)
	}
	if st.Started || !st.Paused || st.View != nil {
		t.Fatalf("live controls should reset: %+v", st)
	}
}

func TestPersistFailureRollsBack(t *testing.T) {
	p := &flakyPersister{}
	m, _ := NewManager(p)
	if _, err := m.Start(true); err != nil {
		t.Fatal(err)
	}
	v := "task1"
	if _, err := m.SetView(&v); err != nil {
		t.Fatal(err)
	}
	if _, err := m.Pause(false); err != nil {
		t.Fatal(err)
	}
	verBefore := m.State().Version
	p.setFail(true)

	if _, _, err := m.Pick("1", "pad-A"); !errors.Is(err, ErrPersist) {
		t.Fatalf("Pick error = %v, want ErrPersist", err)
	}
	if got := m.State(); got.Version != verBefore || len(got.Picked) != 0 {
		t.Fatalf("failed pick changed memory: version=%d picked=%#v", got.Version, got.Picked)
	}
	if _, _, err := m.Submit(Submission{Group: "1", Task: "task1", Answer: map[string]any{}}); !errors.Is(err, ErrPersist) {
		t.Fatalf("Submit error = %v, want ErrPersist", err)
	}
	if got := m.State(); len(got.Submissions) != 0 {
		t.Fatalf("failed submit changed memory: %#v", got.Submissions)
	}
	if _, _, err := m.SaveSnapshot("task1", "1", Save{Time: "10:00"}); !errors.Is(err, ErrPersist) {
		t.Fatalf("SaveSnapshot error = %v, want ErrPersist", err)
	}
	if got := m.State(); len(got.Saves) != 0 {
		t.Fatalf("failed save changed memory: %#v", got.Saves)
	}
	if _, err := m.Pause(true); !errors.Is(err, ErrPersist) {
		t.Fatalf("Pause error = %v, want ErrPersist", err)
	}
	if got := m.State(); !got.Accepting || got.Paused {
		t.Fatalf("failed pause changed memory: paused=%v accepting=%v", got.Paused, got.Accepting)
	}
}

func TestPickEmptyDeviceCannotBypassClaim(t *testing.T) {
	m, _ := NewManager(&memPersister{})
	if _, code, _ := m.Pick("1", "pad-A"); code != "" {
		t.Fatalf("pick A: %s", code)
	}
	// An empty dev must not steal or clear an existing claim.
	if _, code, _ := m.Pick("1", ""); code != "taken" {
		t.Fatalf("empty dev on claimed group: %q, want taken", code)
	}
	if p := m.st.Picked["1"]; p == nil || p.Dev != "pad-A" {
		t.Fatalf("claim was overwritten: %#v", m.st.Picked)
	}
	// A free group with an empty dev is allowed and recorded as an empty
	// device; it cannot block the group forever for a real tablet.
	if _, code, _ := m.Pick("2", ""); code != "" {
		t.Fatalf("empty dev on free group: %q", code)
	}
	if p := m.st.Picked["2"]; p == nil || p.Dev != "" {
		t.Fatalf("empty-dev pick not recorded: %#v", m.st.Picked["2"])
	}
	if _, code, _ := m.Pick("2", "pad-B"); code != "" {
		t.Fatalf("real tablet should take over empty claim: %q", code)
	}
}

func TestSaveLimitReportsDropped(t *testing.T) {
	m, _ := NewManager(&memPersister{})
	m.Start(true)
	var last SaveResult
	for i := 0; i < SaveLimit+1; i++ {
		res, code, err := m.SaveSnapshot("task3", "1", Save{Time: "10:00"})
		if err != nil || code != "" {
			t.Fatalf("save %d: %s %v", i, code, err)
		}
		last = res
	}
	if last.Count != SaveLimit || last.Limit != SaveLimit || !last.Dropped || last.DroppedTotal != 1 {
		t.Fatalf("limit result: %+v", last)
	}
	if got := len(m.st.Saves["task3#1"]); got != SaveLimit {
		t.Fatalf("kept %d saves", got)
	}
	if got := m.st.SaveDropped["task3#1"]; got != 1 {
		t.Fatalf("dropped counter = %d", got)
	}
}

func TestStartClearsFinished(t *testing.T) {
	m, _ := NewManager(&memPersister{})
	m.Start(true)
	m.FinishReset()
	if !m.st.Finished {
		t.Fatal("finish did not set finished")
	}
	if _, err := m.Start(true); err != nil {
		t.Fatal(err)
	}
	st := m.State()
	if st.Finished {
		t.Fatalf("Start did not clear finished: %+v", st)
	}
	if !st.Started || !st.Paused || st.Accepting {
		t.Fatalf("new lesson controls: %+v", st)
	}
}

func TestBeginFinishRejectsLaterSubmits(t *testing.T) {
	m, _ := NewManager(&memPersister{})
	m.Start(true)
	v := "task1"
	m.SetView(&v)
	m.Pause(false)
	m.Submit(Submission{Group: "1", Task: "task1", Answer: map[string]any{}})
	if err := m.BeginFinish(); err != nil {
		t.Fatal(err)
	}
	if _, code, _ := m.Submit(Submission{Group: "2", Task: "task1", Answer: map[string]any{}}); code != "not_started" {
		t.Fatalf("submit after BeginFinish = %q, want not_started", code)
	}
	if got := len(m.State().Submissions); got != 1 {
		t.Fatalf("BeginFinish must keep the snapshot, got %d submissions", got)
	}
}
