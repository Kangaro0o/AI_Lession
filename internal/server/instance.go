package server

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

const instanceLockName = "classroom.lock"

// AcquireInstanceLock takes an exclusive O_EXCL lock in the data directory.
// A lock whose owner process no longer exists is removed, so a crash does not
// block the next launch forever.
func AcquireInstanceLock(dir string) (release func(), busy bool, err error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, false, err
	}
	path := filepath.Join(dir, instanceLockName)
	for attempt := 0; attempt < 3; attempt++ {
		f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
		if err == nil {
			_, _ = fmt.Fprintf(f, "%d\n", os.Getpid())
			_ = f.Close()
			return func() { _ = os.Remove(path) }, false, nil
		}
		if !os.IsExist(err) {
			return nil, false, err
		}
		pid, ok := readLockPID(path)
		if ok && processAlive(pid) {
			return nil, true, nil
		}
		if !ok {
			// A file being written right now (empty/partial) belongs to a
			// starting instance; only treat old malformed files as stale.
			if st, e := os.Stat(path); e == nil && time.Since(st.ModTime()) < 15*time.Second {
				return nil, true, nil
			}
		}
		_ = os.Remove(path)
	}
	return nil, true, nil
}

func readLockPID(path string) (int, bool) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return 0, false
	}
	n, err := strconv.Atoi(strings.TrimSpace(string(raw)))
	if err != nil || n <= 0 {
		return 0, false
	}
	return n, true
}
