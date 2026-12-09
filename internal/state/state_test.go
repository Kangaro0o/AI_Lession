package state

import "testing"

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
	ver := m.Start(true)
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
	if _, code := m.Pick("01", "devA"); code != "" {
		t.Fatalf("pick A: %s", code)
	}
	if _, ok := m.st.Picked["1"]; !ok {
		t.Fatalf("group \"01\" was not normalised: %#v", m.st.Picked)
	}
	if _, code := m.Pick("1", "devA"); code != "" {
		t.Fatalf("same device re-pick: %s", code)
	}
	if _, code := m.Pick("1", "devB"); code != "taken" {
		t.Fatalf("expected taken, got %q", code)
	}
	if _, code := m.Pick("99", "devA"); code != "bad group" {
		t.Fatalf("expected bad group, got %q", code)
	}
	m.Kick("1")
	if _, code := m.Pick("1", "devB"); code != "" {
		t.Fatalf("after kick: %s", code)
	}
}

func TestSubmitRulesAndOverwrite(t *testing.T) {
	m, _ := NewManager(&memPersister{})
	if _, code := m.Submit(Submission{Group: "1", Task: "task1"}); code != "not_started" {
		t.Fatalf("expected not_started, got %q", code)
	}
	m.Start(true)
	v := "task1"
	m.SetView(&v)
	m.Pause(false)
	ver1, code := m.Submit(Submission{Group: "01", Task: "task1", Answer: map[string]any{"yes": []any{"a"}}})
	if code != "" || ver1 == 0 {
		t.Fatalf("submit: %d %q", ver1, code)
	}
	if _, ok := m.st.Submissions["task1#1"]; !ok {
		t.Fatalf("group \"01\" was not normalised to \"1\": %#v", m.st.Submissions)
	}
	if _, code := m.Submit(Submission{Group: "2", Task: "task3"}); code != "not_current" {
		t.Fatalf("expected not_current, got %q", code)
	}
	ver2, code := m.Submit(Submission{Group: "1", Task: "task1", Answer: map[string]any{"yes": []any{"b"}}})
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
	if _, code := m.Submit(Submission{Group: "abc", Task: "task1"}); code != "bad group" {
		t.Fatalf("non-numeric group: %q", code)
	}
	if _, code := m.Submit(Submission{Group: "16", Task: "task1"}); code != "bad group" {
		t.Fatalf("out-of-range group: %q", code)
	}
	// Empty group keeps the original server's "未编号" fallback, and the
	// sentinel is idempotent when normalisation runs twice.
	if _, code := m.Submit(Submission{Group: "", Task: "task1", Answer: map[string]any{}}); code != "" {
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
	seq, count := m.Annot("add", Stroke{Color: "#ff3b30", Width: 3, Pts: [][2]float64{{0.1, 0.2}, {0.3, 0.4}}})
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
