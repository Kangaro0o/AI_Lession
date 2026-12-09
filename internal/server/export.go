package server

import (
	"archive/zip"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/Kangaro0o/AI_Lession/internal/state"
)

func (s *Server) handleFinish(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		s.bad(w, r, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	payload, ok := readJSON(w, r)
	if !ok {
		s.bad(w, r, http.StatusBadRequest, "bad json")
		return
	}
	school := strings.TrimSpace(asString(payload["school"]))
	className := strings.TrimSpace(asString(payload["className"]))
	teacher := strings.TrimSpace(asString(payload["teacher"]))
	outdir := strings.TrimSpace(asString(payload["dir"]))
	if outdir == "" {
		outdir = s.defaultSaveDir()
	}
	outdir = expandUser(outdir)

	ci := state.ClassInfo{School: school, ClassName: className, Teacher: teacher}
	s.mgr.SetClassInfo(ci)
	st := s.mgr.State()
	title := "光源"
	stamp := time.Now().Format("20060102-1504")
	parts := []string{title, school, className, teacher, stamp}
	clean := make([]string, 0, len(parts))
	for _, p := range parts {
		if p = safePart(p); p != "" {
			clean = append(clean, p)
		}
	}
	folder := strings.Join(clean, "-")
	if folder == "" {
		folder = "光源-" + stamp
	}
	target := filepath.Join(outdir, folder)
	if !within(target, outdir) {
		s.writeJSON(w, r, http.StatusOK, map[string]any{"ok": false, "error": "bad dir"})
		return
	}
	target = uniqueDir(target)
	copied, err := s.writeExport(target, st)
	if err != nil {
		s.writeJSON(w, r, http.StatusOK, map[string]any{"ok": false, "error": err.Error()})
		return
	}

	s.mu.Lock()
	s.lastExportDir = target
	s.mu.Unlock()

	// The photos have been copied into the export; clear the working copy.
	if !within(target, s.cfg.PhotosDir) {
		clearDir(s.cfg.PhotosDir)
	}
	_ = s.cst.Clear()

	s.mgr.FinishReset()
	s.writeJSON(w, r, http.StatusOK, map[string]any{
		"ok": true, "dir": target, "photos": copied, "count": len(st.Submissions),
	})
	if s.cfg.OnFinish != nil {
		s.cfg.OnFinish(target)
	}
}

func (s *Server) writeExport(target string, st state.State) (int, error) {
	if err := os.MkdirAll(filepath.Join(target, "photos"), 0o755); err != nil {
		return 0, err
	}
	copied, err := copyPhotos(s.cfg.PhotosDir, filepath.Join(target, "photos"), s.referencedPhotos(st))
	if err != nil {
		return 0, err
	}

	allRounds := map[string]map[string]*state.Submission{}
	for rk, round := range st.Rounds {
		allRounds[rk] = cloneRound(round)
	}
	if len(st.Submissions) > 0 {
		allRounds[strconv.Itoa(st.Round)] = cloneRound(st.Submissions)
	}

	lines := []string{
		"课题：光源",
		"学校：" + orUnset(st.ClassInfo.School),
		"班级：" + orUnset(st.ClassInfo.ClassName),
		"上课教师：" + orUnset(st.ClassInfo.Teacher),
		"结束时间：" + time.Now().Format("2006-01-02 15:04"),
		"",
	}
	if len(allRounds) == 0 {
		lines = append(lines, "（本次没有收到提交）")
	}
	roundKeys := make([]string, 0, len(allRounds))
	for k := range allRounds {
		roundKeys = append(roundKeys, k)
	}
	sort.Slice(roundKeys, func(i, j int) bool { return roundOrder(roundKeys[i]) < roundOrder(roundKeys[j]) })
	for _, rk := range roundKeys {
		round := allRounds[rk]
		lines = append(lines, "", "—— 第 "+rk+" 轮 ——")
		if len(round) == 0 {
			lines = append(lines, "（这一轮没有收到提交）")
			continue
		}
		keys := make([]string, 0, len(round))
		for k := range round {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, key := range keys {
			it := round[key]
			yes := ""
			if ans, ok := it.Answer.(map[string]any); ok {
				if arr, ok := ans["yes"].([]any); ok {
					parts := make([]string, 0, len(arr))
					for _, x := range arr {
						parts = append(parts, asString(x))
					}
					yes = strings.Join(parts, "、")
				}
			}
			lines = append(lines, fmt.Sprintf("第 %s 组   %s   %s   %s",
				it.Group, TaskLabel(it.Task), it.Time, yes))
		}
	}
	txt := strings.Join(lines, "\n")
	if err := os.WriteFile(filepath.Join(target, "提交记录.txt"), []byte(txt), 0o644); err != nil {
		return 0, err
	}

	out := map[string]any{"各轮提交": allRounds}
	raw, err := json.MarshalIndent(out, "", "  ")
	if err != nil {
		return 0, err
	}
	if err := os.WriteFile(filepath.Join(target, "提交记录.json"), raw, 0o644); err != nil {
		return 0, err
	}
	return copied, nil
}

func (s *Server) handleExportZip(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		s.bad(w, r, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	s.mu.Lock()
	target := s.lastExportDir
	s.mu.Unlock()
	if target == "" || !isDir(target) {
		st := s.mgr.State()
		base := filepath.Join(s.cfg.DataDir, "exports", "export-"+time.Now().Format("20060102-150405"))
		base = uniqueDir(base)
		if _, err := s.writeExport(base, st); err != nil {
			s.writeJSON(w, r, http.StatusInternalServerError, map[string]any{"ok": false, "error": err.Error()})
			return
		}
		target = base
		s.mu.Lock()
		s.lastExportDir = target
		s.mu.Unlock()
	}
	name := filepath.Base(target)
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition",
		`attachment; filename="classroom-export.zip"; filename*=UTF-8''`+url.PathEscape(name)+`.zip`)
	w.Header().Set("Cache-Control", "no-store")
	if r.Method == http.MethodHead {
		w.WriteHeader(http.StatusOK)
		return
	}
	zw := zip.NewWriter(w)
	defer zw.Close()
	root := filepath.Clean(target)
	err := filepath.Walk(root, func(p string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if p == root {
			return nil
		}
		rel, err := filepath.Rel(root, p)
		if err != nil {
			return err
		}
		hdr, err := zip.FileInfoHeader(info)
		if err != nil {
			return err
		}
		hdr.Name = filepath.ToSlash(filepath.Join(name, rel))
		if info.IsDir() {
			hdr.Name += "/"
			_, err = zw.CreateHeader(hdr)
			return err
		}
		hdr.Method = zip.Deflate
		f, err := os.Open(p)
		if err != nil {
			return err
		}
		dst, err := zw.CreateHeader(hdr)
		if err != nil {
			f.Close()
			return err
		}
		_, err = io.Copy(dst, f)
		f.Close()
		return err
	})
	if err != nil {
		// Headers are already sent; the download simply ends early.
		return
	}
}

// referencedPhotos collects the screenshots that are still reachable from
// the current submissions, archived rounds and saves.  Exports copy only
// these files, so an overwrite without a shot or a crashed request cannot
// leave an orphan image in the exported photos/ directory.
func (s *Server) referencedPhotos(st state.State) map[string]bool {
	refs := map[string]bool{}
	add := func(rel string) {
		if rel == "" {
			return
		}
		if p, err := s.storedPath(rel); err == nil {
			refs[filepath.Clean(p)] = true
		}
	}
	for _, sub := range st.Submissions {
		if sub != nil {
			add(sub.ShotPath)
		}
	}
	for _, round := range st.Rounds {
		for _, sub := range round {
			if sub != nil {
				add(sub.ShotPath)
			}
		}
	}
	for _, list := range st.Saves {
		for _, save := range list {
			add(save.ShotPath)
		}
	}
	return refs
}

func copyPhotos(src, dst string, refs map[string]bool) (int, error) {
	entries, err := os.ReadDir(src)
	if err != nil {
		if os.IsNotExist(err) {
			return 0, nil
		}
		return 0, err
	}
	if err := os.MkdirAll(dst, 0o755); err != nil {
		return 0, err
	}
	srcAbs, _ := filepath.Abs(src)
	copied := 0
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		name := e.Name()
		from := filepath.Join(srcAbs, name)
		if !refs[filepath.Clean(from)] {
			continue
		}
		to := filepath.Join(dst, name)
		if _, err := os.Stat(to); err == nil {
			to = filepath.Join(dst, "副本-"+name)
		}
		in, err := os.Open(from)
		if err != nil {
			return copied, err
		}
		out, err := os.Create(to)
		if err != nil {
			in.Close()
			return copied, err
		}
		_, err = io.Copy(out, in)
		in.Close()
		if cerr := out.Close(); err == nil {
			err = cerr
		}
		if err != nil {
			return copied, err
		}
		copied++
	}
	return copied, nil
}

func clearDir(dir string) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	for _, e := range entries {
		_ = os.RemoveAll(filepath.Join(dir, e.Name()))
	}
}

