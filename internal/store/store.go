// Package store persists the classroom in SQLite.  The database lives next to
// the executable in data/classroom.db; snapshots are also written to photos/.
package store

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"github.com/Kangaro0o/AI_Lession/internal/state"
	_ "modernc.org/sqlite"
)

type Store struct {
	db *sql.DB
}

const schema = `
CREATE TABLE IF NOT EXISTS meta (
	key   TEXT PRIMARY KEY,
	value TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS classes (
	id         INTEGER PRIMARY KEY,
	state_json TEXT NOT NULL,
	school     TEXT NOT NULL DEFAULT '',
	class_name TEXT NOT NULL DEFAULT '',
	teacher    TEXT NOT NULL DEFAULT '',
	homework   TEXT NOT NULL DEFAULT '',
	created_at TEXT NOT NULL,
	updated_at TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS submissions (
	class_id  INTEGER NOT NULL,
	round     INTEGER NOT NULL,
	task      TEXT NOT NULL,
	grp       TEXT NOT NULL,
	answer    TEXT NOT NULL DEFAULT '{}',
	layout    TEXT NOT NULL DEFAULT '[]',
	time_text TEXT NOT NULL DEFAULT '',
	shot_path TEXT NOT NULL DEFAULT '',
	updated_at TEXT NOT NULL,
	PRIMARY KEY (class_id, round, task, grp)
);
CREATE TABLE IF NOT EXISTS annotations (
	class_id INTEGER NOT NULL,
	seq      INTEGER NOT NULL,
	color    TEXT NOT NULL DEFAULT '#ff3b30',
	width    REAL NOT NULL DEFAULT 3,
	pts      TEXT NOT NULL DEFAULT '[]',
	PRIMARY KEY (class_id, seq)
);
`

func Open(path string) (*Store, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, err
	}
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	if _, err := db.Exec(schema); err != nil {
		db.Close()
		return nil, fmt.Errorf("create schema: %w", err)
	}
	return &Store{db: db}, nil
}

func (s *Store) Close() error { return s.db.Close() }

func (s *Store) DB() *sql.DB { return s.db }

func (s *Store) Load() (*state.State, error) {
	var idText string
	err := s.db.QueryRow(`SELECT value FROM meta WHERE key='current_class'`).Scan(&idText)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	id, _ := strconv.Atoi(idText)
	var raw string
	err = s.db.QueryRow(`SELECT state_json FROM classes WHERE id=?`, id).Scan(&raw)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var st state.State
	if err := json.Unmarshal([]byte(raw), &st); err != nil {
		return nil, err
	}
	st.Normalize()
	return &st, nil
}

func (s *Store) Save(st *state.State) error {
	if st == nil {
		return nil
	}
	st.Normalize()
	cp := st.Clone()
	// Never persist base64 screenshots in the database: they live in photos/.
	for _, sub := range cp.Submissions {
		sub.Shot = ""
	}
	for _, list := range cp.Saves {
		for i := range list {
			list[i].Shot = ""
		}
	}
	for _, round := range cp.Rounds {
		for _, sub := range round {
			sub.Shot = ""
		}
	}
	raw, err := json.Marshal(&cp)
	if err != nil {
		return err
	}
	now := time.Now().Format(time.RFC3339)
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	if _, err = tx.Exec(`INSERT INTO classes(id,state_json,school,class_name,teacher,homework,created_at,updated_at)
		VALUES(?,?,?,?,?,?,?,?)
		ON CONFLICT(id) DO UPDATE SET state_json=excluded.state_json, school=excluded.school,
			class_name=excluded.class_name, teacher=excluded.teacher, homework=excluded.homework,
			updated_at=excluded.updated_at`,
		st.ClassID, string(raw), st.ClassInfo.School, st.ClassInfo.ClassName, st.ClassInfo.Teacher,
		st.Homework, now, now); err != nil {
		return err
	}
	if _, err = tx.Exec(`INSERT INTO meta(key,value) VALUES('current_class',?)
		ON CONFLICT(key) DO UPDATE SET value=excluded.value`, strconv.Itoa(st.ClassID)); err != nil {
		return err
	}
	// Only the active class is kept; finished classes have already been
	// exported and must not leave data behind.
	if _, err = tx.Exec(`DELETE FROM classes WHERE id<>?`, st.ClassID); err != nil {
		return err
	}
	if _, err = tx.Exec(`DELETE FROM submissions WHERE class_id<>?`, st.ClassID); err != nil {
		return err
	}
	if _, err = tx.Exec(`DELETE FROM annotations WHERE class_id<>?`, st.ClassID); err != nil {
		return err
	}
	if _, err = tx.Exec(`DELETE FROM submissions WHERE class_id=?`, st.ClassID); err != nil {
		return err
	}
	if _, err = tx.Exec(`DELETE FROM annotations WHERE class_id=?`, st.ClassID); err != nil {
		return err
	}
	for _, sub := range st.Submissions {
		answer, _ := json.Marshal(sub.Answer)
		layout, _ := json.Marshal(sub.Layout)
		if _, err = tx.Exec(`INSERT INTO submissions(class_id,round,task,grp,answer,layout,time_text,shot_path,updated_at)
			VALUES(?,?,?,?,?,?,?,?,?)`, st.ClassID, st.Round, sub.Task, sub.Group, string(answer), string(layout),
			sub.Time, sub.ShotPath, now); err != nil {
			return err
		}
	}
	for i, stroke := range st.Annot {
		pts, _ := json.Marshal(stroke.Pts)
		if _, err = tx.Exec(`INSERT INTO annotations(class_id,seq,color,width,pts) VALUES(?,?,?,?,?)`,
			st.ClassID, i+1, stroke.Color, stroke.Width, string(pts)); err != nil {
			return err
		}
	}
	return tx.Commit()
}
