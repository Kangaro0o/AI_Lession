package server

import (
	"os"
	"path/filepath"
	"testing"
)

func TestInstanceLockIsExclusiveAndCleansStale(t *testing.T) {
	dir := t.TempDir()
	release, busy, err := AcquireInstanceLock(dir)
	if err != nil || busy {
		t.Fatalf("first acquire: busy=%v err=%v", busy, err)
	}
	if _, busy, err = AcquireInstanceLock(dir); err != nil || !busy {
		t.Fatalf("second acquire: busy=%v err=%v", busy, err)
	}
	release()
	if _, busy, err = AcquireInstanceLock(dir); err != nil || busy {
		t.Fatalf("acquire after release: busy=%v err=%v", busy, err)
	}

	// A lock left by a dead process is removed.
	lock := filepath.Join(dir, instanceLockName)
	if err := os.WriteFile(lock, []byte("2147483646\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	release2, busy, err := AcquireInstanceLock(dir)
	if err != nil || busy {
		t.Fatalf("stale lock: busy=%v err=%v", busy, err)
	}
	release2()

	// A freshly written malformed lock is treated as a starting instance.
	if err := os.WriteFile(lock, []byte("not-a-pid"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, busy, err = AcquireInstanceLock(dir); err != nil || !busy {
		t.Fatalf("fresh malformed lock: busy=%v err=%v", busy, err)
	}
}
