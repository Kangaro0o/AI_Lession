// Package server implements the HTTP/WebSocket surface of the classroom.
package server

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"mime"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Kangaro0o/AI_Lession/internal/cast"
	"github.com/Kangaro0o/AI_Lession/internal/qr"
	"github.com/Kangaro0o/AI_Lession/internal/state"
)

const (
	maxJSONBody  = 32 << 20
	maxFrameBody = 8 << 20
)

type Config struct {
	WebFS          fs.FS
	BaseDir        string
	DataDir        string
	PhotosDir      string
	Site           string
	GroupMax       int
	HTTPPort       int
	Manager        *state.Manager
	DefaultSaveDir string
	AnnotWait      time.Duration
	CastAskWait    time.Duration
	AutoExit       bool
	OnFinish       func(target string)
}

type Server struct {
	cfg Config
	mgr *state.Manager
	cst *cast.Store
	qr  *qr.Cache
	hub *hub

	mu            sync.Mutex
	lastExportDir string
	httpsURL      string

	finishMu     sync.Mutex
	finishDone   bool
	finishResult map[string]any

	dlMu     sync.Mutex
	dlActive int
	dlIdle   chan struct{}
}

func New(cfg Config) (*Server, error) {
	if cfg.WebFS == nil {
		return nil, fmt.Errorf("web filesystem is required")
	}
	if cfg.Manager == nil {
		return nil, fmt.Errorf("state manager is required")
	}
	if cfg.Site == "" {
		cfg.Site = state.SiteName
	}
	if cfg.GroupMax <= 0 {
		cfg.GroupMax = state.GroupMax
	}
	if cfg.AnnotWait <= 0 {
		cfg.AnnotWait = 10 * time.Second
	}
	if cfg.CastAskWait <= 0 {
		cfg.CastAskWait = 2 * time.Second
	}
	s := &Server{
		cfg:    cfg,
		mgr:    cfg.Manager,
		cst:    cast.New(filepath.Join(cfg.DataDir, "cast"), 40),
		qr:     qr.New(),
		hub:    newHub(),
		dlIdle: make(chan struct{}),
	}
	close(s.dlIdle)
	s.mgr.SetOnChange(func(viewJSON []byte) {
		s.hub.broadcast(viewJSON)
	})
	return s, nil
}

func (s *Server) Manager() *state.Manager { return s.mgr }
func (s *Server) Cast() *cast.Store       { return s.cst }
func (s *Server) Hub() *hub               { return s.hub }

func (s *Server) SetHTTPSURL(u string) {
	s.mu.Lock()
	s.httpsURL = u
	s.mu.Unlock()
}

func (s *Server) httpsURLValue() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.httpsURL
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodOptions {
		writeCORS(w)
		w.Header().Set("Allow", "GET, POST, HEAD, OPTIONS")
		w.WriteHeader(http.StatusNoContent)
		return
	}
	p := r.URL.Path
	switch {
	case p == "/ws":
		s.handleWS(w, r)
	case p == "/cast/stream":
		s.handleCastStream(w, r)
	case p == "/cast/latest":
		s.handleCastLatest(w, r)
	case p == "/qr.svg":
		s.handleQR(w, r)
	case p == "/cast.apk":
		s.handleAPK(w, r)
	case p == "/scan.apk":
		s.handleScanAPK(w, r)
	case strings.HasPrefix(p, "/api/"):
		s.handleAPI(w, r)
	default:
		s.handleStatic(w, r)
	}
}

func (s *Server) handleStatic(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	p := r.URL.Path
	if strings.Contains(p, "..") || strings.ContainsRune(p, 0) {
		http.NotFound(w, r)
		return
	}
	switch p {
	case "/", "/index.html":
		p = "/student.html"
	case "/teacher/":
		// teacher.html uses relative asset paths, so serving it at /teacher/
		// would 404 its CSS/JS. Redirect to the canonical no-slash URL.
		http.Redirect(w, r, "/teacher", http.StatusPermanentRedirect)
		return
	case "/teacher":
		p = "/teacher.html"
	case "/cast", "/cast/":
		p = "/cast.html"
	}
	p = path.Clean(p)
	if !strings.HasPrefix(p, "/") {
		http.NotFound(w, r)
		return
	}
	name := strings.TrimPrefix(p, "/")
	ct := mimeFor(name)
	if ct != "" {
		w.Header().Set("Content-Type", ct)
	}
	w.Header().Set("X-Content-Type-Options", "nosniff")
	if cacheable(name) {
		w.Header().Set("Cache-Control", "public, max-age=3600")
	} else {
		w.Header().Set("Cache-Control", "no-cache")
	}
	serveEmbedded(w, r, s.cfg.WebFS, name)
}

