// Package state contains the classroom state machine shared by the teacher,
// student and casting pages.  The JSON field names intentionally match the
// original Python implementation so that the untouched courseware keeps
// working.
package state

import (
	"fmt"
	"strconv"
	"strings"
)

const (
	GroupMax = 15
	SiteName = "bulb"
	// SaveLimit is the number of "保存一次" snapshots kept per task/group.
	// Older snapshots are dropped, but the response and /api/saves report it
	// instead of silently losing them.
	SaveLimit = 20
)

var Tasks = []string{"task1", "task2", "task3", "task4"}

// Submission is one group's answer for one task in the current round.
type Submission struct {
	Group    string `json:"group"`
	Task     string `json:"task"`
	Answer   any    `json:"answer"`
	Shot     string `json:"shot,omitempty"`
	Layout   any    `json:"layout"`
	Time     string `json:"time"`
	ShotPath string `json:"shotPath,omitempty"`
}

// Save is one snapshot saved from the "造光" page.
type Save struct {
	Shot     string `json:"shot,omitempty"`
	Layout   any    `json:"layout"`
	Time     string `json:"time"`
	ShotPath string `json:"shotPath,omitempty"`
}

// Pick records which tablet claimed a group number.
type Pick struct {
	Dev string  `json:"dev"`
	At  float64 `json:"at"`
}

// Stroke is one teacher annotation stroke.  Points are normalised to 0..1.
type Stroke struct {
	Color string       `json:"color"`
	Width float64      `json:"width"`
	Pts   [][2]float64 `json:"pts"`
}

// ClassInfo is the information entered in the "下课" dialog.
type ClassInfo struct {
	School    string `json:"school"`
	ClassName string `json:"className"`
	Teacher   string `json:"teacher"`
}

// State is the single source of truth for the classroom.  Field names are
// part of the HTTP contract.
type State struct {
	Version     int                               `json:"version"`
	Submissions map[string]*Submission            `json:"submissions"`
	Saves       map[string][]Save                 `json:"saves"`
	Accepting   bool                              `json:"accepting"`
	View        *string                           `json:"view"`
	Started     bool                              `json:"started"`
	Paused      bool                              `json:"paused"`
	Picked      map[string]*Pick                  `json:"picked"`
	Annot       []Stroke                          `json:"annot"`
	AnnotSeq    int                               `json:"annotSeq"`
	Homework    string                            `json:"homework"`
	ClassInfo   ClassInfo                         `json:"classInfo"`
	ClassID     int                               `json:"classId"`
	Finished    bool                              `json:"finished"`
	Round       int                               `json:"round"`
	Rounds      map[string]map[string]*Submission `json:"rounds"`
	// SaveDropped counts how many old snapshots were evicted per task#group
	// because SaveLimit was reached.
	SaveDropped map[string]int `json:"saveDropped,omitempty"`
	// TaskPage is the current page (1-4) of the task1 (辨光) courseware,
	// 0 when not in task1 or unknown.  Students follow this value.
	TaskPage int `json:"taskPage"`

	// Filled in by the server for /api/state and WebSocket snapshots.
	StudentURL string `json:"studentUrl,omitempty"`
	GroupMax   int    `json:"groupMax,omitempty"`
	Site       string `json:"site,omitempty"`
}

// New returns the same defaults as the original program.
func New() State {
	return State{
		Version:     0,
		Submissions: map[string]*Submission{},
		Saves:       map[string][]Save{},
		Accepting:   true,
		View:        nil,
		Started:     false,
		Paused:      true,
		Picked:      map[string]*Pick{},
		Annot:       []Stroke{},
		AnnotSeq:    0,
		Homework:    "",
		ClassInfo:   ClassInfo{},
		ClassID:     1,
		Finished:    false,
		Round:       1,
		Rounds:      map[string]map[string]*Submission{},
	}
}

// Normalize fills in maps and slices that may be missing in old databases.
func (s *State) Normalize() {
	if s.Submissions == nil {
		s.Submissions = map[string]*Submission{}
	}
	if s.Saves == nil {
		s.Saves = map[string][]Save{}
	}
	if s.Picked == nil {
		s.Picked = map[string]*Pick{}
	}
	if s.Annot == nil {
		s.Annot = []Stroke{}
	}
	if s.Rounds == nil {
		s.Rounds = map[string]map[string]*Submission{}
	}
	if s.SaveDropped == nil {
		s.SaveDropped = map[string]int{}
	}
	if s.ClassID <= 0 {
		s.ClassID = 1
	}
	if s.Round <= 0 {
		s.Round = 1
	}
	if s.GroupMax <= 0 {
		s.GroupMax = GroupMax
	}
	if s.Site == "" {
		s.Site = SiteName
	}
}

