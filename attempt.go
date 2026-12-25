package main

import (
	"errors"
	"fmt"
	"slices"
)

type SectionWindow struct {
	Subject  string `json:"subject"`
	StartsAt int64  `json:"starts_at"`
	EndsAt   int64  `json:"ends_at"`
}

type SectionScore struct {
	Score    Marks `json:"score"`
	MaxScore Marks `json:"max_score"`
	Total    int   `json:"total"`
}

type AttemptSettings struct {
	Scoring        Scoring         `json:"scoring"`
	Paper          string          `json:"paper,omitempty"`
	Chapters       []string        `json:"chapters,omitempty"`
	IncludeOOS     bool            `json:"include_oos"`
	SectionWindows []SectionWindow `json:"section_windows,omitempty"`
}

type Attempt struct {
	AttemptSettings
	Exam          string                  `json:"exam"`
	ID            string                  `json:"id"`
	UserID        int64                   `json:"-"`
	Subject       string                  `json:"subject"`
	Mode          string                  `json:"mode"`
	Practice      bool                    `json:"practice"`
	Title         string                  `json:"title"`
	QuestionIDs   []string                `json:"-"`
	Rules         map[string]QuestionRule `json:"-"`
	DurationS     int                     `json:"duration_s"`
	StartedAt     int64                   `json:"started_at"`
	SubmittedAt   *int64                  `json:"submitted_at"`
	Score         *Marks                  `json:"score"`
	MaxScore      Marks                   `json:"max_score"`
	SectionScores map[string]SectionScore `json:"section_scores,omitempty"`
	Total         int                     `json:"total"`
	Answered      int                     `json:"answered"`
}

func (a *Attempt) Deadline() int64 {
	if a.DurationS == 0 {
		return 0
	}
	return a.StartedAt + int64(a.DurationS)
}

const saveGrace = 10

func (a *Attempt) Expired(now int64) bool {
	return a.DurationS > 0 && now > a.Deadline()+saveGrace
}

func (a *Attempt) snapshot(qs []*Question) {
	a.Rules = make(map[string]QuestionRule, len(qs))
	for _, q := range qs {
		rule := q.rule
		if a.Mode == "quick" || a.Mode == "chapter" {
			rule.AnswerLimit = 0
		}
		a.QuestionIDs = append(a.QuestionIDs, q.ID)
		a.Rules[q.ID] = rule
	}
	a.Total = len(a.QuestionIDs)
	for _, section := range a.sectionTotals() {
		a.MaxScore += section.MaxScore
	}
}

// Pre-v8 attempts were always single choice and worth one mark per question.
func (a *Attempt) rule(q *Question) QuestionRule {
	if rule, ok := a.Rules[q.ID]; ok {
		return rule
	}
	return QuestionRule{Subject: q.Subject, Selection: "single", Scoring: defaultScoring}
}

type groupKey struct{ subject, subsection string }

func (r QuestionRule) group() groupKey { return groupKey{r.Subject, r.Subsection} }

// If only K out of N may be answered, the maximum is the best K rewards,
// even when individual questions override their subsection's scoring.
func (a *Attempt) sectionTotals() map[string]SectionScore {
	totals := map[string]SectionScore{}
	limited := map[groupKey][]Marks{}
	for _, rule := range a.Rules {
		total := totals[rule.Subject]
		total.Total++
		if rule.AnswerLimit == 0 {
			total.MaxScore += rule.Scoring.Correct
		} else {
			key := rule.group()
			rewards := append(limited[key], rule.Scoring.Correct)
			if len(rewards) > rule.AnswerLimit {
				slices.Sort(rewards)
				rewards = rewards[1:]
			}
			limited[key] = rewards
		}
		totals[rule.Subject] = total
	}
	for key, rewards := range limited {
		total := totals[key.subject]
		for _, m := range rewards {
			total.MaxScore += m
		}
		totals[key.subject] = total
	}
	return totals
}

func (a *Attempt) grade(exam *Exam, responses map[string]*Response, now int64) int {
	var earned Marks
	correct := 0
	a.Answered = 0
	if a.Mode == "full" {
		a.SectionScores = a.sectionTotals()
	}
	for _, id := range a.QuestionIDs {
		q := exam.Questions[id]
		if q == nil {
			continue
		}
		rule := a.rule(q)
		var marks Marks
		if r := responses[id]; r != nil && len(r.Choices) > 0 {
			a.Answered++
			ok, m := rule.grade(q, r.Choices)
			if ok {
				correct++
			}
			marks = m
			earned += m
		}
		if a.SectionScores != nil {
			s := a.SectionScores[rule.Subject]
			if len(a.Rules) == 0 {
				s.Total++
				s.MaxScore += defaultScoring.Correct
			}
			s.Score += marks
			a.SectionScores[rule.Subject] = s
		}
	}
	if a.DurationS > 0 {
		now = min(now, a.Deadline())
	}
	a.SubmittedAt, a.Score = &now, &earned
	return correct
}

var (
	errClosed        = errors.New("This test is already submitted.")
	errSectionLocked = errors.New("This section is outside its allotted time.")
	errAnswerLimit   = errors.New("answer limit reached")
)

func (a *Attempt) canSave(subject string, reveal bool, now int64) bool {
	if len(a.SectionWindows) == 0 {
		return true
	}
	for _, window := range a.SectionWindows {
		if window.Subject == subject {
			return window.StartsAt <= now && (now < window.EndsAt || !reveal && now <= window.EndsAt+saveGrace)
		}
	}
	return false
}

func (a *Attempt) checkLimit(rule QuestionRule, id string, responses map[string]*Response) error {
	count := 0
	for qid, r := range responses {
		if id != qid && r.Choice != nil && a.Rules[qid].group() == rule.group() {
			count++
		}
	}
	if count >= rule.AnswerLimit {
		return fmt.Errorf("%w for %s. Clear another answer in this subsection first (maximum %d).", errAnswerLimit, rule.SubsectionName, rule.AnswerLimit)
	}
	return nil
}