// serveEmbedded streams a file from the embedded FS so Range requests for the
// 5 MB video do not read the whole file into memory.
func serveEmbedded(w http.ResponseWriter, r *http.Request, webFS fs.FS, name string) {
	f, err := webFS.Open(name)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil || st.IsDir() {
		http.NotFound(w, r)
		return
	}
	if rs, ok := f.(io.ReadSeeker); ok {
		http.ServeContent(w, r, name, st.ModTime(), rs)
		return
	}
	data, err := fs.ReadFile(webFS, name)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	http.ServeContent(w, r, name, st.ModTime(), bytes.NewReader(data))
}

func (s *Server) handleAPK(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	w.Header().Set("Content-Type", "application/vnd.android.package-archive")
	w.Header().Set("Content-Disposition", `attachment; filename="classcast.apk"`)
	w.Header().Set("Cache-Control", "public, max-age=3600")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	serveEmbedded(w, r, s.cfg.WebFS, "assets/cast-app.apk")
}

func (s *Server) handleScanAPK(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	w.Header().Set("Content-Type", "application/vnd.android.package-archive")
	w.Header().Set("Content-Disposition", `attachment; filename="scan.apk"`)
	w.Header().Set("Cache-Control", "public, max-age=3600")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	serveEmbedded(w, r, s.cfg.WebFS, "assets/scan-app.apk")
}

func (s *Server) handleQR(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	const maxQRText = 512
	url := r.URL.Query().Get("t")
	if url == "" {
		url = s.mgr.View().StudentURL
		if url == "" {
			url = "http://127.0.0.1/"
		}
		if !strings.HasSuffix(url, "/") {
			url += "/"
		}
	}
	if len(url) > maxQRText {
		s.bad(w, r, http.StatusBadRequest, "t too long")
		return
	}
	svg, err := s.qr.SVG(url)
	if err != nil {
		log.Printf("[提示] 二维码生成失败：%v", err)
		http.Error(w, "qr unavailable", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "image/svg+xml; charset=utf-8")
	w.Header().Set("Cache-Control", "public, max-age=300")
	w.Header().Set("Content-Length", strconv.Itoa(len(svg)))
	if r.Method != http.MethodHead {
		_, _ = w.Write(svg)
	}
}

func mimeFor(name string) string {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".html", ".htm":
		return "text/html; charset=utf-8"
	case ".js":
		return "text/javascript; charset=utf-8"
	case ".css":
		return "text/css; charset=utf-8"
	case ".json":
		return "application/json; charset=utf-8"
	case ".svg":
		return "image/svg+xml"
	case ".png":
		return "image/png"
	case ".jpg", ".jpeg":
		return "image/jpeg"
	case ".webp":
		return "image/webp"
	case ".mp4":
		return "video/mp4"
	case ".apk":
		return "application/vnd.android.package-archive"
	case ".woff":
		return "font/woff"
	case ".woff2":
		return "font/woff2"
	}
	return mime.TypeByExtension(filepath.Ext(name))
}

func cacheable(name string) bool {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".html", ".htm", ".js", ".css":
		return false
	}
	return true
}

func writeCORS(w http.ResponseWriter) {
	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.Header().Set("Access-Control-Allow-Methods", "GET, POST, HEAD, OPTIONS")
	w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
}

// beginDownload marks an export.zip response as in flight; the returned
// function must be called when the response finishes.
func (s *Server) beginDownload() func() {
	s.dlMu.Lock()
	if s.dlActive == 0 {
		s.dlIdle = make(chan struct{})
	}
	s.dlActive++
	s.dlMu.Unlock()
	var once sync.Once
	return func() {
		once.Do(func() {
			s.dlMu.Lock()
			s.dlActive--
			if s.dlActive == 0 {
				close(s.dlIdle)
			}
			s.dlMu.Unlock()
		})
	}
}

