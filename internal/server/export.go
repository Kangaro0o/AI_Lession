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
	// Only one finish may run.  Concurrent/double-clicked requests either wait
	// and receive the same result, or (if the first one failed) run normally.
	s.finishMu.Lock()
	defer s.finishMu.Unlock()
	if s.finishDone && s.mgr.View().Finished {
		s.writeJSON(w, r, http.StatusOK, s.finishResult)
		return
	}
	payload, ok := readJSON(w, r)
	if !ok {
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

	// Close the classroom before taking the export snapshot.  Submits already
	// inside the manager lock finish first and are included; later ones get
	// not_started instead of being acknowledged and then wiped.
	if err := s.mgr.BeginFinish(); err != nil {
		s.persistError(w, r, err)
		return
	}
	ci := state.ClassInfo{School: school, ClassName: className, Teacher: teacher}
	if err := s.mgr.SetClassInfo(ci); err != nil {
		s.persistError(w, r, err)
		return
	}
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
	if err := os.MkdirAll(outdir, 0o755); err != nil {
		s.writeJSON(w, r, http.StatusOK, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	target, err := claimUniqueDir(target)
	if err != nil {
		s.writeJSON(w, r, http.StatusOK, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	copied, err := s.writeExport(target, st)
	if err != nil {
		_ = os.RemoveAll(target)
		s.writeJSON(w, r, http.StatusOK, map[string]any{"ok": false, "error": err.Error()})
		return
	}

	// Stop phones and remove both the live frame and the working photos only
	// after the export succeeded.
	s.cst.SetAsk("stop")
	_ = s.cst.Clear()

	if err := s.mgr.FinishReset(); err != nil {
		s.persistError(w, r, err)
		return
	}
	if !within(target, s.cfg.PhotosDir) {
		clearDir(s.cfg.PhotosDir)
	}

	s.mu.Lock()
	s.lastExportDir = target
	s.mu.Unlock()

	res := map[string]any{
		"ok": true, "dir": target, "photos": copied, "count": len(st.Submissions),
	}
	s.finishResult = res
	s.finishDone = true
	s.writeJSON(w, r, http.StatusOK, res)
	if s.cfg.OnFinish != nil {
		s.cfg.OnFinish(target)
	}
}

// claimUniqueDir atomically creates the export directory (Mkdir fails with
// EEXIST), so concurrent finishes cannot pick the same name.
func claimUniqueDir(base string) (string, error) {
	for i := 0; i < 1000; i++ {
		cand := base
		if i > 0 {
			cand = fmt.Sprintf("%s-%d", base, i+1)
		}
		if err := os.Mkdir(cand, 0o755); err == nil {
			return cand, nil
		} else if !os.IsExist(err) {
			return "", err
		}
	}
	return "", fmt.Errorf("too many export directories")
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
		"学校：" + cleanText(orUnset(st.ClassInfo.School)),
		"班级：" + cleanText(orUnset(st.ClassInfo.ClassName)),
		"上课教师：" + cleanText(orUnset(st.ClassInfo.Teacher)),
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
			summary := ""
			if ans, ok := it.Answer.(map[string]any); ok {
				if arr, ok := ans["yes"].([]any); ok {
					parts := make([]string, 0, len(arr))
					for _, x := range arr {
						parts = append(parts, asString(x))
					}
					yes = strings.Join(parts, "、")
				}
				summary = task1Summary(ans)
			}
			line := fmt.Sprintf("第 %s 组   %s   %s   %s",
				cleanText(it.Group), TaskLabel(it.Task), cleanText(it.Time), cleanText(yes))
			if summary != "" {
				line += "   " + cleanText(summary)
			}
			lines = append(lines, line)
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
		exportsDir := filepath.Join(s.cfg.DataDir, "exports")
		if err := os.MkdirAll(exportsDir, 0o755); err != nil {
			s.writeJSON(w, r, http.StatusInternalServerError, map[string]any{"ok": false, "error": err.Error()})
			return
		}
		base, err := claimUniqueDir(filepath.Join(exportsDir, "export-"+time.Now().Format("20060102-150405")))
		if err != nil {
			s.writeJSON(w, r, http.StatusInternalServerError, map[string]any{"ok": false, "error": err.Error()})
			return
		}
		if _, err := s.writeExport(base, st); err != nil {
			_ = os.RemoveAll(base)
			s.writeJSON(w, r, http.StatusInternalServerError, map[string]any{"ok": false, "error": err.Error()})
			return
		}
		target = base
		s.mu.Lock()
		s.lastExportDir = target
		s.mu.Unlock()
	}
	name := filepath.Base(target)

	// Build the complete ZIP in a temp file first: if anything fails we can
	// still answer with a real JSON error instead of a truncated attachment,
	// and Content-Length lets clients detect a broken download.
	if err := os.MkdirAll(s.cfg.DataDir, 0o755); err != nil {
		s.writeJSON(w, r, http.StatusInternalServerError, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	tmp, err := os.CreateTemp(s.cfg.DataDir, "export-*.zip")
	if err != nil {
		s.writeJSON(w, r, http.StatusInternalServerError, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	tmpPath := tmp.Name()
	defer os.Remove(tmpPath)
	if err := writeZipFile(tmp, target, name); err != nil {
		_ = tmp.Close()
		s.writeJSON(w, r, http.StatusInternalServerError, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	if _, err := tmp.Seek(0, io.SeekStart); err != nil {
		_ = tmp.Close()
		s.writeJSON(w, r, http.StatusInternalServerError, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	st, err := tmp.Stat()
	if err != nil {
		_ = tmp.Close()
		s.writeJSON(w, r, http.StatusInternalServerError, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	finish := s.beginDownload()
	defer finish()

	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition",
		`attachment; filename="classroom-export.zip"; filename*=UTF-8''`+url.PathEscape(name)+`.zip`)
	w.Header().Set("Cache-Control", "no-store")
	http.ServeContent(w, r, name+".zip", st.ModTime(), tmp)
	_ = tmp.Close()
}

// writeZipFile writes a complete archive and reports Close errors (the
// central directory is only flushed there).
func writeZipFile(dst io.Writer, target, name string) error {
	zw := zip.NewWriter(dst)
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
		_ = zw.Close()
		return err
	}
	return zw.Close()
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

// TaskLabel uses the numbering shown in the classroom UI, not the internal
// file names: task1 is the 辨光 page labelled 任务二.
func TaskLabel(t string) string {
	switch t {
	case "task1", "task2":
		return "任务二"
	case "task3":
		return "任务三"
	case "task4":
		return "任务四"
	}
	return t
}

// cleanText keeps one record on one physical line.  Student-controlled time
// and answer text must not be able to forge extra "第 N 组" lines in the txt.
func cleanText(s string) string {
	s = strings.ReplaceAll(s, "\r\n", " ")
	s = strings.Map(func(r rune) rune {
		if r == '\n' || r == '\r' || r == '\t' || r < 32 || r == 127 || r == '\u2028' || r == '\u2029' {
			return ' '
		}
		return r
	}, s)
	return strings.TrimSpace(s)
}

// task1Names maps the 辨光 courseware's ids to the labels teachers know.
var task1Names = map[string]string{
	"sun": "太阳", "torch": "点亮的手电筒", "candle": "未点燃的蜡烛",
	"lamp": "开着的台灯", "bug": "萤火虫", "moon": "月亮",
	"mirror": "镜子", "glass": "玻璃",
	"lightning": "闪电", "bonfire": "篝火", "volcano": "火山",
}

// task1Summary renders the current 辨光 answer shape (picks/classes) as a
// readable column.  Older answers that only had a yes array yield "".
func task1Summary(ans map[string]any) string {
	var parts []string
	if picks, ok := ans["picks"].(map[string]any); ok {
		yes, no := []string{}, []string{}
		for id, raw := range picks {
			if raw == nil {
				continue
			}
			name := task1Names[id]
			if name == "" {
				name = id
			}
			switch asString(raw) {
			case "光源":
				yes = append(yes, name)
			case "不是光源":
				no = append(no, name)
			}
		}
		sort.Strings(yes)
		sort.Strings(no)
		if len(yes) > 0 {
			parts = append(parts, "是光源："+strings.Join(yes, "、"))
		}
		if len(no) > 0 {
			parts = append(parts, "不是光源："+strings.Join(no, "、"))
		}
	}
	if classes, ok := ans["classes"].(map[string]any); ok {
		nat, man := []string{}, []string{}
		for id, raw := range classes {
			if raw == nil {
				continue
			}
			name := task1Names[id]
			if name == "" {
				name = id
			}
			switch asString(raw) {
			case "自然光源":
				nat = append(nat, name)
			case "人造光源":
				man = append(man, name)
			}
		}
		sort.Strings(nat)
		sort.Strings(man)
		if len(nat) > 0 {
			parts = append(parts, "自然光源："+strings.Join(nat, "、"))
		}
		if len(man) > 0 {
			parts = append(parts, "人造光源："+strings.Join(man, "、"))
		}
	}
	return strings.Join(parts, "；")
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

func isDir(p string) bool {
	st, err := os.Stat(p)
	return err == nil && st.IsDir()
}
