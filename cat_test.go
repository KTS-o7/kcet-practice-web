package main

import (
	"fmt"
	"io/fs"
	"testing"
)

func TestCATMock(t *testing.T) {
	corpus, err := fs.Sub(corpusFS, "corpus")
	if err != nil {
		t.Fatal(err)
	}
	a := newTestAPI(t, corpus)
	var d detailResult
	a.request(t, a.student, "POST", "/api/exams/cat/attempts?detail=1", `{"mode":"full"}`, 201, &d)
	if d.Attempt.Exam != "cat" || d.Attempt.Duration != 7200 || d.Attempt.MaxScore != 204 || len(d.Questions) != 68 || len(d.Review) != 0 {
		t.Fatalf("bad mock %+v", d.Attempt)
	}
	path := "/api/attempts/" + d.Attempt.ID
	seen := map[string]bool{}
	answered := 0
	for i, q := range d.Questions {
		id := q["id"].(string)
		subject := "varc"
		if i >= 24 {
			subject = "dilr"
		}
		if i >= 46 {
			subject = "qa"
		}
		// a typed question has no options: the student types a number
		typed := q["selection"] == "typed"
		options := len(q["options"].([]any))
		if seen[id] || q["subject"] != subject || (!typed && options != 4) || (typed && options != 0) {
			t.Fatalf("bad draw at %d: %s", i, id)
		}
		seen[id] = true
		for _, key := range []string{"explanation", "answer", "accepted", "accepted_text"} {
			if _, ok := q[key]; ok {
				t.Fatalf("%s leaks %s", id, key)
			}
		}
		if answered < 2 && !typed {
			correct := *a.exams.ByID["cat"].Questions[id].Answer
			a.request(t, a.student, "PUT", path+"/responses/"+id, fmt.Sprintf(`{"choices":[%d]}`, (correct+answered)%4), 200, nil)
			answered++
		}
	}
	if answered != 2 {
		t.Fatalf("the mock drew %d choice questions, want 2", answered)
	}
	var result detailResult
	a.request(t, a.student, "POST", path+"/submit?detail=1", "", 200, &result)
	if result.Attempt.Score == nil || *result.Attempt.Score != 2 || len(result.Review) != 68 {
		t.Fatalf("incorrect +3/-1/0: %+v", result.Attempt)
	}
	for id := range seen {
		if result.Review[id].Explanation == "" {
			t.Errorf("missing explanation %s", id)
		}
	}
}

// A typed question in a printed paper takes a typed answer: the number the key gives, and no
// penalty when it is wrong.
func TestCATTypedAnswerInAPaper(t *testing.T) {
	corpus, err := fs.Sub(corpusFS, "corpus")
	if err != nil {
		t.Fatal(err)
	}
	a := newTestAPI(t, corpus)
	exam := a.exams.ByID["cat"]
	var typed *Question
	for _, q := range exam.Questions {
		if q.Selection == "typed" && q.Subject == "qa" && q.Source.Year == 2025 && q.Source.Version == "Slot 1" {
			typed = q
			break
		}
	}
	if typed == nil {
		t.Fatal("the CAT 2025 Slot 1 paper has no typed question")
	}
	var d detailResult
	a.request(t, a.student, "POST", "/api/exams/cat/attempts?detail=1",
		`{"mode":"year","paper":"cat-2025-slot-1-qa","subject":"qa"}`, 201, &d)
	if d.Attempt.Paper != "cat-2025-slot-1-qa" {
		t.Fatalf("bad paper %q", d.Attempt.Paper)
	}
	path := "/api/attempts/" + d.Attempt.ID
	// the right number is marked correct
	a.request(t, a.student, "PUT", path+"/responses/"+typed.ID, `{"text":"`+typed.AcceptedText[0]+`"}`, 200, nil)
	var result detailResult
	a.request(t, a.student, "POST", path+"/submit?detail=1", "", 200, &result)
	item := result.Review[typed.ID]
	if !item.Correct {
		t.Errorf("the typed answer %q was not marked correct: %+v", typed.AcceptedText[0], item)
	}
	if item.Marks != 300 { // marks are hundredths
		t.Errorf("marks = %v, want 300", item.Marks)
	}

	// a wrong typed answer costs nothing: CAT takes no marks off
	var d2 detailResult
	a.request(t, a.student, "POST", "/api/exams/cat/attempts?detail=1",
		`{"mode":"year","paper":"cat-2025-slot-1-qa","subject":"qa"}`, 201, &d2)
	path2 := "/api/attempts/" + d2.Attempt.ID
	a.request(t, a.student, "PUT", path2+"/responses/"+typed.ID, `{"text":"1"}`, 200, nil)
	var result2 detailResult
	a.request(t, a.student, "POST", path2+"/submit?detail=1", "", 200, &result2)
	item2 := result2.Review[typed.ID]
	if item2.Correct {
		t.Errorf("the wrong typed answer was marked correct: %+v", item2)
	}
	if item2.Marks != 0 {
		t.Errorf("marks for a wrong typed answer = %v, want 0", item2.Marks)
	}
}
