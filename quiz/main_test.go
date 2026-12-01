package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

func fixture(t *testing.T) *site {
	t.Helper()
	s := &site{state: t.TempDir(), salt: []byte("test-only-salt-value"), items: map[string]Item{}, tokens: map[string]time.Time{}, limits: map[string]limit{}}
	s.passwordKey = key("test-only", s.salt)
	for _, kind := range []string{"single", "multi"} {
		n, prefix, size, correct := 450, "s", 4, "B"
		if kind == "multi" {
			n, prefix, size, correct = 50, "m", 5, "AE"
		}
		for i := 1; i <= n; i++ {
			id := prefix + strconv.Itoa(i)
			s.items[id] = Item{ID: id, Kind: kind, Number: i, Options: make([]string, size), Answer: correct, Note: "hidden explanation"}
			if kind == "single" {
				s.single = append(s.single, id)
			} else {
				s.multi = append(s.multi, id)
			}
		}
	}
	return s
}
func call(h http.Handler, method, path, auth string, body any) *httptest.ResponseRecorder {
	b, _ := json.Marshal(body)
	r := httptest.NewRequest(method, path, bytes.NewReader(b))
	r.Header.Set("Content-Type", "application/json")
	if auth != "" {
		r.Header.Set("Authorization", "Bearer "+auth)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}
func TestGateSamplingAndFirstAnswer(t *testing.T) {
	s := fixture(t)
	h := s.handler()
	if w := call(h, "POST", "/api/exams", "", nil); w.Code != 401 {
		t.Fatal(w.Code)
	}
	if w := call(h, "POST", "/api/login", "", obj{"password": "wrong"}); w.Code != 401 {
		t.Fatal(w.Code)
	}
	var login struct{ Token string }
	w := call(h, "POST", "/api/login", "", obj{"password": "test-only"})
	json.Unmarshal(w.Body.Bytes(), &login)
	if !validID(login.Token) {
		t.Fatal("invalid login")
	}
	w = call(h, "POST", "/api/exams", login.Token, nil)
	var summary struct {
		ID            string
		Single, Multi int
	}
	json.Unmarshal(w.Body.Bytes(), &summary)
	if w.Code != 201 || summary.Single != 81 || summary.Multi != 9 {
		t.Fatalf("creation %d, %+v", w.Code, summary)
	}
	ex, _ := s.load(summary.ID)
	unique := map[string]bool{}
	for _, v := range ex.Items {
		unique[v] = true
	}
	if len(unique) != 90 {
		t.Fatal("duplicate question")
	}
	path := "/api/exams/" + summary.ID
	if w := call(h, "POST", path+"/finish", login.Token, nil); w.Code != 409 {
		t.Fatal(w.Code)
	}
	for _, ep := range []string{path, path + "/items/1"} {
		if w := call(h, "GET", ep, "", nil); w.Code != 401 {
			t.Fatal(ep, w.Code)
		}
	}
	if w := call(h, "GET", path+"/items/1/image/note", login.Token, nil); w.Code != 404 {
		t.Fatal(w.Code)
	}
	if w := call(h, "GET", path+"/items/1", login.Token, nil); strings.Contains(w.Body.String(), "answer") || strings.Contains(w.Body.String(), "hidden explanation") {
		t.Fatal("unsubmitted answer leaked")
	}
	firstWrong := -1
	for i, id := range ex.Items {
		correct := s.items[id].Answer
		choice := correct
		if s.items[id].Kind == "multi" && firstWrong < 0 {
			choice = "A"
			firstWrong = i
		}
		ep := path + "/items/" + strconv.Itoa(i+1)
		w := call(h, "POST", ep, login.Token, obj{"choice": choice})
		if w.Code != 200 || !strings.Contains(w.Body.String(), "feedback") {
			t.Fatal(ep, w.Code)
		}
		if i == firstWrong {
			var wg sync.WaitGroup
			for range 3 {
				wg.Add(1)
				go func() {
					defer wg.Done()
					w := call(h, "POST", ep, login.Token, obj{"choice": correct})
					if !strings.Contains(w.Body.String(), `"pick":"A"`) {
						t.Error("first answer changed")
					}
				}()
			}
			wg.Wait()
		}
	}
	w = call(h, "POST", path+"/finish", login.Token, nil)
	var result struct {
		Score                   float64
		Closed                  bool
		SingleRight, MultiRight int
	}
	json.Unmarshal(w.Body.Bytes(), &result)
	if !result.Closed || result.Score != 98 || result.SingleRight != 81 || result.MultiRight != 8 {
		t.Fatalf("result %+v", result)
	}
	w = call(h, "POST", path+"/retry", login.Token, nil)
	var retry struct {
		ID    string
		Marks []string
	}
	json.Unmarshal(w.Body.Bytes(), &retry)
	if w.Code != 201 || retry.ID == summary.ID || len(retry.Marks) != 1 {
		t.Fatal("retry did not isolate mistake")
	}
	w = call(h, "POST", "/api/logout", login.Token, nil)
	if w.Code != 204 || call(h, "GET", path, login.Token, nil).Code != 401 {
		t.Fatal("logout")
	}
}
func TestAllCorrectAndAllWrong(t *testing.T) {
	s := fixture(t)
	ids := append(append([]string{}, s.single[:81]...), s.multi[:9]...)
	ex := Exam{Items: ids, Picks: make([]string, 90), Closed: true}
	for i, id := range ids {
		ex.Picks[i] = s.items[id].Answer
	}
	if s.summary(ex)["score"] != 100.0 {
		t.Fatal("full score")
	}
	for i := range ids {
		ex.Picks[i] = "D"
	}
	if s.summary(ex)["score"] != 0.0 {
		t.Fatal("zero score")
	}
}
