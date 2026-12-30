package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"regexp"
	"slices"
	"strings"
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

func validSelection(s string) bool {
	return s == "" || s == "single" || s == "multiple" || s == "typed"
}

// Answer is what a student gave: options for a choice question, a number for a typed one.
type Answer struct {
	Choices []int  `json:"choices"`
	Text    string `json:"text,omitempty"`
}

func (a Answer) blank() bool { return len(a.Choices) == 0 && a.Text == "" }

const maxTyped = 20

var typedRE = regexp.MustCompile(`^(-?)0*([0-9]*)(?:\.([0-9]*?)0*)?$`)

// typedNumber gives every spelling of a number one form, so typed answers are compared
// exactly: " 042.50" and "42.5" are the same answer. It works on the digits, never on a
// float, so nothing is rounded. False means the text is not a plain decimal number.
func typedNumber(s string) (string, bool) {
	s = strings.ReplaceAll(strings.TrimSpace(s), "\u2212", "-")
	m := typedRE.FindStringSubmatch(s)
	if m == nil || len(s) > maxTyped || !strings.ContainsAny(s, "0123456789") {
		return "", false
	}
	sign, whole, fraction := m[1], m[2], m[3]
	if whole == "" {
		whole = "0"
	}
	if fraction != "" {
		return sign + whole + "." + fraction, true
	}
	if whole == "0" {
		sign = ""
	}
	return sign + whole, true
}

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
	if r.Selection == "typed" && r.Scoring.Wrong < 0 && q.Selection == "typed" && q.Scoring == nil {
		return errors.New("a typed question must state its own scoring when the paper has negative marking")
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
func (r QuestionRule) grade(q *Question, given Answer) (bool, Marks) {
	if given.blank() || q == nil {
		return false, 0
	}
	if r.Selection == "typed" {
		if slices.Contains(q.AcceptedText, given.Text) {
			return true, r.Scoring.Correct
		}
		return false, r.Scoring.Wrong
	}
	choices := given.Choices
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
