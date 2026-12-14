package store

import (
	"path/filepath"
	"testing"

	"github.com/Kangaro0o/AI_Lession/internal/state"
)

func TestSaveLoadRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "data", "classroom.db")
	st, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	m, err := state.NewManager(st)
	if err != nil {
		t.Fatal(err)
	}
	m.SetServerInfo("http://192.0.2.1:8100", state.SiteName, 15)
	m.Start(true)
	v := "task1"
	m.SetView(&v)
	m.Pause(false)
	if _, code, _ := m.Submit(state.Submission{
		Group: "3", Task: "task1", Answer: map[string]any{"yes": []any{"台灯"}},
		ShotPath: "photos/r1-task1-g3-submit.jpg", Time: "10:01",
	}); code != "" {
		t.Fatalf("submit: %s", code)
	}
	m.Annot("add", state.Stroke{Color: "#ff3b30", Width: 3, Pts: [][2]float64{{0.1, 0.2}, {0.3, 0.4}}})

	var subs, annots int
	if err := st.DB().QueryRow(`SELECT count(*) FROM submissions`).Scan(&subs); err != nil {
		t.Fatal(err)
	}
	if err := st.DB().QueryRow(`SELECT count(*) FROM annotations`).Scan(&annots); err != nil {
		t.Fatal(err)
	}
	if subs != 1 || annots != 1 {
		t.Fatalf("normalized tables: subs=%d annots=%d", subs, annots)
	}
	st.Close()

	st2, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer st2.Close()
	loaded, err := st2.Load()
	if err != nil {
		t.Fatal(err)
	}
	if loaded == nil {
		t.Fatal("no state loaded")
	}
	sub := loaded.Submissions["task1#3"]
	if sub == nil || sub.Answer == nil || sub.ShotPath == "" {
		t.Fatalf("submission lost: %+v", sub)
	}
	if len(loaded.Annot) != 1 || loaded.Annot[0].Color != "#ff3b30" {
		t.Fatalf("annotation lost: %+v", loaded.Annot)
	}

	m2, err := state.NewManager(st2)
	if err != nil {
		t.Fatal(err)
	}
	m2.ResetEphemeral()
	// Restart keeps answers but resets the live lesson.
	after, _ := st2.Load()
	if len(after.Submissions) != 1 || after.Started || after.View != nil {
		t.Fatalf("restart semantics: %+v", after)
	}
}

func TestFinishClearsRows(t *testing.T) {
	path := filepath.Join(t.TempDir(), "classroom.db")
	st, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	m, _ := state.NewManager(st)
	m.Start(true)
	m.Submit(state.Submission{Group: "1", Task: "task1", Answer: map[string]any{}})
	m.FinishReset()

	var subs, annots, classes int
	_ = st.DB().QueryRow(`SELECT count(*) FROM submissions`).Scan(&subs)
	_ = st.DB().QueryRow(`SELECT count(*) FROM annotations`).Scan(&annots)
	_ = st.DB().QueryRow(`SELECT count(*) FROM classes`).Scan(&classes)
	if subs != 0 || annots != 0 || classes != 1 {
		t.Fatalf("residue: subs=%d annots=%d classes=%d", subs, annots, classes)
	}
}

func TestRoundsSurviveRestart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "classroom.db")
	st, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	m, err := state.NewManager(st)
	if err != nil {
		t.Fatal(err)
	}
	m.Start(true)
	v := "task1"
	m.SetView(&v)
	m.Pause(false)
	if _, code, _ := m.Submit(state.Submission{Group: "1", Task: "task1", Answer: map[string]any{}}); code != "" {
		t.Fatalf("submit: %s", code)
	}
	if _, err := m.Pause(false); err != nil { // archive round 1, round = 2
		t.Fatal(err)
	}
	st.Close()

	st2, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer st2.Close()
	m2, err := state.NewManager(st2)
	if err != nil {
		t.Fatal(err)
	}
	if err := m2.ResetEphemeral(); err != nil {
		t.Fatal(err)
	}
	after := m2.State()
	if after.Round != 2 || len(after.Rounds["1"]) != 1 {
		t.Fatalf("archived round lost after restart: round=%d rounds=%#v", after.Round, after.Rounds)
	}
}
