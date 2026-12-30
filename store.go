package main

import (
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	_ "modernc.org/sqlite"
)

const schema = `
CREATE TABLE IF NOT EXISTS users(
  id INTEGER PRIMARY KEY,
  username TEXT NOT NULL UNIQUE COLLATE NOCASE,
  created_at INTEGER NOT NULL
);
CREATE TABLE IF NOT EXISTS attempts(
  id TEXT PRIMARY KEY,
  user_id INTEGER NOT NULL REFERENCES users(id),
  subject TEXT NOT NULL,
  mode TEXT NOT NULL,
  practice INTEGER NOT NULL,
  title TEXT NOT NULL,
  question_ids TEXT NOT NULL,
  duration_s INTEGER NOT NULL,
  started_at INTEGER NOT NULL,
  submitted_at INTEGER,
  score INTEGER,
  total INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS attempts_user ON attempts(user_id, started_at DESC);
CREATE TABLE IF NOT EXISTS responses(
  attempt_id TEXT NOT NULL REFERENCES attempts(id),
  qid TEXT NOT NULL,
  choice INTEGER,
  marked INTEGER NOT NULL DEFAULT 0,
  time_ms INTEGER NOT NULL DEFAULT 0,
  revealed INTEGER NOT NULL DEFAULT 0,
  PRIMARY KEY(attempt_id, qid)
);
CREATE TABLE IF NOT EXISTS reports(
  id INTEGER PRIMARY KEY,
  user_id INTEGER NOT NULL,
  qid TEXT NOT NULL,
  note TEXT NOT NULL,
  created_at INTEGER NOT NULL
);
`

type Store struct{ db *sql.DB }

func OpenStore(path string) (*Store, error) {
	db, err := sql.Open("sqlite", "file:"+path+"?_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)&_pragma=foreign_keys(1)&_pragma=synchronous(NORMAL)")
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	if _, err := db.Exec(schema); err != nil {
		return nil, err
	}
	// Migrations are additive only: existing rows and progress are never rewritten.
	// v2: per-user passwords (accounts created by the student himself)
	if err := addColumn(db, "users", "password_hash", "TEXT NOT NULL DEFAULT ''"); err != nil {
		return nil, err
	}
	// v3: when a response was last saved, for the admin activity view (old rows stay NULL)
	if err := addColumn(db, "responses", "updated_at", "INTEGER"); err != nil {
		return nil, err
	}
	// v4: session generation. Bumped on every password change, which signs out all other devices.
	if err := addColumn(db, "users", "session_gen", "INTEGER NOT NULL DEFAULT 0"); err != nil {
		return nil, err
	}
	// v5: bcrypt hash of the account's one-time recovery code ('' = none yet)
	if err := addColumn(db, "users", "recovery_hash", "TEXT NOT NULL DEFAULT ''"); err != nil {
		return nil, err
	}
	// v6: usage-analytics choice. NULL = never asked (counts as on), 1 = on, 0 = turned off.
	if err := addColumn(db, "users", "analytics_consent", "INTEGER"); err != nil {
		return nil, err
	}
	// v7: all attempts made before multi-exam support belong to the original exam.
	if err := addColumn(db, "attempts", "exam", "TEXT NOT NULL DEFAULT 'kcet'"); err != nil {
		return nil, err
	}
	// v8: keep score (raw correct) and choice (first option) readable by v7.
	// NULL marks and rules identify legacy attempts, including rollback writes.
	for _, col := range []struct{ name, decl string }{
		{"settings", "TEXT NOT NULL DEFAULT '{}'"},
		{"rules", "TEXT"},
		{"marks", "INTEGER"},
		{"max_marks", "INTEGER"},
		{"section_scores", "TEXT"},
	} {
		if err := addColumn(db, "attempts", col.name, col.decl); err != nil {
			return nil, err
		}
	}
	if err := addColumn(db, "responses", "choices", "TEXT"); err != nil {
		return nil, err
	}
	// v9: the number typed for a typed question. NULL for every other answer.
	if err := addColumn(db, "responses", "typed", "TEXT"); err != nil {
		return nil, err
	}
	return &Store{db}, nil
}

