package server

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/Kangaro0o/AI_Lession/internal/media"
	"github.com/Kangaro0o/AI_Lession/internal/state"
)

func (s *Server) handleAPI(w http.ResponseWriter, r *http.Request) {
	p := r.URL.Path
	switch p {
	case "/api/export.zip":
		s.handleExportZip(w, r)
	case "/api/annotAsk":
		s.handleAnnotAsk(w, r)
	case "/api/state":
		s.requireGet(w, r, func() {
			s.writeJSON(w, r, http.StatusOK, s.mgr.View())
		})
	case "/api/info":
		s.requireGet(w, r, func() { s.handleInfo(w, r) })
	case "/api/castFrame":
		s.handleCastFrame(w, r)
	case "/api/castAsk":
		s.handleCastAsk(w, r)
	case "/api/castInfo":
		s.requireGet(w, r, func() { s.handleCastInfo(w, r) })
	case "/api/cast/clear":
		s.requirePost(w, r, func() {
			s.cst.SetAsk("stop")
			if err := s.cst.Clear(); err != nil {
				s.bad(w, r, http.StatusInternalServerError, "clear failed")
				return
			}
			s.writeJSON(w, r, http.StatusOK, map[string]any{"ok": true})
		})
	case "/api/cast":
		s.handleCastUpload(w, r)
	case "/api/homework":
		s.handleHomework(w, r)
	case "/api/finishInfo":
		s.requireGet(w, r, func() {
			s.writeJSON(w, r, http.StatusOK, map[string]any{
				"ok":         true,
				"defaultDir": s.defaultSaveDir(),
				"title":      "光源",
				"classInfo":  s.mgr.View().ClassInfo,
			})
		})
	case "/api/finish":
		s.handleFinish(w, r)
	case "/api/saveShot":
		s.requireGet(w, r, func() { s.handleSaveShot(w, r) })
	case "/api/saves":
		s.requireGet(w, r, func() { s.handleSaves(w, r) })
	case "/api/shot":
		s.requireGet(w, r, func() { s.handleShot(w, r) })
	case "/api/save":
		s.handleSave(w, r)
	case "/api/submit":
		s.handleSubmit(w, r)
	case "/api/clear":
		s.handleClear(w, r)
	case "/api/pick":
		s.handlePick(w, r)
	case "/api/kick":
		s.handleKick(w, r)
	case "/api/start":
		s.handleStart(w, r)
	case "/api/pause":
		s.handlePause(w, r)
	case "/api/annot":
		s.handleAnnot(w, r)
	case "/api/control":
		s.handleControl(w, r)
	case "/api/view":
		s.handleView(w, r)
	case "/api/page":
		s.handlePage(w, r)
	default:
		s.bad(w, r, http.StatusNotFound, "not found")
	}
}

func (s *Server) requireGet(w http.ResponseWriter, r *http.Request, fn func()) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		s.bad(w, r, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	fn()
}

