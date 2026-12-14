package cast

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestStartupScanAndClearRemovesEverything(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"c100.png", "c200.jpg"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	// An orphan that is not in the in-memory list (e.g. left by an older run).
	if err := os.WriteFile(filepath.Join(dir, "orphan-upload.webp"), []byte("y"), 0o644); err != nil {
		t.Fatal(err)
	}
	s := New(dir, 40)
	if got := len(s.Files()); got != 3 {
		t.Fatalf("startup scan found %d files, want 3: %v", got, s.Files())
	}
	if p, ok := s.LatestFile(""); !ok || filepath.Base(p) != "orphan-upload.webp" {
		t.Fatalf("latest after scan = %q %v", p, ok)
	}

	frame := make([]byte, 512)
	frame[0], frame[1], frame[2] = 0xFF, 0xD8, 0xFF
	if _, err := s.RecvFrame(frame, "phone", "ua"); err != nil {
		t.Fatal(err)
	}
	if s.Info().Size != len(frame) {
		t.Fatalf("live frame size = %d", s.Info().Size)
	}

	if err := s.Clear(); err != nil {
		t.Fatal(err)
	}
	info := s.Info()
	if info.Size != 0 || info.Online || info.Connected {
		t.Fatalf("live frame not cleared: %+v", info)
	}
	if got := len(s.Files()); got != 0 {
		t.Fatalf("file list not cleared: %v", s.Files())
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Fatalf("disk files left after Clear: %v", entries)
	}
}

// FIX-B2: Info exposes the photo wall snapshot, and a restart rebuilds it
// from the data/cast directory restored by New's scan.
func TestInfoPhotoSnapshotAndRestartRecovery(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"c100.png", "c200.jpg", "c300.webp", "c400.jpg"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	s := New(dir, 40)
	photo := s.Photos()
	if photo.Count != 4 {
		t.Fatalf("count = %d, want 4", photo.Count)
	}
	if len(photo.Recent) != 3 {
		t.Fatalf("recent = %v, want 3 items", photo.Recent)
	}
	info := s.Info()
	if info.Count != 4 || len(info.Recent) != 3 {
		t.Fatalf("Info snapshot = count %d recent %v", info.Count, info.Recent)
	}
	if info.Recent[0] != "c200.jpg" || info.Recent[2] != "c400.jpg" {
		t.Fatalf("recent order = %v", info.Recent)
	}

	// Simulate a process restart: a fresh Store scans the same directory.
	restarted := New(dir, 40)
	info = restarted.Info()
	if info.Count != 4 {
		t.Fatalf("count after restart = %d, want 4", info.Count)
	}
	if len(info.Recent) != 3 || info.Recent[2] != "c400.jpg" {
		t.Fatalf("recent after restart = %v", info.Recent)
	}

	if err := restarted.Clear(); err != nil {
		t.Fatal(err)
	}
	info = restarted.Info()
	if info.Count != 0 || len(info.Recent) != 0 {
		t.Fatalf("snapshot after clear = count %d recent %v", info.Count, info.Recent)
	}
	if info.Recent == nil {
		t.Fatal("recent is nil after clear, want empty slice")
	}
}

func TestAskSinceDoesNotRepeatStaleStart(t *testing.T) {
	s := New(t.TempDir(), 40)
	ctx := context.Background()
	n := s.SetAsk("start")
	resp := s.AskSince(ctx, "ua", n, 30*time.Millisecond)
	if resp.Action != "" || resp.On != 0 {
		t.Fatalf("stale start repeated: %+v", resp)
	}
	// A new command wakes the long poll immediately and is returned once.
	go func() {
		time.Sleep(10 * time.Millisecond)
		s.SetAsk("stop")
	}()
	resp = s.AskSince(ctx, "ua", n, time.Second)
	if resp.Action != "stop" || resp.AskSeq <= n {
		t.Fatalf("wait did not deliver stop: %+v", resp)
	}
	// The same after value now times out with an empty action.
	resp = s.AskSince(ctx, "ua", resp.AskSeq, 20*time.Millisecond)
	if resp.Action != "" {
		t.Fatalf("stop repeated: %+v", resp)
	}
}