func addColumn(db *sql.DB, table, col, decl string) error {
	var n int
	if err := db.QueryRow(`SELECT COUNT(*) FROM pragma_table_info(?) WHERE name = ?`, table, col).Scan(&n); err != nil {
		return err
	}
	if n > 0 {
		return nil
	}
	_, err := db.Exec(`ALTER TABLE ` + table + ` ADD COLUMN ` + col + ` ` + decl)
	return err
}

var errUserExists = errors.New("user exists")

// CreateUser adds a new account; errUserExists if the name is taken (case-insensitive).
func (s *Store) CreateUser(name, hash, recoveryHash string, analytics bool) (int64, error) {
	res, err := s.db.Exec(`INSERT INTO users(username, created_at, password_hash, recovery_hash, analytics_consent) VALUES(?, ?, ?, ?, ?) ON CONFLICT(username) DO NOTHING`, name, time.Now().Unix(), hash, recoveryHash, analytics)
	if err != nil {
		return 0, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return 0, errUserExists
	}
	return res.LastInsertId()
}

// Account is what login needs to know about a user.
type Account struct {
	ID       int64
	Name     string // as stored (original capitalisation)
	Hash     string // bcrypt
	Gen      int    // session generation
	Recovery string // bcrypt of the recovery code, '' if none
	Consent  *bool  // usage analytics: nil = not asked yet
}

// AccountByName looks up an account by name (case-insensitive).
func (s *Store) AccountByName(name string) (*Account, error) {
	return s.account(`username = ?`, name)
}

// AccountByID looks up an account by id.
func (s *Store) AccountByID(id int64) (*Account, error) {
	return s.account(`id = ?`, id)
}

func (s *Store) account(where string, arg any) (*Account, error) {
	a := &Account{}
	err := s.db.QueryRow(`SELECT id, username, password_hash, session_gen, recovery_hash, analytics_consent FROM users WHERE `+where, arg).Scan(&a.ID, &a.Name, &a.Hash, &a.Gen, &a.Recovery, &a.Consent)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, errNotFound
	}
	return a, err
}

// SetAnalyticsConsent records whether the student allows usage analytics while logged in.
func (s *Store) SetAnalyticsConsent(id int64, allow bool) error {
	_, err := s.db.Exec(`UPDATE users SET analytics_consent = ? WHERE id = ?`, allow, id)
	return err
}

// SetRecovery replaces the account's recovery code (the old one stops working).
func (s *Store) SetRecovery(id int64, recoveryHash string) error {
	res, err := s.db.Exec(`UPDATE users SET recovery_hash = ? WHERE id = ?`, recoveryHash, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return errNotFound
	}
	return nil
}

// ResetPassword sets a new password and a new recovery code together (the used code is spent),
// and bumps the session generation so every device is signed out. Returns the new generation.
func (s *Store) ResetPassword(id int64, hash, recoveryHash string) (int, error) {
	var gen int
	err := s.db.QueryRow(`UPDATE users SET password_hash = ?, recovery_hash = ?, session_gen = session_gen + 1 WHERE id = ? RETURNING session_gen`, hash, recoveryHash, id).Scan(&gen)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, errNotFound
	}
	return gen, err
}

// SessionGen is the account's current session generation; errNotFound if the account is gone.
func (s *Store) SessionGen(id int64) (int, error) {
	var gen int
	err := s.db.QueryRow(`SELECT session_gen FROM users WHERE id = ?`, id).Scan(&gen)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, errNotFound
	}
	return gen, err
}

// SetPassword stores a new password hash and bumps the session generation, so every existing
// login cookie for this account stops working. Returns the new generation.
func (s *Store) SetPassword(id int64, hash string) (int, error) {
	var gen int
	err := s.db.QueryRow(`UPDATE users SET password_hash = ?, session_gen = session_gen + 1 WHERE id = ? RETURNING session_gen`, hash, id).Scan(&gen)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, errNotFound
	}
	return gen, err
}

