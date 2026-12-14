// Package cast implements the phone casting protocol: MJPEG frames, the
// long-lived stream, the handshake used by the Android app and the "photo"
// upload used by the browser fallback.
package cast

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Kangaro0o/AI_Lession/internal/media"
)

const (
	LiveIdle    = 4.0
	PhoneOnline = 14.0
)

var ErrEmpty = errors.New("empty frame")

type Live struct {
	Seq       int64
	Frame     []byte
	TS        float64
	Ver       int64
	Who       string
	UA        string
	AskN      int64
	AskAction string
	PhoneTS   float64
	PhoneUA   string
}

type Store struct {
	mu        sync.Mutex
	dir       string
	max       int
	live      Live
	files     []string
	version   int64
	notify    chan struct{}
	askNotify chan struct{}
}

func New(dir string, max int) *Store {
	if max <= 0 {
		max = 40
	}
	s := &Store{
		dir:       dir,
		max:       max,
		notify:    make(chan struct{}, 1),
		askNotify: make(chan struct{}, 1),
	}
	s.scan()
	return s
}

// scan restores the file list from data/cast so photos uploaded before a
// restart remain visible and can be cleared by /api/cast/clear.
func (s *Store) scan() {
	entries, err := os.ReadDir(s.dir)
	if err != nil {
		return
	}
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		if e.IsDir() || strings.HasPrefix(e.Name(), ".") {
			continue
		}
		names = append(names, e.Name())
	}
	sort.Strings(names)
	s.files = names
}

func (s *Store) Dir() string { return s.dir }

func (s *Store) RecvFrame(body []byte, who, ua string) (int64, error) {
	if len(body) == 0 {
		return 0, ErrEmpty
	}
	s.mu.Lock()
	s.live.Seq++
	seq := s.live.Seq
	s.live.Frame = append([]byte(nil), body...)
	s.live.TS = float64(time.Now().UnixNano()) / 1e9
	s.live.Ver++
	s.live.Who = who
	s.live.UA = truncate(ua, 70)
	s.mu.Unlock()
	select {
	case s.notify <- struct{}{}:
	default:
	}
	return seq, nil
}

func (s *Store) SetAsk(action string) int64 {
	s.mu.Lock()
	s.live.AskN++
	n := s.live.AskN
	s.live.AskAction = action
	s.mu.Unlock()
	select {
	case s.askNotify <- struct{}{}:
	default:
	}
	return n
}

// AskResponse is returned by GET /api/castAsk.
type AskResponse struct {
	OK     bool   `json:"ok"`
	On     int    `json:"on"`
	AskSeq int64  `json:"askSeq"`
	AskTs  int64  `json:"askTs"`
	Online bool   `json:"online"`
	Seq    int64  `json:"seq"`
	Action string `json:"action"`
	N      int64  `json:"n"`
}

func (s *Store) Ask(ua string) AskResponse {
	now := float64(time.Now().UnixNano()) / 1e9
	s.mu.Lock()
	defer s.mu.Unlock()
	s.live.PhoneTS = now
	s.live.PhoneUA = truncate(ua, 70)
	on := 0
	if s.live.AskAction == "start" {
		on = 1
	}
	return AskResponse{
		OK:     true,
		On:     on,
		AskSeq: s.live.AskN,
		AskTs:  time.Now().Unix(),
		Online: s.live.TS > 0 && now-s.live.TS < LiveIdle,
		Seq:    s.live.Seq,
		Action: s.live.AskAction,
		N:      s.live.AskN,
	}
}

// AskSince implements the long-poll used by GET /api/castAsk?after=N.  When
// the phone is already up to date it waits for a new command; on timeout the
// stale action is blanked, so a phone that the user stopped locally is not
// pulled back up by the previous "start" command.
func (s *Store) AskSince(ctx context.Context, ua string, after int64, wait time.Duration) AskResponse {
	if wait <= 0 {
		wait = 2 * time.Second
	}
	deadline := time.Now().Add(wait)
	for {
		resp := s.Ask(ua)
		if resp.AskSeq != after {
			return resp
		}
		remaining := time.Until(deadline)
		if remaining <= 0 {
			resp.Action = ""
			resp.On = 0
			return resp
		}
		select {
		case <-ctx.Done():
			resp.Action = ""
			resp.On = 0
			return resp
		case <-s.askNotify:
		case <-time.After(remaining):
		}
	}
}

// Info is the shape of /api/castInfo (before the http/https/apk fields are
// added by the server).
type Info struct {
	OK        bool    `json:"ok"`
	Online    bool    `json:"online"`
	TS        float64 `json:"ts"`
	Connected bool    `json:"connected"`
	Seq       int64   `json:"seq"`
	Size      int     `json:"size"`
	Ago       any     `json:"ago"`
	From      string  `json:"from"`
	UA        string  `json:"ua"`
	Phone     bool    `json:"phone"`
	PhoneUA   string  `json:"phoneUa"`
	// Count/Recent describe the uploaded browser photos shown on the
	// teacher's cast wall.  Recent is oldest→newest and holds file names
	// served by /cast/latest?f=<name>.
	Count  int      `json:"count"`
	Recent []string `json:"recent"`
}

// PhotoSnapshot is a read-only view of the photos uploaded by the browser
// fallback.  Recent is a copy, so callers may read it after the lock is
// released.
type PhotoSnapshot struct {
	Count  int
	Recent []string
}

// Photos returns the current photo count and the last three file names.
func (s *Store) Photos() PhotoSnapshot {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.photosLocked()
}

