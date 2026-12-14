package media

import (
	"encoding/base64"
	"os"
	"path/filepath"
	"testing"
)

func jpegDataURL(n int) string {
	b := make([]byte, n)
	b[0], b[1], b[2] = 0xFF, 0xD8, 0xFF
	for i := 3; i < n; i++ {
		b[i] = byte(i)
	}
	return "data:image/jpeg;base64," + base64.StdEncoding.EncodeToString(b)
}

func TestSaveDataURLNamedReplacesOldExtension(t *testing.T) {
	dir := t.TempDir()
	old := filepath.Join(dir, "r1-task1-g1-submit.png")
	if err := os.WriteFile(old, []byte("old image"), 0o644); err != nil {
		t.Fatal(err)
	}
	rel, abs, err := SaveDataURLNamed(dir, dir, "r1-task1-g1-submit", jpegDataURL(64))
	if err != nil {
		t.Fatal(err)
	}
	if rel != "r1-task1-g1-submit.jpg" || abs != filepath.Join(dir, rel) {
		t.Fatalf("paths: rel=%q abs=%q", rel, abs)
	}
	if _, err := os.Stat(old); !os.IsNotExist(err) {
		t.Fatalf("old .png was not removed after a successful overwrite: %v", err)
	}
	data, err := os.ReadFile(abs)
	if err != nil || len(data) != 64 {
		t.Fatalf("new image: len=%d err=%v", len(data), err)
	}
}

func TestSaveDataURLNamedFailureKeepsOldFile(t *testing.T) {
	dir := t.TempDir()
	old := filepath.Join(dir, "r1-task1-g1-submit.png")
	if err := os.WriteFile(old, []byte("old image"), 0o644); err != nil {
		t.Fatal(err)
	}
	// Make the rename target a directory so the atomic rename fails.
	blocked := filepath.Join(dir, "r1-task1-g1-submit.jpg")
	if err := os.Mkdir(blocked, 0o755); err != nil {
		t.Fatal(err)
	}
	if _, _, err := SaveDataURLNamed(dir, dir, "r1-task1-g1-submit", jpegDataURL(64)); err == nil {
		t.Fatal("expected write failure")
	}
	if _, err := os.Stat(old); err != nil {
		t.Fatalf("old screenshot was deleted after a failed write: %v", err)
	}
	data, err := os.ReadFile(old)
	if err != nil || string(data) != "old image" {
		t.Fatalf("old screenshot was modified: %q %v", data, err)
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 2 { // old png + blocked dir, no temp leftovers
		t.Fatalf("temporary file left behind: %v", entries)
	}
}
