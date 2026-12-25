package main

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"fmt"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"testing/fstest"
	"time"
)

func TestEmbeddedCorpus(t *testing.T) {
	corpus, err := fs.Sub(corpusFS, "corpus")
	if err != nil {
		t.Fatal(err)
	}
	x, err := LoadExams(corpus)
	if err != nil {
		t.Fatal(err)
	}
	if x.ByID["kcet"] == nil || len(x.ByID["kcet"].Papers) == 0 {
		t.Fatal("missing KCET bank")
	}
}

// Exercise the wire format, including the auth layer. The two exams and their
// sections deliberately reuse chapter IDs and have different amounts of content.
func testCorpus(t *testing.T) fstest.MapFS {
	t.Helper()
	m := fstest.MapFS{}
	for _, exam := range []string{"alpha", "beta"} {
		writeProfile(t, m, exam, exam, "one", "two")
		for _, section := range []string{"one", "two"} {
			var qs []map[string]any
			n := 2
			if section == "two" {
				n = 1
			}
			if exam == "beta" && section == "two" {
				n = 0
			}
			for i := 1; i <= n; i++ {
				q := question(fmt.Sprintf("%s-%s-%d", exam, section, i), section)
				q["accepted"] = []int{0, 2}
				q["source"] = map[string]any{"type": "pyq", "name": exam, "year": 2024, "number": i}
				qs = append(qs, q)
			}
			writeQuestions(t, m, exam, section, qs...)
		}
	}
	return m
}

type testAPI struct {
	*App
	handler        http.Handler
	student, admin *http.Cookie
}

