// Package qr renders a QR code as a compact SVG.  The result is cached per
// text so /qr.svg can be served without regenerating the matrix.
package qr

import (
	"fmt"
	"strings"
	"sync"

	"github.com/boombuler/barcode/qr"
)

// DefaultLimit bounds the number of cached QR codes.
const DefaultLimit = 256

type Cache struct {
	mu    sync.Mutex
	text  map[string][]byte
	order []string
	limit int
}

func New() *Cache { return NewWithLimit(DefaultLimit) }

func NewWithLimit(limit int) *Cache {
	if limit <= 0 {
		limit = DefaultLimit
	}
	return &Cache{text: map[string][]byte{}, limit: limit}
}

// Len reports how many entries are cached (used by tests).
func (c *Cache) Len() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return len(c.text)
}

// SVG returns the cached SVG for text, generating it on first use.  Entries
// are evicted in insertion order once the cache reaches its limit.
func (c *Cache) SVG(text string) ([]byte, error) {
	c.mu.Lock()
	if v, ok := c.text[text]; ok {
		c.mu.Unlock()
		return v, nil
	}
	c.mu.Unlock()

	svg, err := Make(text)
	if err != nil {
		return nil, err
	}
	c.mu.Lock()
	if _, exists := c.text[text]; !exists {
		for len(c.text) >= c.limit && len(c.order) > 0 {
			old := c.order[0]
			c.order = c.order[1:]
			delete(c.text, old)
		}
		c.text[text] = svg
		c.order = append(c.order, text)
	}
	c.mu.Unlock()
	return svg, nil
}

// Make encodes text as an SVG with a four-module quiet zone.
func Make(text string) ([]byte, error) {
	code, err := qr.Encode(text, qr.M, qr.Auto)
	if err != nil {
		return nil, err
	}
	b := code.Bounds()
	getter, ok := code.(interface{ Get(int, int) bool })
	if !ok {
		return nil, fmt.Errorf("qr code does not expose its matrix")
	}
	const border = 4
	w := b.Dx() + border*2
	h := b.Dy() + border*2

	var sb strings.Builder
	fmt.Fprintf(&sb, `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 %d %d" shape-rendering="crispEdges">`, w, h)
	fmt.Fprintf(&sb, `<rect width="%d" height="%d" fill="#ffffff"/>`, w, h)
	sb.WriteString(`<path fill="#000000" d="`)
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			if getter.Get(x, y) {
				fmt.Fprintf(&sb, "M%d %dh1v1h-1z", x-b.Min.X+border, y-b.Min.Y+border)
			}
		}
	}
	sb.WriteString(`"/></svg>`)
	return []byte(sb.String()), nil
}