// photosLocked must be called with s.mu held.
func (s *Store) photosLocked() PhotoSnapshot {
	start := len(s.files) - 3
	if start < 0 {
		start = 0
	}
	recent := make([]string, 0, 3)
	recent = append(recent, s.files[start:]...)
	return PhotoSnapshot{Count: len(s.files), Recent: recent}
}

func (s *Store) Info() Info {
	now := float64(time.Now().UnixNano()) / 1e9
	s.mu.Lock()
	defer s.mu.Unlock()
	ago := 999.0
	if s.live.TS > 0 {
		ago = now - s.live.TS
	}
	online := s.live.TS > 0 && ago < LiveIdle
	var agoOut any = nil
	if s.live.TS > 0 {
		agoOut = round2(ago)
	}
	photos := s.photosLocked()
	return Info{
		OK:        true,
		Online:    online,
		TS:        s.live.TS,
		Connected: online,
		Seq:       s.live.Seq,
		Size:      len(s.live.Frame),
		Ago:       agoOut,
		From:      s.live.Who,
		UA:        s.live.UA,
		Phone:     s.live.PhoneTS > 0 && now-s.live.PhoneTS < PhoneOnline,
		PhoneUA:   s.live.PhoneUA,
		Count:     photos.Count,
		Recent:    photos.Recent,
	}
}

// Stream writes multipart/x-mixed-replace until the client goes away.  It
// sends every new frame and waits at most two seconds for the next one.
func (s *Store) Stream(ctx context.Context, w http.ResponseWriter) {
	h := w.Header()
	h.Set("Content-Type", "multipart/x-mixed-replace; boundary=frame")
	h.Set("Cache-Control", "no-store, no-cache, must-revalidate")
	h.Set("Pragma", "no-cache")
	h.Set("Connection", "close")
	w.WriteHeader(http.StatusOK)
	flusher, _ := w.(http.Flusher)
	if flusher != nil {
		flusher.Flush()
	}

	var last int64 = -1
	for {
		s.mu.Lock()
		ver := s.live.Ver
		frame := s.live.Frame
		s.mu.Unlock()

		if len(frame) > 0 && ver != last {
			last = ver
			header := fmt.Sprintf("--frame\r\nContent-Type: image/jpeg\r\nContent-Length: %d\r\n\r\n", len(frame))
			if _, err := io.WriteString(w, header); err != nil {
				return
			}
			if _, err := w.Write(frame); err != nil {
				return
			}
			if _, err := io.WriteString(w, "\r\n"); err != nil {
				return
			}
			if flusher != nil {
				flusher.Flush()
			}
			continue
		}

		select {
		case <-ctx.Done():
			return
		case <-s.notify:
		case <-time.After(2 * time.Second):
		}
		if ctx.Err() != nil {
			return
		}
	}
}

// StoreDataURL saves a browser photo.  It returns the base filename.
func (s *Store) StoreDataURL(data string) (string, int64, error) {
	raw, ext, err := media.DecodeDataURL(data)
	if err != nil {
		return "", 0, err
	}
	if err := os.MkdirAll(s.dir, 0o755); err != nil {
		return "", 0, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	base := strconv.FormatInt(time.Now().UnixMilli(), 10)
	name := "c" + base + ext
	for i := 1; fileExists(filepath.Join(s.dir, name)); i++ {
		name = fmt.Sprintf("c%s-%d%s", base, i, ext)
	}
	if err := os.WriteFile(filepath.Join(s.dir, name), raw, 0o644); err != nil {
		return "", 0, err
	}
	s.files = append(s.files, name)
	for len(s.files) > s.max {
		old := s.files[0]
		s.files = s.files[1:]
		_ = os.Remove(filepath.Join(s.dir, old))
	}
	s.version++
	return name, s.version, nil
}

func (s *Store) LatestFile(want string) (string, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if want != "" {
		clean := filepath.Base(want)
		if clean == want {
			for _, f := range s.files {
				if f == clean {
					return filepath.Join(s.dir, clean), true
				}
			}
		}
	}
	if len(s.files) == 0 {
		return "", false
	}
	return filepath.Join(s.dir, s.files[len(s.files)-1]), true
}

func (s *Store) CastInfo() map[string]any {
	s.mu.Lock()
	defer s.mu.Unlock()
	recent := make([]string, 0, 3)
	start := len(s.files) - 3
	if start < 0 {
		start = 0
	}
	recent = append(recent, s.files[start:]...)
	return map[string]any{
		"version": s.version,
		"count":   len(s.files),
		"latest":  last(s.files),
		"recent":  recent,
	}
}

func (s *Store) Clear() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	// Drop the in-memory live frame too; otherwise /cast/stream would keep
	// replaying the last picture after the classroom was cleared.
	s.live.Frame = nil
	s.live.TS = 0
	s.live.Who = ""
	s.live.UA = ""
	s.live.Ver++
	s.files = nil
	s.version++
	if s.dir == "" {
		return nil
	}
	entries, err := os.ReadDir(s.dir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	for _, e := range entries {
		if err := os.RemoveAll(filepath.Join(s.dir, e.Name())); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) Files() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := append([]string(nil), s.files...)
	sort.Strings(out)
	return out
}

func last(v []string) string {
	if len(v) == 0 {
		return ""
	}
	return v[len(v)-1]
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n]
}

func round2(v float64) float64 {
	return float64(int64(v*100+0.5)) / 100
}

func fileExists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}