func cloneRound(in map[string]*state.Submission) map[string]*state.Submission {
	out := make(map[string]*state.Submission, len(in))
	for k, v := range in {
		if v == nil {
			continue
		}
		vv := *v
		vv.Shot = "" // screenshots live in photos/
		vv.ShotPath = ""
		out[k] = &vv
	}
	return out
}

func TaskLabel(t string) string {
	switch t {
	case "task1":
		return "任务一"
	case "task2":
		return "任务二"
	case "task3":
		return "任务三"
	case "task4":
		return "任务四"
	}
	return t
}

func roundOrder(s string) int {
	if n, err := strconv.Atoi(s); err == nil {
		return n
	}
	return 0
}

func orUnset(s string) string {
	if s == "" {
		return "（未填）"
	}
	return s
}

func safePart(s string) string {
	s = strings.TrimSpace(s)
	s = strings.Map(func(r rune) rune {
		switch r {
		case '/', '\\', ':', '*', '?', '"', '<', '>', '|', 0:
			return '-'
		}
		if r < 32 {
			return '-'
		}
		return r
	}, s)
	s = strings.Trim(s, ". -")
	if s == "." || s == ".." {
		return ""
	}
	if len([]rune(s)) > 80 {
		s = string([]rune(s)[:80])
	}
	return s
}

func expandUser(p string) string {
	if strings.HasPrefix(p, "~/") || p == "~" {
		if home, err := os.UserHomeDir(); err == nil {
			if p == "~" {
				return home
			}
			return filepath.Join(home, p[2:])
		}
	}
	return p
}

func within(child, parent string) bool {
	c, err1 := filepath.Abs(child)
	p, err2 := filepath.Abs(parent)
	if err1 != nil || err2 != nil {
		return false
	}
	c = filepath.Clean(c)
	p = filepath.Clean(p)
	return c == p || strings.HasPrefix(c, p+string(os.PathSeparator))
}

func uniqueDir(p string) string {
	if !isDir(p) && !fileExistsPath(p) {
		return p
	}
	for i := 2; i < 1000; i++ {
		cand := fmt.Sprintf("%s-%d", p, i)
		if !fileExistsPath(cand) {
			return cand
		}
	}
	return p
}

func isDir(p string) bool {
	st, err := os.Stat(p)
	return err == nil && st.IsDir()
}

func fileExistsPath(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}
