package main

import (
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
	"testing/fstest"
)

func TestPagePreloads(t *testing.T) {
	const id = "0123456789abcdef01"
	exams := []map[string]string{{"id": "kcet"}, {"id": "demo"}}
	dist := fstest.MapFS{"index.html": {Data: []byte("shell")}}
	for _, tc := range []struct {
		path  string
		count int
		guest bool
		want  []string
	}{
		{"/", 1, true, nil},
		{"/results/" + id, 1, true, nil},
		{"/", 1, false, []string{"/api/me", "/api/exams/kcet/meta", "/api/exams/kcet/stats", "/api/exams/kcet/attempts"}},
		{"/", 2, false, nil},
		{"/?exam=unknown", 1, false, nil},
		{"/login", 1, false, nil},
		{"/results/bad", 1, false, nil},
		{"/results/" + id, 1, false, []string{"/api/me", "/api/attempts/" + id, "/api/exams/kcet/meta"}},
		{"/results/" + id + "?exam=demo", 2, false, []string{"/api/me", "/api/attempts/" + id}},
	} {
		req := httptest.NewRequest("GET", tc.path, nil)
		if !tc.guest {
			req.AddCookie(&http.Cookie{Name: cookieName, Value: "hint"})
		}
		rec := httptest.NewRecorder()
		spa(dist, exams[:tc.count]).ServeHTTP(rec, req)
		var want []string
		for _, endpoint := range tc.want {
			want = append(want, "<"+endpoint+">; rel=preload; as=fetch; crossorigin=anonymous")
		}
		if got := rec.Header().Values("Link"); !slices.Equal(got, want) || rec.Header().Get("Cache-Control") != "private, no-store" {
			t.Errorf("%+v got headers %v", tc, rec.Header())
		}
	}
}