// UserInfo is an account as the admin dashboard sees it.
type UserInfo struct {
	ID         int64  `json:"id"`
	Name       string `json:"name"`
	Joined     int64  `json:"joined"`
	LastActive int64  `json:"last_active"`
}

// UserInfoByID returns the account and when it last did anything (started or finished a test, saved an answer).
func (s *Store) UserInfoByID(id int64) (*UserInfo, error) {
	u := &UserInfo{}
	err := s.db.QueryRow(`SELECT u.id, u.username, u.created_at, MAX(u.created_at,
		  IFNULL((SELECT MAX(MAX(started_at, IFNULL(submitted_at, 0))) FROM attempts WHERE user_id = u.id), 0),
		  IFNULL((SELECT MAX(r.updated_at) FROM responses r JOIN attempts a ON a.id = r.attempt_id WHERE a.user_id = u.id), 0))
		FROM users u WHERE u.id = ?`, id).Scan(&u.ID, &u.Name, &u.Joined, &u.LastActive)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, errNotFound
	}
	return u, err
}

func (s *Store) CreateAttempt(a *Attempt) error {
	ids, _ := json.Marshal(a.QuestionIDs)
	settings, _ := json.Marshal(a.AttemptSettings)
	rules, _ := json.Marshal(a.Rules)
	_, err := s.db.Exec(`INSERT INTO attempts(id,user_id,exam,subject,mode,practice,title,question_ids,duration_s,started_at,total,settings,rules,max_marks)
		VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?)`, a.ID, a.UserID, a.Exam, a.Subject, a.Mode, a.Practice, a.Title, string(ids), a.DurationS, a.StartedAt, a.Total, string(settings), string(rules), a.MaxScore)
	return err
}

const attemptCols = `id,user_id,exam,subject,mode,practice,title,duration_s,started_at,submitted_at,
  COALESCE(marks,score*100),COALESCE(max_marks,total*100),total,settings,section_scores,
  (SELECT COUNT(*) FROM responses r WHERE r.attempt_id = attempts.id AND (r.choice IS NOT NULL OR r.typed IS NOT NULL))`

func scanAttempt(row interface{ Scan(...any) error }, detail bool) (*Attempt, error) {
	var a Attempt
	var ids, settings string
	var rules, sections *string
	fields := []any{&a.ID, &a.UserID, &a.Exam, &a.Subject, &a.Mode, &a.Practice, &a.Title, &a.DurationS, &a.StartedAt, &a.SubmittedAt, &a.Score, &a.MaxScore, &a.Total, &settings, &sections, &a.Answered}
	if detail {
		fields = append(fields, &ids, &rules)
	}
	if err := row.Scan(fields...); err != nil {
		return nil, err
	}
	a.Scoring = defaultScoring
	if err := json.Unmarshal([]byte(settings), &a.AttemptSettings); err != nil {
		return nil, err
	}
	if sections != nil {
		if err := json.Unmarshal([]byte(*sections), &a.SectionScores); err != nil {
			return nil, err
		}
	}
	if detail {
		if err := json.Unmarshal([]byte(ids), &a.QuestionIDs); err != nil {
			return nil, err
		}
		if rules != nil {
			if err := json.Unmarshal([]byte(*rules), &a.Rules); err != nil {
				return nil, err
			}
		}
	}
	return &a, nil
}

var errNotFound = errors.New("not found")

func (s *Store) GetAttempt(id string, userID int64) (*Attempt, error) {
	a, err := scanAttempt(s.db.QueryRow(`SELECT `+attemptCols+`,question_ids,rules FROM attempts WHERE id = ? AND user_id = ?`, id, userID), true)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, errNotFound
	}
	return a, err
}

