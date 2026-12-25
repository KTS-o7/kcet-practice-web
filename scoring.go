package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"slices"
)

// Marks are integer hundredths in memory and SQLite, decimal marks on the wire.
type Marks int64

func (m Marks) MarshalJSON() ([]byte, error) { return json.Marshal(float64(m) / 100) }

func (m *Marks) UnmarshalJSON(b []byte) error {
	var n float64
	if err := json.Unmarshal(b, &n); err != nil || string(b) == "null" || math.Abs(n) > math.MaxInt32 || math.Round(n*100)/100 != n {
		return fmt.Errorf("marks must be a number with at most two decimal places, got %s", b)
	}
	*m = Marks(math.Round(n * 100))
	return nil
}

type Scoring struct {
	Correct Marks `json:"correct"`
	Wrong   Marks `json:"wrong"`
	Partial Marks `json:"partial,omitempty"`
}

func (s *Scoring) UnmarshalJSON(b []byte) error {
	var rule struct {
		Correct Marks  `json:"correct"`
		Wrong   *Marks `json:"wrong"`
		Partial Marks  `json:"partial"`
	}
	if err := json.Unmarshal(b, &rule); err != nil {
		return err
	}
	if rule.Correct <= 0 || rule.Wrong == nil || *rule.Wrong > 0 || rule.Partial < 0 {
		return errors.New("scoring requires positive correct, non-positive wrong and non-negative partial marks")
	}
	*s = Scoring{Correct: rule.Correct, Wrong: *rule.Wrong, Partial: rule.Partial}
	return nil
}

var defaultScoring = Scoring{Correct: 100}

type Subsection struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	Questions   int      `json:"questions"`
	AnswerLimit *int     `json:"answer_limit,omitempty"`
	Selection   string   `json:"selection,omitempty"`
	Scoring     *Scoring `json:"scoring,omitempty"`
}

func (s Section) paper(defaults PaperSpec) PaperSpec {
	if s.Paper != nil {
		return *s.Paper
	}
	return defaults
}

// QuestionRule is the resolved, public part of a question's grading rules.
// Freeze it with the draw so later profile edits never change an open test.
type QuestionRule struct {
	Subject        string  `json:"subject"`
	Selection      string  `json:"selection"`
	Scoring        Scoring `json:"scoring"`
	Subsection     string  `json:"subsection,omitempty"`
	SubsectionName string  `json:"subsection_name,omitempty"`
	AnswerLimit    int     `json:"answer_limit,omitempty"`
}

func (r *QuestionRule) override(selection string, scoring *Scoring) {
	if selection != "" {
		r.Selection = selection
	}
	if scoring != nil {
		r.Scoring = *scoring
	}
}

func validSelection(s string) bool { return s == "" || s == "single" || s == "multiple" }

func (e *Exam) resolveRule(q *Question) error {
	sec, _ := e.Section(q.Subject)
	r := QuestionRule{Subject: q.Subject, Selection: e.Profile.Selection, Scoring: e.Profile.Scoring}
	r.override(sec.Selection, sec.Scoring)
	for _, sub := range sec.Subsections {
		if sub.ID == q.Subsection {
			r.Subsection, r.SubsectionName = sub.ID, sub.Name
			if sub.AnswerLimit != nil {
				r.AnswerLimit = *sub.AnswerLimit
			}
			r.override(sub.Selection, sub.Scoring)
			break
		}
	}
	if q.Subsection != r.Subsection || len(sec.Subsections) > 0 && q.Subsection == "" {
		return fmt.Errorf("missing or unknown subsection %q", q.Subsection)
	}
	r.override(q.Selection, q.Scoring)
	if !validSelection(r.Selection) {
		return fmt.Errorf("unknown selection %q", r.Selection)
	}
	if r.Selection == "multiple" {
		if len(q.Accepted) == 0 {
			return errors.New("multiple selection requires accepted options")
		}
		if r.Scoring.Partial*Marks(len(q.Accepted)-1) >= r.Scoring.Correct {
			return errors.New("a partial answer must earn less than full marks")
		}
	}
	q.rule = r
	return nil
}

// A blank is always worth zero. Partial credit never counts as a correct answer.
func (r QuestionRule) grade(q *Question, choices []int) (bool, Marks) {
	if len(choices) == 0 || q == nil {
		return false, 0
	}
	for _, choice := range choices {
		if !slices.Contains(q.Accepted, choice) {
			return false, r.Scoring.Wrong
		}
	}
	if r.Selection == "single" || len(choices) == len(q.Accepted) {
		return true, r.Scoring.Correct
	}
	if r.Scoring.Partial > 0 {
		return false, min(r.Scoring.Correct, Marks(len(choices))*r.Scoring.Partial)
	}
	return false, r.Scoring.Wrong
}
