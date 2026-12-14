package state

import (
	"encoding/json"
	"fmt"
	"strconv"
	"sync"
	"time"
)

// Persister is the storage backend used by Manager.
type Persister interface {
	Load() (*State, error)
	Save(*State) error
}

// Manager serialises every state transition and persists each committed
// snapshot.  Callers never mutate State directly.
type Manager struct {
	mu       sync.Mutex
	st       State
	persist  Persister
	onChange func([]byte)
}

func NewManager(p Persister) (*Manager, error) {
	st := New()
	if p != nil {
		loaded, err := p.Load()
		if err != nil {
			return nil, err
		}
		if loaded != nil {
			st = *loaded
		}
	}
	st.Normalize()
	return &Manager{st: st, persist: p}, nil
}

// SetOnChange registers the WebSocket fan-out callback.  It is invoked with
// the serialised StateView after every committed change.
func (m *Manager) SetOnChange(fn func([]byte)) {
	m.mu.Lock()
	m.onChange = fn
	m.mu.Unlock()
}

// SetServerInfo fills the fields injected into /api/state.
func (m *Manager) SetServerInfo(studentURL, site string, groupMax int) {
	m.mu.Lock()
	m.st.StudentURL = studentURL
	m.st.Site = site
	if groupMax > 0 {
		m.st.GroupMax = groupMax
	}
	m.mu.Unlock()
}

// SetStudentURL updates the address embedded in the QR code after the
// machine's LAN address changes, for example when the teacher starts the
// program first and joins the phone hotspot afterwards.  It broadcasts the
// new state so open teacher pages refresh their QR code.
func (m *Manager) SetStudentURL(studentURL string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.st.StudentURL == studentURL {
		return
	}
	m.st.StudentURL = studentURL
	m.commitLocked()
}

func (m *Manager) State() State {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.st.Clone()
}

func (m *Manager) View() StateView {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.st.ToView()
}

func (m *Manager) ViewJSON() []byte {
	m.mu.Lock()
	defer m.mu.Unlock()
	b, _ := json.Marshal(m.st.ToView())
	return b
}

func (m *Manager) commitLocked() {
	m.st.Normalize()
	m.st.Version++
	if m.persist != nil {
		_ = m.persist.Save(&m.st)
	}
	if m.onChange != nil {
		b, _ := json.Marshal(m.st.ToView())
		m.onChange(b)
	}
}

// ResetEphemeral mirrors the original program's startup: answers and saves
// survive a restart, but the live lesson controls do not.
func (m *Manager) ResetEphemeral() {
	m.mu.Lock()
	m.st.View = nil
	m.st.Started = false
	m.st.Paused = true
	m.st.Finished = false
	m.st.TaskPage = 0
	m.st.Picked = map[string]*Pick{}
	m.st.Rounds = map[string]map[string]*Submission{}
	m.st.Round = 1
	m.st.Annot = []Stroke{}
	m.st.AnnotSeq = 0
	m.st.Accepting = false
	m.st.Normalize()
	if m.persist != nil {
		_ = m.persist.Save(&m.st)
	}
	m.mu.Unlock()
}

func (m *Manager) Start(started bool) int {
	m.mu.Lock()
	defer m.mu.Unlock()
	if started && !m.st.Started {
		m.st.Submissions = map[string]*Submission{}
		m.st.Annot = []Stroke{}
		m.st.AnnotSeq++
		m.st.View = nil
		m.st.TaskPage = 0
		m.st.Paused = true
		m.st.Accepting = false
	}
	m.st.Started = started
	m.commitLocked()
	return m.st.Version
}

func (m *Manager) Pause(paused bool) int {
	m.mu.Lock()
	defer m.mu.Unlock()
	if !paused && len(m.st.Submissions) > 0 {
		key := strconv.Itoa(m.st.Round)
		m.st.Rounds[key] = cloneSubs(m.st.Submissions)
		m.st.Submissions = map[string]*Submission{}
		m.st.Round++
	}
	m.st.Paused = paused
	m.st.Accepting = !paused
	m.commitLocked()
	return m.st.Version
}