func (s *Store) ListAttempts(userID int64, limit int, exam string) ([]*Attempt, error) {
	rows, err := s.db.Query(`SELECT `+attemptCols+` FROM attempts WHERE user_id = ? AND exam = ? ORDER BY started_at DESC, rowid DESC LIMIT ?`, userID, exam, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []*Attempt{}
	for rows.Next() {
		a, err := scanAttempt(rows, false)
		if err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// Expired attempts may be older than the current page of history.
func (s *Store) expiredAttempts(userID int64, exam string, now int64) ([]*Attempt, error) {
	rows, err := s.db.Query(`SELECT `+attemptCols+`,question_ids,rules FROM attempts
    WHERE submitted_at IS NULL AND duration_s>0 AND started_at+duration_s<?
      AND (?=0 OR user_id=?) AND (?='' OR exam=?)`, now-saveGrace, userID, userID, exam, exam)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*Attempt
	for rows.Next() {
		a, err := scanAttempt(rows, true)
		if err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

type Response struct {
	QID      string `json:"qid"`
	Choice   *int   `json:"choice"`
	Answer
	Marked   bool   `json:"marked"`
	TimeMS   int64  `json:"time_ms"`
	Revealed bool   `json:"revealed"`
}

// Only multiple-answer questions need the new column. Single-choice and v7
// responses share the old representation, even when written after rollback.
func savedChoices(choice *int, raw *string) ([]int, error) {
	if raw != nil {
		var choices []int
		err := json.Unmarshal([]byte(*raw), &choices)
		return choices, err
	}
	if choice != nil {
		return []int{*choice}, nil
	}
	return []int{}, nil
}

type queryer interface {
	Query(string, ...any) (*sql.Rows, error)
}

func responses(db queryer, attemptID string) (map[string]*Response, error) {
	rows, err := db.Query(`SELECT qid,choice,choices,COALESCE(typed,''),marked,time_ms,revealed FROM responses WHERE attempt_id = ?`, attemptID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]*Response{}
	for rows.Next() {
		var r Response
		var raw *string
		if err := rows.Scan(&r.QID, &r.Choice, &raw, &r.Text, &r.Marked, &r.TimeMS, &r.Revealed); err != nil {
			return nil, err
		}
		r.Choices, err = savedChoices(r.Choice, raw)
		if err != nil {
			return nil, err
		}
		out[r.QID] = &r
	}
	return out, rows.Err()
}

// The store uses one connection. Start the transaction after reading the HTTP
// body, then recheck submission, clock and quota before accepting a save.
func (s *Store) SaveResponse(a *Attempt, rule QuestionRule, r *Response) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var open bool
	if err := tx.QueryRow(`SELECT EXISTS(SELECT 1 FROM attempts WHERE id=? AND submitted_at IS NULL)`, a.ID).Scan(&open); err != nil {
		return err
	}
	now := time.Now().Unix()
	if !open || a.Expired(now) {
		return errClosed
	}
	if !a.canSave(rule.Subject, r.Revealed, now) {
		return errSectionLocked
	}
	if rule.AnswerLimit > 0 && !r.blank() {
		saved, err := responses(tx, a.ID)
		if err != nil {
			return err
		}
		if err := a.checkLimit(rule, r.QID, saved); err != nil {
			return err
		}
	}
	var raw *string
	if rule.Selection == "multiple" {
		b, _ := json.Marshal(r.Choices)
		val := string(b)
		raw = &val
	}
	err = tx.QueryRow(`INSERT INTO responses(attempt_id,qid,choice,choices,typed,marked,time_ms,revealed,updated_at) VALUES(?,?,?,?,NULLIF(?,''),?,?,?,?)
    ON CONFLICT(attempt_id,qid) DO UPDATE SET
      choice = CASE WHEN responses.revealed THEN responses.choice ELSE excluded.choice END,
      choices = CASE WHEN responses.revealed THEN responses.choices ELSE excluded.choices END,
      typed = CASE WHEN responses.revealed THEN responses.typed ELSE excluded.typed END,
      marked = CASE WHEN excluded.revealed THEN responses.marked ELSE excluded.marked END,
      time_ms = MAX(responses.time_ms, excluded.time_ms),
      revealed = MAX(responses.revealed, excluded.revealed),
      updated_at = excluded.updated_at
    RETURNING choice,choices,COALESCE(typed,'')`, a.ID, r.QID, r.Choice, raw, r.Text, r.Marked, r.TimeMS, r.Revealed, now).Scan(&r.Choice, &raw, &r.Text)
	if err != nil {
		return err
	}
	r.Choices, err = savedChoices(r.Choice, raw)
	if err != nil {
		return err
	}
	return tx.Commit()
}

// Read the final responses and write the grade in one transaction. If another
// request won, return its stored result without recomputing any marks.
func (s *Store) Submit(a *Attempt, exam *Exam) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	stored, err := scanAttempt(tx.QueryRow(`SELECT `+attemptCols+` FROM attempts WHERE id=?`, a.ID), false)
	if err != nil {
		return err
	}
	if stored.SubmittedAt != nil {
		stored.Rules, stored.QuestionIDs = a.Rules, a.QuestionIDs
		*a = *stored
		return nil
	}
	saved, err := responses(tx, a.ID)
	if err != nil {
		return err
	}
	count := a.grade(exam, saved, time.Now().Unix())
	var sections any
	if a.SectionScores != nil {
		b, _ := json.Marshal(a.SectionScores)
		sections = string(b)
	}
	_, err = tx.Exec(`UPDATE attempts SET submitted_at=?,score=?,marks=?,section_scores=? WHERE id=? AND submitted_at IS NULL`,
		a.SubmittedAt, count, a.Score, sections, a.ID)
	if err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) DeleteUnsubmitted(attemptID string, userID int64) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`DELETE FROM responses WHERE attempt_id IN (SELECT id FROM attempts WHERE id = ? AND user_id = ? AND submitted_at IS NULL)`, attemptID, userID); err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM attempts WHERE id = ? AND user_id = ? AND submitted_at IS NULL`, attemptID, userID); err != nil {
		return err
	}
	return tx.Commit()
}

type HistRow struct {
	AttemptID string
	QID       string
	Answer
	Multiple  bool
	TimeMS    int64
	Submitted int64
}

func (h HistRow) correct(q *Question) bool {
	rule:=QuestionRule{Selection:"single"}
	if h.Multiple {rule.Selection="multiple"}
	if h.Text != "" {rule.Selection="typed"}
	correct,_:=rule.grade(q,h.Answer)
	return correct
}

// Start from the draw, not just saved responses: an unvisited question is a skip.
// Include unfinished draws when ranking candidates, to avoid repeating them.
func (s *Store) History(userID int64, exam string, includeOpen bool) ([]HistRow, error) {
	rows, err := s.db.Query(`SELECT a.id,q.value,r.choice,r.choices,COALESCE(r.typed,''),COALESCE(r.time_ms,0),COALESCE(a.submitted_at,0)
    FROM attempts a JOIN json_each(a.question_ids) q
    LEFT JOIN responses r ON a.id=r.attempt_id AND r.qid=q.value
    WHERE a.user_id=? AND a.exam=? AND (? OR a.submitted_at IS NOT NULL)
    ORDER BY a.submitted_at,a.rowid`, userID, exam, includeOpen)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []HistRow
	for rows.Next() {
		var h HistRow
		var choice *int
		var raw *string
		if err := rows.Scan(&h.AttemptID, &h.QID, &choice, &raw, &h.Text, &h.TimeMS, &h.Submitted); err != nil {
			return nil, err
		}
		h.Multiple = raw != nil
		h.Choices, err = savedChoices(choice, raw)
		if err != nil {
			return nil, err
		}
		out = append(out, h)
	}
	return out, rows.Err()
}

func (s *Store) Report(userID int64, qid, note string) error {
	_, err := s.db.Exec(`INSERT INTO reports(user_id,qid,note,created_at) VALUES(?,?,?,?)`, userID, qid, note, time.Now().Unix())
	return err
}