func newTestAPI(t *testing.T, corpus fstest.MapFS) *testAPI {
	t.Helper()
	exams, err := LoadExams(corpus)
	if err != nil {
		t.Fatal(err)
	}
	store, err := OpenStore(filepath.Join(t.TempDir(), "attempts.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.db.Close() })
	app := &App{exams: exams, store: store, auth: &Auth{secret: []byte("test")}, admins: map[int64]bool{2: true}}
	mux := http.NewServeMux()
	app.routes(mux)
	cookie := func(name string) *http.Cookie {
		id, err := store.CreateUser(name, "", "", false)
		if err != nil {
			t.Fatal(err)
		}
		w := httptest.NewRecorder()
		app.auth.issue(w, User{ID: id, Name: name})
		return w.Result().Cookies()[0]
	}
	return &testAPI{app, mux, cookie("student"), cookie("admin")}
}

func (api *testAPI) request(t *testing.T, user *http.Cookie, method, url, body string, status int, out any) {
	t.Helper()
	r := httptest.NewRequest(method, url, strings.NewReader(body))
	if user != nil {
		r.AddCookie(user)
	}
	w := httptest.NewRecorder()
	api.handler.ServeHTTP(w, r)
	if w.Code != status {
		t.Fatalf("%s %s got %d, want %d: %s", method, url, w.Code, status, w.Body)
	}
	if out != nil {
		if err := json.Unmarshal(w.Body.Bytes(), out); err != nil {
			t.Fatalf("%s %s: %v", method, url, err)
		}
	}
}

type attemptResult struct {
	ID, Exam, Subject, Paper string
	Chapters                 []string
	Duration                 int  `json:"duration_s"`
	IncludeOOS               bool `json:"include_oos"`
	Total, Answered          int
	Score                    *float64
	MaxScore                 float64 `json:"max_score"`
	Submitted                *int64  `json:"submitted_at"`
}

type detailResult struct {
	Attempt       attemptResult
	Questions     []map[string]any
	Responses     []Response
	Review        map[string]reviewItem
	Now, Deadline int64
}

func TestAttemptDetailAndAuthorization(t *testing.T) {
	api := newTestAPI(t, testCorpus(t))
	var catalog []map[string]string
	api.request(t, nil, "GET", "/api/exams", "", 200, &catalog)
	if len(catalog) != 2 || len(catalog[0]) != 3 || catalog[0]["id"] != "alpha" {
		t.Fatalf("unexpected public catalog %v", catalog)
	}
	api.request(t, nil, "GET", "/api/exams/alpha/meta", "", 401, nil)
	api.request(t, api.student, "GET", "/api/admin/overview", "", 404, nil)
	var d detailResult
	api.request(t, api.student, "POST", "/api/exams/alpha/attempts?detail=1", `{"mode":"year","paper":"alpha-2024-one","practice":true}`, 201, &d)
	if d.Attempt.ID == "" || d.Attempt.Paper != "alpha-2024-one" || len(d.Questions) != 2 || d.Now == 0 || d.Deadline != 0 || d.Attempt.Score != nil || d.Review == nil || len(d.Review) > 0 {
		t.Fatalf("unexpected initial detail %+v", d)
	}
	for _, q := range d.Questions {
		for _, key := range []string{"answer", "accepted"} {
			if _, ok := q[key]; ok {
				t.Fatalf("question exposes %s", key)
			}
		}
	}
	path := "/api/attempts/" + d.Attempt.ID
	api.request(t, nil, "GET", path, "", 401, nil)
	api.request(t, api.admin, "GET", path, "", 404, nil)
	api.request(t, api.admin, "POST", path+"/submit?detail=1", "", 404, nil)
	api.request(t, api.student, "POST", path+"/reveal/beta-one-1", `{"choice":0}`, 404, nil)
	api.request(t, api.student, "PUT", path+"/responses/alpha-one-1", `{"choice":1,"time_ms":400,"marked":true}`, 200, nil)
	for _, choice := range []int{2, 1} {
		var result struct {
			Choice  *int
			Correct bool
		}
		api.request(t, api.student, "POST", path+"/reveal/alpha-one-1", fmt.Sprintf(`{"choice":%d}`, choice), 200, &result)
		if result.Choice == nil || *result.Choice != 2 || !result.Correct {
			t.Fatalf("reveal did not lock the alternate answer: %+v", result)
		}
	}
	api.request(t, api.student, "PUT", path+"/responses/alpha-one-1", `{"choice":3,"time_ms":350,"marked":true}`, 200, nil)
	var resumed detailResult
	api.request(t, api.student, "GET", path, "", 200, &resumed)
	if len(resumed.Review) != 1 || !resumed.Review["alpha-one-1"].Correct || len(resumed.Responses) != 1 || *resumed.Responses[0].Choice != 2 || resumed.Responses[0].TimeMS != 400 || !resumed.Responses[0].Marked {
		t.Fatalf("bad resumed detail %+v", resumed)
	}
	var submitted, retry detailResult
	api.request(t, api.student, "POST", path+"/submit?detail=1", "", 200, &submitted)
	if len(submitted.Review) != 2 || submitted.Attempt.Submitted == nil || submitted.Attempt.Score == nil || *submitted.Attempt.Score != 1 {
		t.Fatalf("bad submitted detail %+v", submitted)
	}
	api.request(t, api.student, "PUT", path+"/responses/alpha-one-2", `{"choice":0}`, 409, nil)
	api.request(t, api.student, "POST", path+"/reveal/alpha-one-2", `{"choice":0}`, 409, nil)
	api.request(t, api.student, "POST", path+"/submit?detail=1", "", 200, &retry)
	submitted.Now = retry.Now
	if !reflect.DeepEqual(submitted, retry) {
		t.Fatalf("retry altered result: %+v", retry)
	}
}

func TestAttemptExpiryAndStats(t *testing.T) {
	api := newTestAPI(t, testCorpus(t))
	var created map[string]string
	api.request(t, api.student, "POST", "/api/exams/alpha/attempts", `{"mode":"full"}`, 201, &created)
	if len(created) != 1 || created["id"] == "" {
		t.Fatalf("legacy create shape: %v", created)
	}
	id := created["id"]
	path := "/api/attempts/" + id
	api.request(t, api.student, "PUT", path+"/responses/alpha-one-1", `{"choice":1,"time_ms":420}`, 200, nil)
	api.request(t, api.student, "PUT", path+"/responses/alpha-two-1", `{"choice":null,"time_ms":88}`, 200, nil)
	deadline := time.Now().Unix() - 20
	if _, err := api.store.db.Exec("UPDATE attempts SET started_at=?-duration_s WHERE id=?", deadline, id); err != nil {
		t.Fatal(err)
	}
	a, err := api.store.GetAttempt(id, 1)
	if err != nil {
		t.Fatal(err)
	}
	if a.Expired(deadline+10) || !a.Expired(deadline+11) {
		t.Fatal("wrong grace period")
	}
	type counts struct {
		Subject, Chapter           string
		Correct, Answered, Skipped int
		Time                       int `json:"time_ms"`
	}
	var stats struct {
		Subjects map[string]counts
		Chapters []counts
		Attempts []attemptResult
	}
	api.request(t, api.student, "GET", "/api/exams/alpha/stats", "", 200, &stats)
	if len(stats.Attempts) != 1 || len(stats.Chapters) != 2 || stats.Subjects["one"].Answered != 1 || stats.Subjects["one"].Skipped != 1 || stats.Subjects["one"].Time != 420 || stats.Subjects["two"].Skipped != 1 || stats.Subjects["two"].Time != 88 {
		t.Fatalf("stats lost full test or skips: %+v", stats)
	}
	for _, ch := range stats.Chapters {
		if ch.Skipped != 1 || ch.Chapter != "a-chapter" {
			t.Errorf("incorrect skip group %+v", ch)
		}
	}
	api.request(t, api.student, "PUT", path+"/responses/alpha-one-1", `{"choice":0}`, 409, nil)
	var result attemptResult
	api.request(t, api.student, "POST", path+"/submit", "", 200, &result)
	if result.ID != id || result.Submitted == nil || *result.Submitted != deadline || result.Score == nil || *result.Score != 0 {
		t.Fatalf("legacy submit shape or deadline: %+v", result)
	}
	var other struct {
		Tests []attemptResult
		Stats struct{ Chapters []counts }
	}
	api.request(t, api.admin, "GET", "/api/admin/students/1?exam=beta", "", 200, &other)
	if len(other.Tests) != 0 || len(other.Stats.Chapters) != 0 {
		t.Fatalf("exam history leaked between exams %+v", other)
	}
}

func TestOldDatabase(t *testing.T) {
	file := filepath.Join(t.TempDir(), "v7.db")
	db, err := sql.Open("sqlite", file)
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.Exec(schema + `
    ALTER TABLE attempts ADD COLUMN exam TEXT NOT NULL DEFAULT 'kcet';
    INSERT INTO users VALUES (1,'existing',1);
    INSERT INTO attempts VALUES ('old',1,'one','quick',0,'test','["q1","q2"]',120,1,2,1,2,'kcet');`)
	if err != nil {
		t.Fatal(err)
	}
	if err = db.Close(); err != nil {
		t.Fatal(err)
	}
	store, err := OpenStore(file)
	if err != nil {
		t.Fatal(err)
	}
	defer store.db.Close()
	a, err := store.GetAttempt("old", 1)
	if err != nil {
		t.Fatal(err)
	}
	b, err := json.Marshal(a)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(b, []byte(`"score":1`)) || !bytes.Contains(b, []byte(`"max_score":2`)) || !bytes.Contains(b, []byte(`"scoring":{"correct":1,"wrong":0`)) {
		t.Fatalf("old score changed: %s", b)
	}
}

// A limited multiple-answer subsection, followed by a single-answer subsection
// with a verified question override, and an uneven second section.
func advancedCorpus(t *testing.T) fstest.MapFS {
	t.Helper()
	m := testCorpus(t)
	m["alpha/exam.json"].Data = []byte(`{
    "id":"alpha","name":"Alpha","full_label":"All Alpha",
    "scoring":{"correct":4,"wrong":-1}, "timing":"section",
    "sections":[
      {"id":"one","name":"First","short_name":"I","color":"blue",
       "subsections":[
         {"id":"multi","name":"Pick any one","questions":2,"answer_limit":1,
           "selection":"multiple","scoring":{"correct":3.5,"wrong":-0.25,"partial":0.4}},
         {"id":"single","name":"Required","questions":1}]},
      {"id":"two","name":"Second","short_name":"II","color":"teal","paper":{"questions":4,"duration_s":2}}
    ],
    "paper":{"questions":3,"duration_s":100},
    "quick":{"seconds_per_question":7,"counts":[1,2],"default_count":1,"max_count":5},
    "past_paper_source_type":"pyq"
  }`)
	first := question("multi-a", "one")
	first["options"] = []string{"A", "B", "C", "D", "E"}
	first["accepted"] = []int{4, 0, 1}
	first["subsection"] = "multi"
	delete(first, "answer")
	first["source"] = map[string]any{"type": "pyq", "year": 2024, "number": 1, "name": "Alpha"}
	second := question("multi-b", "one")
	second["subsection"] = "multi"
	second["accepted"] = []int{0, 1}
	second["scoring"] = map[string]any{"correct": 5.25, "wrong": -0.33}
	third := question("single", "one")
	third["subsection"] = "single"
	third["options"] = []string{"Y", "N"}
	writeQuestions(t, m, "alpha", "one", first, second, third)
	return m
}

func TestAttemptModes(t *testing.T) {
	api := newTestAPI(t, advancedCorpus(t))
	for _, tc := range []struct {
		input               string
		status, n, duration int
		maxScore            float64
	}{
		{`{"mode":"mock","subject":"one"}`, 201, 3, 100, 9.25},
		{`{"mode":"mock","subject":"two","practice":true}`, 201, 1, 0, 4},
		{`{"mode":"full"}`, 201, 4, 102, 13.25},
		{`{"mode":"quick","subject":"one","count":5}`, 201, 3, 21, 12.75},
		{`{"mode":"chapter","subject":"one","chapters":["a-chapter"],"count":5,"include_oos":true}`, 201, 3, 0, 12.75},
		{`{"mode":"year","paper":"alpha-2024-one"}`, 201, 1, 33, 3.5},
		{`{"mode":"year","paper":"alpha-2024-two"}`, 201, 1, 1, 4},
		{`{"mode":"year","subject":"two","paper":"alpha-2024-one"}`, 400, 0, 0, 0},
		{`{"mode":"year","paper":"beta-2024-one"}`, 404, 0, 0, 0},
		{`{"mode":"mock","subject":"unknown"}`, 400, 0, 0, 0},
		{`{"mode":"chapter","subject":"one"}`, 400, 0, 0, 0},
	} {
		t.Run(tc.input, func(t *testing.T) {
			var d detailResult
			api.request(t, api.student, "POST", "/api/exams/alpha/attempts?detail=1", tc.input, tc.status, &d)
			if tc.status != 201 {
				return
			}
			if d.Attempt.Total != tc.n || len(d.Questions) != tc.n || d.Attempt.Duration != tc.duration || d.Attempt.MaxScore != tc.maxScore {
				t.Fatalf("incorrect draw %+v", d)
			}
			seen := map[string]bool{}
			for _, q := range d.Questions {
				id := q["id"].(string)
				if seen[id] {
					t.Fatalf("duplicate id %s", id)
				}
				seen[id] = true
			}
			if strings.Contains(tc.input, `"chapter"`) && (!d.Attempt.IncludeOOS || strings.Join(d.Attempt.Chapters, ",") != "a-chapter") {
				t.Fatalf("settings lost: %+v", d)
			}
		})
	}
	api.request(t, api.student, "POST", "/api/exams/beta/attempts", `{"mode":"mock","subject":"two"}`, 409, nil)
}

func TestAttemptPartialAndLimits(t *testing.T) {
	api := newTestAPI(t, advancedCorpus(t))
	var d detailResult
	api.request(t, api.student, "POST", "/api/exams/alpha/attempts?detail=1", `{"mode":"full","practice":true}`, 201, &d)
	if d.Attempt.ID == "" || d.Attempt.Duration != 0 || d.Questions[0]["selection"] != "multiple" || d.Questions[0]["answer_limit"] != 1.0 || d.Questions[0]["subsection_name"] != "Pick any one" {
		t.Fatalf("invalid attempt %+v", d)
	}
	path := "/api/attempts/" + d.Attempt.ID
	api.request(t, api.student, "PUT", path+"/responses/single", `{"choices":[0,1]}`, 400, nil)
	api.request(t, api.student, "PUT", path+"/responses/single", `{"choice":2}`, 400, nil)
	api.request(t, api.student, "PUT", path+"/responses/multi-a", `{"choices":[1,1]}`, 400, nil)
	api.request(t, api.student, "PUT", path+"/responses/multi-a", `{"choices":[0,4,1]}`, 200, nil)
	api.request(t, api.student, "POST", path+"/reveal/multi-b", `{"choices":[0]}`, 422, nil)
	api.request(t, api.student, "PUT", path+"/responses/multi-a", `{"choices":[]}`, 200, nil)
	api.request(t, api.student, "PUT", path+"/responses/multi-b", `{"choices":[0]}`, 200, nil)
	api.request(t, api.student, "PUT", path+"/responses/multi-a", `{"choice":0}`, 422, nil)
	api.request(t, api.student, "PUT", path+"/responses/multi-b", `{"choice":null}`, 200, nil)
	for _, body := range []string{`{"choices":[4,1]}`, `{"choices":[0,4,1]}`} {
		var r struct {
			Marks   float64
			Correct bool
			Choices []int
		}
		api.request(t, api.student, "POST", path+"/reveal/multi-a", body, 200, &r)
		if r.Correct || r.Marks != 0.8 || len(r.Choices) != 2 {
			t.Fatalf("incorrect partial/lock %+v", r)
		}
	}
	api.request(t, api.student, "PUT", path+"/responses/single", `{"choice":1}`, 200, nil)
	// Reload under a changed profile. No settings or scores should be re-derived.
	m := advancedCorpus(t)
	m["alpha/exam.json"].Data = bytes.ReplaceAll(m["alpha/exam.json"].Data, []byte(`"wrong":-1`), []byte(`"wrong":-2`))
	x, err := LoadExams(m)
	if err != nil {
		t.Fatal(err)
	}
	api.exams = x
	var result attemptResult
	api.request(t, api.student, "POST", path+"/submit", "", 200, &result)
	if result.Score == nil || *result.Score != -0.2 || result.Answered != 2 || result.MaxScore != 13.25 {
		t.Fatalf("incorrect submitted score %+v", result)
	}
	var count int
	if err := api.store.db.QueryRow("SELECT score FROM attempts WHERE id=?", d.Attempt.ID).Scan(&count); err != nil || count != 0 {
		t.Fatalf("rollback count %d (%v)", count, err)
	}
	var stats struct {
		Attempts []struct {
			Sections map[string]attemptResult `json:"section_scores"`
		}
		Subjects map[string]struct{ Answered, Correct, Skipped int }
	}
	api.request(t, api.student, "GET", "/api/exams/alpha/stats", "", 200, &stats)
	s := stats.Subjects["one"]
	if s.Answered != 2 || s.Correct != 0 || s.Skipped != 1 || len(stats.Attempts) != 1 || stats.Attempts[0].Sections["one"].MaxScore != 9.25 || stats.Attempts[0].Sections["two"].Total != 1 {
		t.Fatalf("incorrect section stats %+v", stats)
	}
	var admin struct {
		Students []struct {
			ID           int
			Score, Total float64
		}
	}
	api.request(t, api.admin, "GET", "/api/admin/overview", "", 200, &admin)
	for _, student := range admin.Students {
		if student.ID == 1 && (student.Score != -0.2 || student.Total != 13.25) {
			t.Fatalf("wrong aggregate %+v", student)
		}
	}
}
