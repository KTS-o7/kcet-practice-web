package main

import "encoding/json"

type Source struct {
	Type    string `json:"type"`
	Name    string `json:"name"`
	Year    int    `json:"year"`
	Version string `json:"version"`
	Number  int    `json:"number"`
	File    string `json:"file"`
	Page    int    `json:"page"`
	KeyFile string `json:"key_file"`
}

type Question struct {
	ID           string          `json:"id"`
	Subject      string          `json:"subject"`
	Chapter      string          `json:"chapter"`
	Source       Source          `json:"source"`
	Explanation  string          `json:"explanation,omitempty"`
	Stem         string          `json:"stem"`
	Options      []string        `json:"options"`
	Answer       *int            `json:"answer"`
	Accepted     []int           `json:"accepted"`
	AcceptedText []string        `json:"accepted_text,omitempty"` // typed questions only
	Images       []string        `json:"images"`
	Status       string          `json:"status"`
	InSyllabus   bool            `json:"in_syllabus"`
	Checks       json.RawMessage `json:"checks,omitempty"`
	Selection    string          `json:"selection,omitempty"`
	Scoring      *Scoring        `json:"scoring,omitempty"`
	Subsection   string          `json:"subsection,omitempty"`
	rule         QuestionRule
}

func (q *Question) UnmarshalJSON(b []byte) error {
	type raw Question
	q.InSyllabus = true
	return json.Unmarshal(b, (*raw)(q))
}

func (q *Question) IsCorrect(choice int) bool {
	for _, a := range q.Accepted {
		if a == choice {
			return true
		}
	}
	return false
}

type Chapter struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	Class      int    `json:"class"`
	InSyllabus bool   `json:"in_syllabus"`
}

// Paper is a real past paper, questions in original order.
type Paper struct {
	ID          string   `json:"id"`
	Subject     string   `json:"subject"`
	Year        int      `json:"year"`
	Name        string   `json:"name"`
	QuestionIDs []string `json:"-"`
	Count       int      `json:"count"`
}

// PublicQuestion is what the client sees during a test: no answer.
type PublicQuestion struct {
	QuestionRule
	ID          string   `json:"id"`
	Chapter     string   `json:"chapter"`
	ChapterName string   `json:"chapter_name"`
	Stem        string   `json:"stem"`
	Options     []string `json:"options"`
	Images      []string `json:"images"`
	SourceLabel string   `json:"source_label"`
}
