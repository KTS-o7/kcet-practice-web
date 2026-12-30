package main

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"testing/fstest"
)

// The fixtures build a corpus the way the real one is laid out: one folder per exam, each with
// exam.json and questions/<section>/<file>.json. They write plain JSON, so the tests check the
// file format rather than the structs behind it.

func writeProfile(t *testing.T, m fstest.MapFS, dir, id string, sections ...string) {
	t.Helper()
	secs := []map[string]string{}
	for _, s := range sections {
		secs = append(secs, map[string]string{"id": s, "name": "Section " + s, "short_name": s, "color": "amber"})
	}
	b, err := json.Marshal(map[string]any{
		"id": id, "name": strings.ToUpper(id), "full_label": "Full " + strings.ToUpper(id),
		"sections":               secs,
		"paper":                  map[string]int{"questions": 2, "duration_s": 120},
		"quick":                  map[string]any{"seconds_per_question": 60, "counts": []int{1, 2}, "default_count": 1, "max_count": 5},
		"past_paper_source_type": "pyq",
	})
	if err != nil {
		t.Fatal(err)
	}
	m[dir+"/exam.json"] = &fstest.MapFile{Data: b}
}

func writeQuestions(t *testing.T, m fstest.MapFS, dir, section string, qs ...map[string]any) {
	t.Helper()
	b, err := json.Marshal(qs)
	if err != nil {
		t.Fatal(err)
	}
	m[dir+"/questions/"+section+"/questions.json"] = &fstest.MapFile{Data: b}
}

func question(id, subject string) map[string]any {
	return map[string]any{
		"id": id, "subject": subject, "chapter": "a-chapter", "stem": "?",
		"options": []string{"a", "b", "c", "d"}, "answer": 0, "status": "verified", "in_syllabus": true,
	}
}

func TestLoadExamsTwoExams(t *testing.T) {
	fsys := fstest.MapFS{}
	writeProfile(t, fsys, "beta", "beta", "two")
	writeQuestions(t, fsys, "beta", "two", question("b-1", "two"))
	writeProfile(t, fsys, "alpha", "alpha", "one")
	writeQuestions(t, fsys, "alpha", "one", question("a-1", "one"))

	x, err := LoadExams(fsys)
	if err != nil {
		t.Fatalf("LoadExams: %v", err)
	}
	got := []string{}
	for _, e := range x.List {
		got = append(got, e.Profile.ID)
	}
	if strings.Join(got, ",") != "alpha,beta" {
		t.Errorf("List = %v, want alpha then beta", got)
	}
	if x.ByID["alpha"] != x.List[0] || x.ByID["beta"] != x.List[1] {
		t.Errorf("ByID does not hold the exams of List")
	}
	for _, id := range []string{"a-1", "b-1"} {
		if x.Questions[id] == nil {
			t.Errorf("Questions[%q] is missing", id)
		}
	}
	if got := x.ByID["alpha"].BySection["one"]; len(got) != 1 || got[0].ID != "a-1" {
		t.Errorf("alpha BySection[one] = %v, want a-1", got)
	}
	if got := x.ByID["beta"].BySection["two"]; len(got) != 1 || got[0].ID != "b-1" {
		t.Errorf("beta BySection[two] = %v, want b-1", got)
	}
}

func TestLoadExamsRejectsBadProfile(t *testing.T) {
	for _, tc := range []struct {
		name, dir, id string
		sections      []string
	}{
		{"id differs from the folder name", "alpha", "beta", []string{"one"}},
		{"section id is all", "alpha", "alpha", []string{"all"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fsys := fstest.MapFS{}
			writeProfile(t, fsys, tc.dir, tc.id, tc.sections...)
			writeQuestions(t, fsys, tc.dir, tc.sections[0], question("q-1", tc.sections[0]))
			if _, err := LoadExams(fsys); err == nil {
				t.Fatal("LoadExams accepted a profile it must reject")
			}
		})
	}
}

func TestLoadExamsRejectsOrphanQuestionsFolder(t *testing.T) {
	fsys := fstest.MapFS{}
	writeProfile(t, fsys, "alpha", "alpha", "one")
	writeQuestions(t, fsys, "alpha", "one", question("a-1", "one"))
	// The question's subject is a section, so only the folder is wrong.
	writeQuestions(t, fsys, "alpha", "ghost", question("g-1", "one"))
	if _, err := LoadExams(fsys); err == nil {
		t.Fatal("LoadExams accepted a questions folder with no section")
	}
}

func TestLoadExamsRejectsDuplicateQuestionID(t *testing.T) {
	fsys := fstest.MapFS{}
	writeProfile(t, fsys, "alpha", "alpha", "one")
	writeQuestions(t, fsys, "alpha", "one", question("same", "one"))
	writeProfile(t, fsys, "beta", "beta", "two")
	writeQuestions(t, fsys, "beta", "two", question("same", "two"))
	_, err := LoadExams(fsys)
	if err == nil {
		t.Fatal("LoadExams accepted a question id used by two exams")
	}
	for _, file := range []string{"alpha/questions/one/questions.json", "beta/questions/two/questions.json"} {
		if !strings.Contains(err.Error(), file) {
			t.Errorf("error %q does not name %s", err, file)
		}
	}
}