// Clone makes a deep copy.  Answer/Layout values are shared but only read.
func (s State) Clone() State {
	c := s
	c.Submissions = make(map[string]*Submission, len(s.Submissions))
	for k, v := range s.Submissions {
		if v == nil {
			continue
		}
		vv := *v
		c.Submissions[k] = &vv
	}
	c.Saves = make(map[string][]Save, len(s.Saves))
	for k, list := range s.Saves {
		cp := make([]Save, len(list))
		copy(cp, list)
		c.Saves[k] = cp
	}
	c.Picked = make(map[string]*Pick, len(s.Picked))
	for k, v := range s.Picked {
		if v == nil {
			continue
		}
		vv := *v
		c.Picked[k] = &vv
	}
	c.Annot = make([]Stroke, len(s.Annot))
	copy(c.Annot, s.Annot)
	c.Rounds = make(map[string]map[string]*Submission, len(s.Rounds))
	for rk, round := range s.Rounds {
		m := make(map[string]*Submission, len(round))
		for k, v := range round {
			if v == nil {
				continue
			}
			vv := *v
			m[k] = &vv
		}
		c.Rounds[rk] = m
	}
	c.SaveDropped = make(map[string]int, len(s.SaveDropped))
	for k, v := range s.SaveDropped {
		c.SaveDropped[k] = v
	}
	return c
}

// StateView is the JSON shape produced by ToView.
type StateView struct {
	Version     int                               `json:"version"`
	Submissions map[string]*Submission            `json:"submissions"`
	Saves       map[string]int                    `json:"saves"`
	Accepting   bool                              `json:"accepting"`
	View        *string                           `json:"view"`
	Started     bool                              `json:"started"`
	Paused      bool                              `json:"paused"`
	Picked      map[string]*Pick                  `json:"picked"`
	Annot       []Stroke                          `json:"annot"`
	AnnotSeq    int                               `json:"annotSeq"`
	Homework    string                            `json:"homework"`
	ClassInfo   ClassInfo                         `json:"classInfo"`
	ClassID     int                               `json:"classId"`
	Finished    bool                              `json:"finished"`
	Round       int                               `json:"round"`
	Rounds      map[string]map[string]*Submission `json:"rounds"`
	TaskPage    int                               `json:"taskPage"`
	StudentURL  string                            `json:"studentUrl"`
	GroupMax    int                               `json:"groupMax"`
	Site        string                            `json:"site"`
}

// ToView builds the lightweight browser representation.
func (s State) ToView() StateView {
	s.Normalize()
	subs := make(map[string]*Submission, len(s.Submissions))
	for k, v := range s.Submissions {
		if v == nil {
			continue
		}
		vv := *v
		vv.Shot = ""
		vv.ShotPath = ""
		subs[k] = &vv
	}
	rounds := make(map[string]map[string]*Submission, len(s.Rounds))
	for rk, round := range s.Rounds {
		m := make(map[string]*Submission, len(round))
		for k, v := range round {
			if v == nil {
				continue
			}
			vv := *v
			vv.Shot = ""
			vv.ShotPath = ""
			m[k] = &vv
		}
		rounds[rk] = m
	}
	counts := make(map[string]int, len(s.Saves))
	for k, list := range s.Saves {
		counts[k] = len(list)
	}
	picked := make(map[string]*Pick, len(s.Picked))
	for k, v := range s.Picked {
		if v == nil {
			continue
		}
		vv := *v
		picked[k] = &vv
	}
	annot := make([]Stroke, len(s.Annot))
	copy(annot, s.Annot)
	return StateView{
		Version:     s.Version,
		Submissions: subs,
		Saves:       counts,
		Accepting:   s.Accepting,
		View:        s.View,
		Started:     s.Started,
		Paused:      s.Paused,
		Picked:      picked,
		Annot:       annot,
		AnnotSeq:    s.AnnotSeq,
		Homework:    s.Homework,
		ClassInfo:   s.ClassInfo,
		ClassID:     s.ClassID,
		Finished:    s.Finished,
		Round:       s.Round,
		Rounds:      rounds,
		TaskPage:    s.TaskPage,
		StudentURL:  s.StudentURL,
		GroupMax:    s.GroupMax,
		Site:        s.Site,
	}
}

func IsTask(v string) bool {
	for _, t := range Tasks {
		if t == v {
			return true
		}
	}
	return false
}

func ValidateView(v *string) error {
	if v == nil {
		return nil
	}
	if !IsTask(*v) {
		return fmt.Errorf("bad view")
	}
	return nil
}

// NormalizeGroup canonicalises a group number.  Leading zeros are removed
// ("01" and "1" identify the same group) and only ASCII decimal values within
// 1..15 are accepted.
func NormalizeGroup(g string) (string, error) {
	g = strings.TrimSpace(g)
	if g == "" {
		return "", fmt.Errorf("bad group")
	}
	for i := 0; i < len(g); i++ {
		if g[i] < '0' || g[i] > '9' {
			return "", fmt.Errorf("bad group")
		}
	}
	n, err := strconv.Atoi(g)
	if err != nil || n < 1 || n > GroupMax {
		return "", fmt.Errorf("bad group")
	}
	return strconv.Itoa(n), nil
}

// NormalizeSubmitGroup keeps the original /api/submit fallback for an empty
// group ("未编号") but rejects non-numeric groups.
func NormalizeSubmitGroup(g string) (string, error) {
	g = strings.TrimSpace(g)
	// Empty is the original server's documented fallback.  "未编号" is
	// already normalised, so submitting it again must be idempotent.
	if g == "" || g == "未编号" {
		return "未编号", nil
	}
	return NormalizeGroup(g)
}

func ParseGroup(g string) (int, error) {
	ng, err := NormalizeGroup(g)
	if err != nil {
		return 0, err
	}
	n, _ := strconv.Atoi(ng)
	return n, nil
}
