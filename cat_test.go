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
	for i, q := range d.Questions {
		id := q["id"].(string)
		subject := "varc"
		if i >= 24 {
			subject = "dilr"
		}
		if i >= 46 {
			subject = "qa"
		}
		if seen[id] || q["subject"] != subject || len(q["options"].([]any)) != 4 {
			t.Fatalf("bad draw at %d: %s", i, id)
		}
		seen[id] = true
		for _, key := range []string{"explanation", "answer", "accepted"} {
			if _, ok := q[key]; ok {
				t.Fatalf("%s leaks %s", id, key)
			}
		}
		if i < 2 {
			correct := *a.exams.ByID["cat"].Questions[id].Answer
			a.request(t, a.student, "PUT", path+"/responses/"+id, fmt.Sprintf(`{"choices":[%d]}`, (correct+i)%4), 200, nil)
		}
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