func TestLoadExamsRejectsUnknownSectionOnQuestion(t *testing.T) {
	fsys := fstest.MapFS{}
	writeProfile(t, fsys, "alpha", "alpha", "one")
	writeQuestions(t, fsys, "alpha", "one", question("a-1", "two"))
	if _, err := LoadExams(fsys); err == nil {
		t.Fatal("LoadExams accepted a question whose subject is not a section")
	}
}

func TestRejectInvalidResource(t *testing.T) {
	for _, r := range []Resource{{"Paper", "http://example.org"}, {"Paper", "https://student@example.org"}, {"", "https://example.org"}, {"Paper", "javascript:alert(1)"}} {
		m := testCorpus(t)
		f := m["alpha/exam.json"]
		var p map[string]any
		if err := json.Unmarshal(f.Data, &p); err != nil {
			t.Fatal(err)
		}
		p["resources"] = []Resource{r}
		b, err := json.Marshal(p)
		if err != nil {
			t.Fatal(err)
		}
		f.Data = b
		if _, err := LoadExams(m); err == nil || !strings.Contains(err.Error(), "resources need") {
			t.Fatalf("bad resource %+v: %v", r, err)
		}
	}
}

// A year paper is titled after the exam and the year; paper_label adds the exam's own wording
// for it, such as "Slot 1 (MCQs only)".
func TestPaperNameUsesPaperLabel(t *testing.T) {
	m := testCorpus(t)
	f := m["alpha/exam.json"]
	var p map[string]any
	if err := json.Unmarshal(f.Data, &p); err != nil {
		t.Fatal(err)
	}
	p["paper_label"] = "Slot 1 (MCQs only)"
	b, err := json.Marshal(p)
	if err != nil {
		t.Fatal(err)
	}
	f.Data = b
	q := map[string]any{
		"id": "a-pq-1", "subject": "one", "chapter": "a-chapter", "stem": "?",
		"options": []string{"a", "b", "c", "d"}, "answer": 0, "status": "verified", "in_syllabus": true,
		"source": map[string]any{"type": "pyq", "name": "A paper", "year": 2025, "number": 1},
	}
	qb, err := json.Marshal([]map[string]any{q})
	if err != nil {
		t.Fatal(err)
	}
	m["alpha/questions/one/questions.json"] = &fstest.MapFile{Data: qb}

	x, err := LoadExams(m)
	if err != nil {
		t.Fatalf("LoadExams: %v", err)
	}
	e := x.ByID["alpha"]
	var found *Paper
	for i := range e.Papers {
		if e.Papers[i].Year == 2025 {
			found = &e.Papers[i]
		}
	}
	if found == nil {
		t.Fatalf("Papers = %v, want a 2025 paper", e.Papers)
	}
	if got, want := found.Name, "ALPHA 2025 Slot 1 (MCQs only)"; got != want {
		t.Errorf("paper name = %q, want %q", got, want)
	}
}

// An exam that keeps one paper per version (a slot) gets one paper per version, each with its
// own id and its own title.
func TestPaperByVersionSplitsPapers(t *testing.T) {
	m := testCorpus(t)
	f := m["alpha/exam.json"]
	var p map[string]any
	if err := json.Unmarshal(f.Data, &p); err != nil {
		t.Fatal(err)
	}
	p["paper_by_version"] = true
	p["paper_label"] = "(MCQs only)"
	b, err := json.Marshal(p)
	if err != nil {
		t.Fatal(err)
	}
	f.Data = b
	var qs []map[string]any
	for i, v := range []string{"Slot 1", "Slot 2"} {
		qs = append(qs, map[string]any{
			"id": fmt.Sprintf("a-slot-%d", i), "subject": "one", "chapter": "a-chapter", "stem": "?",
			"options": []string{"a", "b", "c", "d"}, "answer": 0, "status": "verified", "in_syllabus": true,
			"source": map[string]any{"type": "pyq", "name": "A paper", "year": 2025, "version": v, "number": 1},
		})
	}
	qb, err := json.Marshal(qs)
	if err != nil {
		t.Fatal(err)
	}
	m["alpha/questions/one/questions.json"] = &fstest.MapFile{Data: qb}

	x, err := LoadExams(m)
	if err != nil {
		t.Fatalf("LoadExams: %v", err)
	}
	e := x.ByID["alpha"]
	got := map[string]string{}
	for _, p := range e.Papers {
		if p.Year == 2025 {
			got[p.ID] = p.Name
		}
	}
	want := map[string]string{
		"alpha-2025-slot-1-one": "ALPHA 2025 Slot 1 (MCQs only)",
		"alpha-2025-slot-2-one": "ALPHA 2025 Slot 2 (MCQs only)",
	}
	if len(got) != len(want) {
		t.Fatalf("2025 papers = %v, want %v", got, want)
	}
	for id, name := range want {
		if got[id] != name {
			t.Errorf("paper %q = %q, want %q", id, got[id], name)
		}
	}
}