func (s *Server) requirePost(w http.ResponseWriter, r *http.Request, fn func()) {
	if r.Method != http.MethodPost {
		s.bad(w, r, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	fn()
}

// persistError reports a failed database write.  The manager has already
// rolled the in-memory change back, so the request must not claim success.
func (s *Server) persistError(w http.ResponseWriter, r *http.Request, err error) {
	log.Printf("[错误] 保存课堂数据失败：%v", err)
	s.writeJSON(w, r, http.StatusOK, map[string]any{"ok": false, "error": "persist"})
}

func (s *Server) handleAnnotAsk(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		s.bad(w, r, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	q := r.URL.Query()
	after, _ := strconv.Atoi(q.Get("after"))
	locked := q.Get("locked") == "1" || q.Get("locked") == "true"
	deadline := time.Now().Add(s.cfg.AnnotWait)
	for {
		v := s.mgr.View()
		if v.AnnotSeq > after || v.Paused != locked {
			s.writeJSON(w, r, http.StatusOK, map[string]any{
				"ok": true, "seq": v.AnnotSeq, "strokes": v.Annot, "paused": v.Paused,
			})
			return
		}
		if time.Now().After(deadline) {
			s.writeJSON(w, r, http.StatusOK, map[string]any{
				"ok": true, "seq": v.AnnotSeq, "strokes": nil, "paused": v.Paused,
			})
			return
		}
		select {
		case <-r.Context().Done():
			return
		case <-time.After(150 * time.Millisecond):
		}
	}
}

func (s *Server) handleCastFrame(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		s.bad(w, r, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxFrameBody)
	body, err := io.ReadAll(r.Body)
	if err != nil {
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			s.bad(w, r, http.StatusRequestEntityTooLarge, "frame size bad")
			return
		}
		s.bad(w, r, http.StatusBadRequest, "frame size bad")
		return
	}
	if len(body) < 300 || len(body) > maxFrameBody {
		s.writeJSON(w, r, http.StatusBadRequest, map[string]any{
			"ok": false, "error": "frame size bad", "size": len(body),
		})
		return
	}
	if len(body) < 3 || body[0] != 0xFF || body[1] != 0xD8 {
		s.writeJSON(w, r, http.StatusBadRequest, map[string]any{
			"ok": false, "error": "not jpeg", "size": len(body),
		})
		return
	}
	who, _, _ := net.SplitHostPort(r.RemoteAddr)
	if who == "" {
		who = r.RemoteAddr
	}
	seq, err := s.cst.RecvFrame(body, who, r.UserAgent())
	if err != nil {
		s.bad(w, r, http.StatusBadRequest, err.Error())
		return
	}
	s.writeJSON(w, r, http.StatusOK, map[string]any{"ok": true, "seq": seq})
}

func (s *Server) handleCastAsk(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet, http.MethodHead:
		q := r.URL.Query()
		if !q.Has("after") {
			s.writeJSON(w, r, http.StatusOK, s.cst.Ask(r.UserAgent()))
			return
		}
		after, err := strconv.ParseInt(q.Get("after"), 10, 64)
		if err != nil {
			after = 0
		}
		s.writeJSON(w, r, http.StatusOK,
			s.cst.AskSince(r.Context(), r.UserAgent(), after, s.cfg.CastAskWait))
	case http.MethodPost:
		payload, ok := readJSON(w, r)
		if !ok {
			return
		}
		action := strings.TrimSpace(asString(payload["action"]))
		if action != "" && action != "start" && action != "stop" {
			s.bad(w, r, http.StatusBadRequest, "bad action")
			return
		}
		n := s.cst.SetAsk(action)
		s.writeJSON(w, r, http.StatusOK, map[string]any{"ok": true, "action": action, "n": n})
	default:
		s.bad(w, r, http.StatusMethodNotAllowed, "method not allowed")
	}
}

func (s *Server) handleCastInfo(w http.ResponseWriter, r *http.Request) {
	raw, _ := json.Marshal(s.cst.Info())
	var out map[string]any
	_ = json.Unmarshal(raw, &out)
	view := s.mgr.View()
	out["http"] = view.StudentURL
	out["https"] = s.httpsURLValue()
	out["apk"] = "/cast.apk"
	s.writeJSON(w, r, http.StatusOK, out)
}

func (s *Server) handleCastUpload(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		s.bad(w, r, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	payload, ok := readJSON(w, r)
	if !ok {
		return
	}
	name, version, err := s.cst.StoreDataURL(asString(payload["data"]))
	if err != nil {
		s.bad(w, r, http.StatusBadRequest, err.Error())
		return
	}
	s.writeJSON(w, r, http.StatusOK, map[string]any{"ok": true, "version": version, "file": name})
}

func (s *Server) handleCastLatest(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		s.bad(w, r, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	p, ok := s.cst.LatestFile(r.URL.Query().Get("f"))
	if !ok {
		s.writeJSON(w, r, http.StatusNotFound, map[string]any{"ok": false, "error": "empty"})
		return
	}
	data, err := os.ReadFile(p)
	if err != nil {
		s.writeJSON(w, r, http.StatusNotFound, map[string]any{"ok": false, "error": "gone"})
		return
	}
	w.Header().Set("Content-Type", mimeFor(p))
	w.Header().Set("Content-Length", strconv.Itoa(len(data)))
	w.Header().Set("Cache-Control", "no-store")
	if r.Method != http.MethodHead {
		_, _ = w.Write(data)
	}
}

func (s *Server) handleCastStream(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		s.bad(w, r, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	s.cst.Stream(r.Context(), w)
}

func (s *Server) handleInfo(w http.ResponseWriter, r *http.Request) {
	view := s.mgr.View()
	origin := view.StudentURL
	ip := ""
	port := s.cfg.HTTPPort
	if u, err := url.Parse(origin); err == nil {
		ip = u.Hostname()
		if p, err := strconv.Atoi(u.Port()); err == nil {
			port = p
		}
	}
	if ip == "" {
		ip, _, _ = net.SplitHostPort(r.Host)
	}
	httpsPort := 0
	if hu := s.httpsURLValue(); hu != "" {
		if u, err := url.Parse(hu); err == nil {
			httpsPort, _ = strconv.Atoi(u.Port())
		}
	}
	s.writeJSON(w, r, http.StatusOK, map[string]any{
		"ok": true, "status": "ok", "name": "互动课堂", "site": view.Site,
		"title": "课堂投屏手机", "app": "classcast", "server": "InteractiveClass",
		"version": 1, "port": port, "ip": ip, "cast": true,
		"castFrame": "/api/castFrame", "castInfo": "/api/castInfo",
		"http": view.StudentURL, "https": s.httpsURLValue(), "apk": "/cast.apk",
		"scanApk": "/scan.apk",
		"token":   "", "ips": LANIPs(), "httpsPort": httpsPort, "origin": origin,
	})
}

func (s *Server) handleHomework(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet, http.MethodHead:
		view := s.mgr.View()
		s.writeJSON(w, r, http.StatusOK, map[string]any{
			"ok": true, "homework": view.Homework, "classInfo": view.ClassInfo,
		})
	case http.MethodPost:
		payload, ok := readJSON(w, r)
		if !ok {
			return
		}
		view := s.mgr.View()
		ci := view.ClassInfo
		if raw, ok := payload["classInfo"].(map[string]any); ok {
			ci = state.ClassInfo{
				School:    asString(raw["school"]),
				ClassName: asString(raw["className"]),
				Teacher:   asString(raw["teacher"]),
			}
		}
		text := view.Homework
		if _, ok := payload["text"]; ok {
			text = asString(payload["text"])
		}
		if err := s.mgr.SetHomeworkAndInfo(text, &ci); err != nil {
			s.persistError(w, r, err)
			return
		}
		s.writeJSON(w, r, http.StatusOK, map[string]any{
			"ok": true, "homework": text,
		})
	default:
		s.bad(w, r, http.StatusMethodNotAllowed, "method not allowed")
	}
}

func (s *Server) handlePick(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		s.bad(w, r, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	payload, ok := readJSON(w, r)
	if !ok {
		return
	}
	group, err := state.NormalizeGroup(asString(payload["group"]))
	if err != nil {
		s.bad(w, r, http.StatusBadRequest, "bad group")
		return
	}
	dev := strings.TrimSpace(asString(payload["dev"]))
	ver, code, err := s.mgr.Pick(group, dev)
	if err != nil {
		s.persistError(w, r, err)
		return
	}
	switch code {
	case "taken":
		s.writeJSON(w, r, http.StatusOK, map[string]any{
			"ok": false, "error": "taken", "msg": "这一组已经有别的平板选了",
		})
	case "bad group":
		s.bad(w, r, http.StatusBadRequest, "bad group")
	default:
		s.writeJSON(w, r, http.StatusOK, map[string]any{
			"ok": true, "version": ver, "group": group,
		})
	}
}

func (s *Server) handleKick(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		s.bad(w, r, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	payload, ok := readJSON(w, r)
	if !ok {
		return
	}
	group := strings.TrimSpace(asString(payload["group"]))
	if group != "" {
		ng, err := state.NormalizeGroup(group)
		if err != nil {
			s.bad(w, r, http.StatusBadRequest, "bad group")
			return
		}
		group = ng
	}
	ver, err := s.mgr.Kick(group)
	if err != nil {
		s.persistError(w, r, err)
		return
	}
	s.writeJSON(w, r, http.StatusOK, map[string]any{"ok": true, "version": ver})
}

func (s *Server) handleStart(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		s.bad(w, r, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	payload, ok := readJSON(w, r)
	if !ok {
		return
	}
	started := asBool(payload["started"], true)
	ver, err := s.mgr.Start(started)
	if err != nil {
		s.persistError(w, r, err)
		return
	}
	if started {
		// A new lesson invalidates the idempotent finish response.
		s.finishMu.Lock()
		s.finishDone = false
		s.finishResult = nil
		s.mu.Lock()
		s.lastExportDir = ""
		s.mu.Unlock()
		s.finishMu.Unlock()
	}
	s.writeJSON(w, r, http.StatusOK, map[string]any{"ok": true, "started": started, "version": ver})
}

func (s *Server) handlePause(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		s.bad(w, r, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	payload, ok := readJSON(w, r)
	if !ok {
		return
	}
	paused := asBool(payload["paused"], true)
	ver, err := s.mgr.Pause(paused)
	if err != nil {
		s.persistError(w, r, err)
		return
	}
	s.writeJSON(w, r, http.StatusOK, map[string]any{"ok": true, "paused": paused, "version": ver})
}

func (s *Server) handleView(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		s.bad(w, r, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	payload, ok := readJSON(w, r)
	if !ok {
		return
	}
	var view *string
	if raw, exists := payload["view"]; exists && raw != nil {
		v := asString(raw)
		view = &v
	}
	ver, err := s.mgr.SetView(view)
	if err != nil {
		if errors.Is(err, state.ErrPersist) {
			s.persistError(w, r, err)
			return
		}
		s.bad(w, r, http.StatusBadRequest, "bad view")
		return
	}
	s.writeJSON(w, r, http.StatusOK, map[string]any{"ok": true, "view": view, "version": ver})
}

func (s *Server) handlePage(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		s.bad(w, r, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	payload, ok := readJSON(w, r)
	if !ok {
		return
	}
	f, ok := number(payload["page"])
	if !ok || f < 1 || f > 4 || f != float64(int(f)) {
		s.bad(w, r, http.StatusBadRequest, "bad page")
		return
	}
	page := int(f)
	ver, err := s.mgr.SetTaskPage(page)
	if err != nil {
		if errors.Is(err, state.ErrPersist) {
			s.persistError(w, r, err)
			return
		}
		s.bad(w, r, http.StatusBadRequest, "bad page")
		return
	}
	s.writeJSON(w, r, http.StatusOK, map[string]any{"ok": true, "page": page, "version": ver})
}

func (s *Server) handleControl(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		s.bad(w, r, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	payload, ok := readJSON(w, r)
	if !ok {
		return
	}
	accepting := asBool(payload["accepting"], true)
	ver, err := s.mgr.Control(accepting)
	if err != nil {
		s.persistError(w, r, err)
		return
	}
	s.writeJSON(w, r, http.StatusOK, map[string]any{"ok": true, "accepting": accepting, "version": ver})
}

func (s *Server) handleClear(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		s.bad(w, r, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	payload, ok := readJSON(w, r)
	if !ok {
		return
	}
	task := asString(payload["task"])
	if task == "" {
		task = "all"
	}
	if _, err := s.mgr.Clear(task); err != nil {
		s.persistError(w, r, err)
		return
	}
	s.writeJSON(w, r, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleAnnot(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		s.bad(w, r, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	payload, ok := readJSON(w, r)
	if !ok {
		return
	}
	op := asString(payload["op"])
	if op == "" {
		op = "add"
	}
	var stroke state.Stroke
	if raw, ok := payload["stroke"].(map[string]any); ok {
		stroke.Color = asString(raw["color"])
		stroke.Width = asFloat(raw["width"], 3)
		if arr, ok := raw["pts"].([]any); ok {
			limit := len(arr)
			if limit > 3000 {
				limit = 3000
			}
			for _, p := range arr[:limit] {
				if pair, ok := p.([]any); ok && len(pair) >= 2 {
					x, xok := number(pair[0])
					y, yok := number(pair[1])
					if xok && yok {
						stroke.Pts = append(stroke.Pts, [2]float64{x, y})
					}
				}
			}
		}
	}
	seq, count, err := s.mgr.Annot(op, stroke)
	if err != nil {
		s.persistError(w, r, err)
		return
	}
	s.writeJSON(w, r, http.StatusOK, map[string]any{"ok": true, "seq": seq, "count": count})
}

func (s *Server) handleSave(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		s.bad(w, r, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	if !s.mgr.View().Started {
		s.writeJSON(w, r, http.StatusOK, map[string]any{"ok": false, "error": "not_started", "msg": "老师还没开始上课"})
		return
	}
	payload, ok := readJSON(w, r)
	if !ok {
		return
	}
	task := strings.TrimSpace(asString(payload["task"]))
	group, gerr := state.NormalizeSubmitGroup(asString(payload["group"]))
	if !state.IsTask(task) {
		s.bad(w, r, http.StatusBadRequest, "bad task")
		return
	}
	if gerr != nil {
		s.bad(w, r, http.StatusBadRequest, "bad group")
		return
	}
	if v := s.mgr.View(); v.View != nil && state.IsTask(*v.View) && task != *v.View {
		s.writeJSON(w, r, http.StatusOK, map[string]any{
			"ok": false, "error": "not_current", "msg": "老师已经切换到别的任务了",
		})
		return
	}
	shot := asString(payload["shot"])
	var write state.ShotWriter
	if shot != "" {
		write = func(round int) (string, error) {
			rel, _, err := media.SaveDataURL(s.cfg.PhotosDir, s.cfg.BaseDir,
				fmt.Sprintf("r%d-%s-g%s-save", round, task, group), shot)
			return rel, err
		}
	}
	layout := payload["layout"]
	if layout == nil {
		layout = []any{}
	}
	result, code, werr := s.mgr.SaveSnapshotWithShot(task, group, state.Save{
		Layout: layout, Time: asString(payload["time"]),
	}, write)
	if werr != nil {
		if errors.Is(werr, state.ErrPersist) {
			s.persistError(w, r, werr)
			return
		}
		s.bad(w, r, http.StatusBadRequest, "bad shot")
		return
	}
	if code != "" {
		s.writeJSON(w, r, http.StatusOK, map[string]any{"ok": false, "error": code})
		return
	}
	s.writeJSON(w, r, http.StatusOK, map[string]any{
		"ok": true, "count": result.Count, "limit": result.Limit,
		"dropped": result.Dropped, "droppedTotal": result.DroppedTotal,
	})
}

func (s *Server) handleSubmit(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		s.bad(w, r, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	if !s.mgr.View().Started {
		s.writeJSON(w, r, http.StatusOK, map[string]any{"ok": false, "error": "not_started", "msg": "老师还没开始上课"})
		return
	}
	payload, ok := readJSON(w, r)
	if !ok {
		return
	}
	task := strings.TrimSpace(asString(payload["task"]))
	group, gerr := state.NormalizeSubmitGroup(asString(payload["group"]))
	if !state.IsTask(task) {
		s.bad(w, r, http.StatusBadRequest, "bad task")
		return
	}
	if gerr != nil {
		s.bad(w, r, http.StatusBadRequest, "bad group")
		return
	}
	if v := s.mgr.View(); v.View != nil && state.IsTask(*v.View) && task != *v.View {
		s.writeJSON(w, r, http.StatusOK, map[string]any{
			"ok": false, "error": "not_current", "msg": "老师已经切换到别的任务了",
		})
		return
	}
	shot := asString(payload["shot"])
	var write state.ShotWriter
	if shot != "" {
		write = func(round int) (string, error) {
			base := fmt.Sprintf("r%d-%s-g%s-submit", round, task, group)
			rel, _, err := media.SaveDataURLNamed(s.cfg.PhotosDir, s.cfg.BaseDir, base, shot)
			return rel, err
		}
	}
	answer := payload["answer"]
	if answer == nil {
		answer = map[string]any{}
	}
	layout := payload["layout"]
	if layout == nil {
		layout = []any{}
	}
	ver, code, obsolete, werr := s.mgr.SubmitWithShot(state.Submission{
		Group: group, Task: task, Answer: answer,
		Layout: layout, Time: asString(payload["time"]),
	}, write)
	if werr != nil {
		if errors.Is(werr, state.ErrPersist) {
			s.persistError(w, r, werr)
			return
		}
		s.bad(w, r, http.StatusBadRequest, "bad shot")
		return
	}
	if obsolete != "" {
		s.removeStored(obsolete)
	}
	switch code {
	case "not_started":
		s.writeJSON(w, r, http.StatusOK, map[string]any{
			"ok": false, "error": "not_started", "msg": "老师还没开始上课",
		})
	case "bad task":
		s.bad(w, r, http.StatusBadRequest, "bad task")
	case "bad group":
		s.bad(w, r, http.StatusBadRequest, "bad group")
	case "not_current":
		s.writeJSON(w, r, http.StatusOK, map[string]any{
			"ok": false, "error": "not_current", "msg": "老师已经切换到别的任务了",
		})
	default:
		s.writeJSON(w, r, http.StatusOK, map[string]any{"ok": true, "version": ver})
	}
}

func (s *Server) handleSaves(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	task := q.Get("t")
	group, ok := canonicalQueryGroup(q.Get("g"))
	if !ok {
		s.writeJSON(w, r, http.StatusOK, map[string]any{"ok": true, "items": []any{}})
		return
	}
	st := s.mgr.State()
	key := task + "#" + group
	items := []map[string]any{}
	for i, save := range st.Saves[key] {
		items = append(items, map[string]any{
			"i": i, "time": save.Time, "has": save.Shot != "" || save.ShotPath != "",
		})
	}
	s.writeJSON(w, r, http.StatusOK, map[string]any{
		"ok": true, "items": items, "limit": state.SaveLimit,
		"dropped": st.SaveDropped[key],
	})
}

// canonicalQueryGroup normalises ?g= for the read-only snapshot endpoints.
func canonicalQueryGroup(g string) (string, bool) {
	ng, err := state.NormalizeSubmitGroup(g)
	return ng, err == nil
}

func (s *Server) handleSaveShot(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	task := q.Get("t")
	group, ok := canonicalQueryGroup(q.Get("g"))
	if !ok {
		s.writeJSON(w, r, http.StatusNotFound, map[string]any{"ok": false, "error": "no shot"})
		return
	}
	idx := 0
	if raw := q.Get("i"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil {
			s.bad(w, r, http.StatusBadRequest, "bad i")
			return
		}
		idx = n
	}
	st := s.mgr.State()
	list := st.Saves[task+"#"+group]
	if idx < 0 || idx >= len(list) {
		s.writeJSON(w, r, http.StatusNotFound, map[string]any{"ok": false, "error": "no shot"})
		return
	}
	save := list[idx]
	data, ct, err := s.loadImage(save.ShotPath)
	if err != nil {
		s.writeJSON(w, r, http.StatusNotFound, map[string]any{"ok": false, "error": "no shot"})
		return
	}
	writeImage(w, r, data, ct)
}

func (s *Server) handleShot(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	group, ok := canonicalQueryGroup(q.Get("g"))
	if !ok {
		s.writeJSON(w, r, http.StatusNotFound, map[string]any{"ok": false, "error": "no shot"})
		return
	}
	task := q.Get("t")
	if task == "" {
		task = "task1"
	}
	st := s.mgr.State()
	rec := st.Submissions[task+"#"+group]
	if rec == nil {
		s.writeJSON(w, r, http.StatusNotFound, map[string]any{"ok": false, "error": "no shot"})
		return
	}
	data, ct, err := s.loadImage(rec.ShotPath)
	if err != nil {
		s.writeJSON(w, r, http.StatusNotFound, map[string]any{"ok": false, "error": "no shot"})
		return
	}
	writeImage(w, r, data, ct)
}

// loadImage always reads the stored file.  Screenshots are no longer kept as
// base64 data URLs in memory, so a restart or a removed file correctly 404s
// instead of serving a stale in-memory copy.
func (s *Server) loadImage(shotPath string) ([]byte, string, error) {
	if shotPath == "" {
		return nil, "", errors.New("no shot")
	}
	return s.readStored(shotPath)
}

func (s *Server) storedPath(rel string) (string, error) {
	root, err := filepath.Abs(s.cfg.PhotosDir)
	if err != nil {
		return "", err
	}
	p := filepath.FromSlash(rel)
	if !filepath.IsAbs(p) {
		p = filepath.Join(s.cfg.BaseDir, p)
	}
	p, err = filepath.Abs(filepath.Clean(p))
	if err != nil {
		return "", err
	}
	if p != root && !strings.HasPrefix(p, root+string(os.PathSeparator)) {
		return "", errors.New("outside photos dir")
	}
	return p, nil
}

func (s *Server) readStored(rel string) ([]byte, string, error) {
	p, err := s.storedPath(rel)
	if err != nil {
		return nil, "", err
	}
	data, err := os.ReadFile(p)
	if err != nil {
		return nil, "", err
	}
	return data, mimeFor(p), nil
}

// removeStored deletes an obsolete screenshot after a successful overwrite.
// It is best effort: an orphan left on disk is excluded from exports by the
// referenced-photo filter.
func (s *Server) removeStored(rel string) {
	p, err := s.storedPath(rel)
	if err != nil {
		return
	}
	_ = os.Remove(p)
}

func writeImage(w http.ResponseWriter, r *http.Request, data []byte, ct string) {
	if ct == "" {
		ct = "image/jpeg"
	}
	w.Header().Set("Content-Type", ct)
	w.Header().Set("Content-Length", strconv.Itoa(len(data)))
	w.Header().Set("Cache-Control", "no-store")
	if r.Method != http.MethodHead {
		_, _ = w.Write(data)
	}
}

func asFloat(v any, def float64) float64 {
	switch x := v.(type) {
	case float64:
		return x
	case int:
		return float64(x)
	case json.Number:
		f, err := x.Float64()
		if err == nil {
			return f
		}
	case string:
		f, err := strconv.ParseFloat(x, 64)
		if err == nil {
			return f
		}
	}
	return def
}

func number(v any) (float64, bool) {
	switch x := v.(type) {
	case float64:
		return x, true
	case int:
		return float64(x), true
	case json.Number:
		f, err := x.Float64()
		return f, err == nil
	}
	return 0, false
}