func (m *Manager) SetView(view *string) (int, error) {
	if err := ValidateView(view); err != nil {
		return 0, err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	oldTask1 := m.st.View != nil && *m.st.View == "task1"
	newTask1 := view != nil && *view == "task1"
	switch {
	case newTask1 && !oldTask1:
		m.st.TaskPage = 1 // 进入辨光默认第 1 页；重复点当前页签不重置
	case !newTask1 && oldTask1:
		m.st.TaskPage = 0 // 离开辨光（换成其他 view 或置空）清零
	}
	m.st.View = view
	m.commitLocked()
	return m.st.Version, nil
}

// SetTaskPage records the task1 courseware's current page and broadcasts it.
// Legal pages are 1..4; the value is broadcast even when unchanged.
func (m *Manager) SetTaskPage(page int) (int, error) {
	if page < 1 || page > 4 {
		return 0, fmt.Errorf("bad page")
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.st.TaskPage = page
	m.commitLocked()
	return m.st.Version, nil
}

// Pick returns ver and a stable error code ("taken" / "bad group").
// A tablet may only hold one group: picking a different group moves its
// claim and releases the group it held before.  A group already claimed by
// another tablet is refused.
func (m *Manager) Pick(group, dev string) (int, string) {
	g, err := NormalizeGroup(group)
	if err != nil {
		return 0, "bad group"
	}
	group = g
	m.mu.Lock()
	defer m.mu.Unlock()
	cur := m.st.Picked[group]
	if cur != nil && cur.Dev != "" && dev != "" && cur.Dev != dev {
		return m.st.Version, "taken"
	}
	if dev != "" {
		for held, p := range m.st.Picked {
			if held != group && p != nil && p.Dev == dev {
				delete(m.st.Picked, held)
			}
		}
	}
	m.st.Picked[group] = &Pick{Dev: dev, At: float64(time.Now().UnixNano()) / 1e9}
	m.commitLocked()
	return m.st.Version, ""
}

func (m *Manager) Kick(group string) int {
	m.mu.Lock()
	defer m.mu.Unlock()
	if group != "" {
		if g, err := NormalizeGroup(group); err == nil {
			group = g
		}
		delete(m.st.Picked, group)
	} else {
		m.st.Picked = map[string]*Pick{}
	}
	m.commitLocked()
	return m.st.Version
}

// ShotWriter runs after all submit validation succeeds, still under the
// manager lock.  It receives the current round and returns a stored photo
// path.  Keeping the write inside the lock prevents a rejected request from
// leaving a screenshot behind.
type ShotWriter func(round int) (shotPath string, err error)

// Submit stores an answer.  Possible error codes mirror the original server:
// not_started, bad task, bad group, not_current.
//
// The original Python handler writes straight into
// STATE['submissions'][f'{task}#{group}']; submitting again for the same task
// and group overwrites the previous item rather than appending or ignoring it.
func (m *Manager) Submit(sub Submission) (int, string) {
	ver, code, _, _ := m.submit(sub, nil)
	return ver, code
}

// SubmitWithShot validates, writes the optional screenshot via write and
// overwrites the submission.  It also returns the previous screenshot path
// when the new record makes it unreachable, so the caller can delete it.
func (m *Manager) SubmitWithShot(sub Submission, write ShotWriter) (ver int, code, obsoletePath string, err error) {
	return m.submit(sub, write)
}

func (m *Manager) submit(sub Submission, write ShotWriter) (int, string, string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.st.Started {
		return 0, "not_started", "", nil
	}
	if !IsTask(sub.Task) {
		return 0, "bad task", "", nil
	}
	group, err := NormalizeSubmitGroup(sub.Group)
	if err != nil {
		return 0, "bad group", "", nil
	}
	if m.st.View != nil && IsTask(*m.st.View) && sub.Task != *m.st.View {
		return 0, "not_current", "", nil
	}
	key := sub.Task + "#" + group
	var oldPath string
	if old := m.st.Submissions[key]; old != nil {
		oldPath = old.ShotPath
	}
	if write != nil {
		path, werr := write(m.st.Round)
		if werr != nil {
			return 0, "bad shot", "", werr
		}
		sub.ShotPath = path
	}
	sub.Group = group
	m.st.Submissions[key] = &sub
	m.commitLocked()
	obsolete := ""
	if oldPath != "" && oldPath != sub.ShotPath {
		obsolete = oldPath
	}
	return m.st.Version, "", obsolete, nil
}

func (m *Manager) SaveSnapshot(task, group string, save Save) (int, string) {
	count, code, _ := m.saveSnapshot(task, group, save, nil)
	return count, code
}

// SaveSnapshotWithShot validates first and then writes the optional
// screenshot under the manager lock.
func (m *Manager) SaveSnapshotWithShot(task, group string, save Save, write ShotWriter) (int, string, error) {
	return m.saveSnapshot(task, group, save, write)
}

func (m *Manager) saveSnapshot(task, group string, save Save, write ShotWriter) (int, string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.st.Started {
		return 0, "not_started", nil
	}
	if !IsTask(task) {
		return 0, "bad task", nil
	}
	group, err := NormalizeSubmitGroup(group)
	if err != nil {
		return 0, "bad group", nil
	}
	if write != nil {
		path, werr := write(m.st.Round)
		if werr != nil {
			return 0, "bad shot", werr
		}
		save.ShotPath = path
	}
	key := task + "#" + group
	list := append(m.st.Saves[key], save)
	if len(list) > 12 {
		list = list[len(list)-12:]
	}
	m.st.Saves[key] = list
	m.commitLocked()
	return len(list), "", nil
}

func (m *Manager) Clear(task string) int {
	m.mu.Lock()
	defer m.mu.Unlock()
	if task == "" || task == "all" {
		m.st.Submissions = map[string]*Submission{}
		m.st.Saves = map[string][]Save{}
	} else {
		for k := range m.st.Submissions {
			if len(k) > len(task) && k[:len(task)+1] == task+"#" {
				delete(m.st.Submissions, k)
			}
		}
	}
	m.commitLocked()
	return m.st.Version
}

func (m *Manager) Control(accepting bool) int {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.st.Accepting = accepting
	m.commitLocked()
	return m.st.Version
}

func (m *Manager) Annot(op string, stroke Stroke) (seq, count int) {
	m.mu.Lock()
	defer m.mu.Unlock()
	switch op {
	case "clear":
		m.st.Annot = []Stroke{}
	case "undo":
		if len(m.st.Annot) > 0 {
			m.st.Annot = m.st.Annot[:len(m.st.Annot)-1]
		}
	case "add":
		if len(stroke.Pts) >= 2 {
			color := stroke.Color
			if color == "" {
				color = "#ff3b30"
			}
			width := stroke.Width
			if width <= 0 {
				width = 3
			}
			pts := make([][2]float64, 0, len(stroke.Pts))
			for _, p := range stroke.Pts {
				pts = append(pts, [2]float64{round4(p[0]), round4(p[1])})
			}
			m.st.Annot = append(m.st.Annot, Stroke{Color: color, Width: width, Pts: pts})
		}
	}
	m.st.AnnotSeq++
	m.commitLocked()
	return m.st.AnnotSeq, len(m.st.Annot)
}

// FinishReset clears the class data and marks the lesson finished.
func (m *Manager) FinishReset() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.st.Submissions = map[string]*Submission{}
	m.st.Rounds = map[string]map[string]*Submission{}
	m.st.Round = 1
	m.st.Picked = map[string]*Pick{}
	m.st.Annot = []Stroke{}
	m.st.AnnotSeq = 0
	m.st.Saves = map[string][]Save{}
	m.st.Started = false
	m.st.View = nil
	m.st.Paused = true
	m.st.Accepting = false
	m.st.Finished = true
	m.st.TaskPage = 0
	if m.st.ClassID <= 0 {
		m.st.ClassID = 1
	}
	m.st.ClassID++
	m.commitLocked()
}

// SetClassInfo stores the dialog values before exporting.
func (m *Manager) SetClassInfo(ci ClassInfo) {
	m.mu.Lock()
	m.st.ClassInfo = ci
	m.mu.Unlock()
	m.SaveNow()
}

func (m *Manager) SetHomework(text string) {
	m.mu.Lock()
	m.st.Homework = text
	m.mu.Unlock()
	m.SaveNow()
}

func (m *Manager) ClearAnnotAnswers() {
	m.mu.Lock()
	m.st.Annot = []Stroke{}
	m.st.AnnotSeq++
	m.commitLocked()
	m.mu.Unlock()
}

func cloneSubs(in map[string]*Submission) map[string]*Submission {
	out := make(map[string]*Submission, len(in))
	for k, v := range in {
		if v == nil {
			continue
		}
		vv := *v
		out[k] = &vv
	}
	return out
}

func round4(v float64) float64 {
	return float64(int64(v*10000+0.5)) / 10000
}

// SaveNow persists the current snapshot without changing the version.
func (m *Manager) SaveNow() {
	m.mu.Lock()
	m.st.Normalize()
	if m.persist != nil {
		_ = m.persist.Save(&m.st)
	}
	m.mu.Unlock()
}

// SetHomeworkAndInfo updates the homework text/class info and persists it.
func (m *Manager) SetHomeworkAndInfo(text string, ci *ClassInfo) {
	m.mu.Lock()
	m.st.Homework = text
	if ci != nil {
		m.st.ClassInfo = *ci
	}
	m.st.Normalize()
	if m.persist != nil {
		_ = m.persist.Save(&m.st)
	}
	m.mu.Unlock()
}
