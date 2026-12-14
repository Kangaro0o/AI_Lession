package qr

import (
	"fmt"
	"testing"
)

func TestCacheEvictsBeyondLimit(t *testing.T) {
	c := NewWithLimit(3)
	for i := 0; i < 6; i++ {
		text := fmt.Sprintf("http://192.0.2.10:8100/%d", i)
		if _, err := c.SVG(text); err != nil {
			t.Fatalf("svg %d: %v", i, err)
		}
	}
	if got := c.Len(); got != 3 {
		t.Fatalf("cache size = %d, want 3", got)
	}
	// An evicted entry must be regenerated rather than returning nil.
	svg, err := c.SVG("http://192.0.2.10:8100/0")
	if err != nil || len(svg) == 0 {
		t.Fatalf("regenerate evicted entry: len=%d err=%v", len(svg), err)
	}
	if got := c.Len(); got != 3 {
		t.Fatalf("cache size after hit = %d", got)
	}
}
