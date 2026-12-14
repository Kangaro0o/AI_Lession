package main

import (
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/Kangaro0o/AI_Lession/internal/server"
)

func TestPortRangeFollowsFlag(t *testing.T) {
	if low, high := portRange(0); low != 8100 || high != 8110 {
		t.Fatalf("default range = %d-%d", low, high)
	}
	if low, high := portRange(8320); low != 8320 || high != 8320 {
		t.Fatalf("-port range = %d-%d", low, high)
	}
}

func TestBindAndProbeDetectsExistingInstance(t *testing.T) {
	// Use a free port range and an injected probe: the point is that the
	// probe runs only after our listener is bound, and a hit closes it.
	l, err := net.Listen("tcp4", "0.0.0.0:0")
	if err != nil {
		t.Fatal(err)
	}
	low := l.Addr().(*net.TCPAddr).Port
	l.Close()

	probed := false
	ln, port, kind, other, err := bindAndProbe(low, low+5, false, func(int, int) (string, int) {
		probed = true
		return "self", low
	})
	if err != nil {
		t.Fatal(err)
	}
	if !probed {
		t.Fatal("probe did not run")
	}
	if ln != nil {
		ln.Close()
		t.Fatalf("bindAndProbe kept a listener (port %d) while an instance is running", port)
	}
	if kind != "self" || other != low {
		t.Fatalf("probe result = %q %d, want self %d", kind, other, low)
	}
	// The port is free again after the listener was closed.
	ln2, err := net.Listen("tcp4", fmt.Sprintf("0.0.0.0:%d", port))
	if err != nil {
		t.Fatalf("listener was not released: %v", err)
	}
	ln2.Close()
}

func TestFindRunningSeesRealClassroom(t *testing.T) {
	existing := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"submissions":{},"studentUrl":"http://x","site":"bulb"}`))
	}))
	defer existing.Close()
	u, _ := url.Parse(existing.URL)
	var existingPort int
	fmt.Sscanf(u.Port(), "%d", &existingPort)
	kind, port := server.FindRunning(existingPort, existingPort)
	if kind != "self" || port != existingPort {
		t.Fatalf("FindRunning = %q %d, want self %d", kind, port, existingPort)
	}
}

func TestBindAndProbeNoSingleSkipsProbe(t *testing.T) {
	ln, port, kind, _, err := bindAndProbe(0, 0, true, func(int, int) (string, int) {
		return "self", 8100
	})
	if err != nil {
		t.Fatal(err)
	}
	if ln == nil {
		t.Fatal("no listener")
	}
	defer ln.Close()
	if kind != "" {
		t.Fatalf("probe ran despite -no-single-check: %q", kind)
	}
	if port != ln.Addr().(*net.TCPAddr).Port {
		t.Fatalf("reported port %d != listener port", port)
	}
}