// WaitDownloads blocks until no export.zip download is in flight.
func (s *Server) WaitDownloads(ctx context.Context) error {
	for {
		s.dlMu.Lock()
		if s.dlActive == 0 {
			s.dlMu.Unlock()
			return nil
		}
		idle := s.dlIdle
		s.dlMu.Unlock()
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-idle:
		}
	}
}

func (s *Server) writeJSON(w http.ResponseWriter, r *http.Request, code int, v any) {
	b, err := json.Marshal(v)
	if err != nil {
		http.Error(w, "json error", http.StatusInternalServerError)
		return
	}
	writeCORS(w)
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store, no-cache, must-revalidate")
	w.Header().Set("Content-Length", strconv.Itoa(len(b)))
	w.WriteHeader(code)
	if r == nil || r.Method != http.MethodHead {
		_, _ = w.Write(b)
	}
}

func (s *Server) bad(w http.ResponseWriter, r *http.Request, code int, msg string) {
	s.writeJSON(w, r, code, map[string]any{"ok": false, "error": msg})
}

func readJSON(w http.ResponseWriter, r *http.Request) (map[string]any, bool) {
	defer r.Body.Close()
	r.Body = http.MaxBytesReader(w, r.Body, maxJSONBody)
	dec := json.NewDecoder(r.Body)
	var payload map[string]any
	if err := dec.Decode(&payload); err != nil {
		if errors.Is(err, io.EOF) {
			return map[string]any{}, true
		}
		writeCORS(w)
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(http.StatusBadRequest)
		_, _ = io.WriteString(w, `{"ok":false,"error":"bad json"}`)
		return nil, false
	}
	if payload == nil {
		payload = map[string]any{}
	}
	return payload, true
}

func asString(v any) string {
	switch x := v.(type) {
	case string:
		return x
	case json.Number:
		return x.String()
	case float64:
		return strconv.FormatFloat(x, 'f', -1, 64)
	case bool:
		return strconv.FormatBool(x)
	case nil:
		return ""
	default:
		return fmt.Sprint(x)
	}
}

func asBool(v any, def bool) bool {
	if v == nil {
		return def
	}
	switch x := v.(type) {
	case bool:
		return x
	case string:
		return x == "1" || x == "true" || x == "True"
	case float64:
		return x != 0
	case json.Number:
		n, _ := x.Int64()
		return n != 0
	default:
		return def
	}
}

func asInt(v any, def int) int {
	switch x := v.(type) {
	case float64:
		return int(x)
	case int:
		return x
	case json.Number:
		n, err := strconv.Atoi(x.String())
		if err == nil {
			return n
		}
	case string:
		n, err := strconv.Atoi(x)
		if err == nil {
			return n
		}
	}
	return def
}

func (s *Server) defaultSaveDir() string {
	if s.cfg.DefaultSaveDir != "" {
		return s.cfg.DefaultSaveDir
	}
	return DefaultSaveDir(s.cfg.BaseDir, s.cfg.DataDir)
}

// desktopCandidates returns the desktop locations used by the original
// Python program plus the OneDrive redirection locations seen on Windows.
// The order follows the classroom requirement: local Desktop, Chinese
// 桌面, the OneDrive environment root, then ~/OneDrive.
func desktopCandidates(home string, getenv func(string) string) []string {
	var out []string
	seen := map[string]bool{}
	add := func(p string) {
		if p == "" {
			return
		}
		p = filepath.Clean(p)
		if !seen[p] {
			seen[p] = true
			out = append(out, p)
		}
	}
	add(filepath.Join(home, "Desktop"))
	add(filepath.Join(home, "桌面"))
	if getenv != nil {
		for _, key := range []string{"OneDrive", "OneDriveConsumer", "OneDriveCommercial"} {
			if od := strings.TrimSpace(getenv(key)); od != "" {
				add(filepath.Join(od, "Desktop"))
				add(filepath.Join(od, "桌面"))
			}
		}
	}
	add(filepath.Join(home, "OneDrive", "Desktop"))
	add(filepath.Join(home, "OneDrive", "桌面"))
	return out
}

// DefaultSaveDir prefers the user's desktop and falls back to data/exports.
func DefaultSaveDir(baseDir, dataDir string) string {
	fallback := filepath.Join(dataDir, "exports")
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return fallback
	}
	for _, p := range desktopCandidates(home, os.Getenv) {
		if st, err := os.Stat(p); err == nil && st.IsDir() {
			return p
		}
	}
	return fallback
}
