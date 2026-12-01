package main

import (
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"math"
	mathrand "math/rand/v2"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

//go:embed web/*
var web embed.FS

type Item struct {
	ID      string   `json:"id"`
	Kind    string   `json:"kind"`
	Number  int      `json:"number"`
	Page    int      `json:"page"`
	EndPage int      `json:"endPage"`
	Subject string   `json:"subject"`
	Stem    string   `json:"stem"`
	Options []string `json:"options"`

	Answer string `json:"answer"`
	Note   string `json:"note"`
}
type Exam struct {
	ID     string   `json:"id"`
	Mode   string   `json:"mode"`
	Items  []string `json:"items"`
	Picks  []string `json:"picks"`
	Closed bool     `json:"closed"`
}
type limit struct {
	failures int
	until    time.Time
}
type site struct {
	state             string
	salt, passwordKey []byte
	items             map[string]Item
	single, multi     []string
	// Serialize exam updates through the atomic file replacement, including duplicate submissions.
	exams  sync.Mutex
	auth   sync.Mutex
	tokens map[string]time.Time
	limits map[string]limit
}
type obj = map[string]any

func token() string {
	var b [24]byte
	rand.Read(b[:])
	return hex.EncodeToString(b[:])
}
func validID(id string) bool {
	if len(id) != 48 {
		return false
	}
	_, err := hex.DecodeString(id)
	return err == nil
}
func key(password string, salt []byte) []byte {
	k, err := pbkdf2.Key(sha256.New, password, salt, 210000, 32)
	if err != nil {
		panic(err)
	}
	return k
}
func choices(s string, n int) bool {
	if s == "" || len(s) > n {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < 'A' || int(s[i]-'A') >= n || (i > 0 && s[i] <= s[i-1]) {
			return false
		}
	}
	return true
}
func openSite(data, state, credential string) (*site, error) {
	cfg, err := os.ReadFile(credential)
	if err != nil {
		return nil, err
	}
	p := strings.Split(strings.TrimSpace(string(cfg)), ":")
	if len(p) != 2 {
		return nil, errors.New("invalid credential format")
	}
	salt, e1 := hex.DecodeString(p[0])
	hash, e2 := hex.DecodeString(p[1])
	if e1 != nil || e2 != nil || len(salt) < 16 || len(hash) != 32 {
		return nil, errors.New("invalid credential key")
	}
	s := &site{state: state, salt: salt, passwordKey: hash, items: map[string]Item{}, tokens: map[string]time.Time{}, limits: map[string]limit{}}
	raw, err := os.ReadFile(filepath.Join(data, "bank.json"))
	if err != nil {
		return nil, err
	}
	var bank []Item
	if err = json.Unmarshal(raw, &bank); err != nil {
		return nil, err
	}
	for _, q := range bank {
		prefix, size := "s", 4
		if q.Kind == "multi" {
			prefix, size = "m", 5
		} else if q.Kind != "single" {
			return nil, errors.New("unknown question type")
		}
		if q.Number < 1 || q.ID != prefix+strconv.Itoa(q.Number) || q.Page < 2 || q.EndPage < q.Page || len(q.Options) != size || !choices(q.Answer, size) || (size == 4 && len(q.Answer) != 1) || (size == 5 && len(q.Answer) < 2) {
			return nil, fmt.Errorf("invalid question %s", q.ID)
		}
		if _, exists := s.items[q.ID]; exists {
			return nil, fmt.Errorf("duplicate %s", q.ID)
		}
		if strings.TrimSpace(q.Stem) == "" || strings.TrimSpace(q.Note) == "" || slices.Contains(q.Options, "") {
			return nil, fmt.Errorf("incomplete text for %s", q.ID)
		}
		s.items[q.ID] = q
		if size == 4 {
			s.single = append(s.single, q.ID)
		} else {
			s.multi = append(s.multi, q.ID)
		}
	}
	if len(s.single) != 450 || len(s.multi) != 50 {
		return nil, errors.New("expected 450 single and 50 multiple choice questions")
	}
	return s, os.MkdirAll(state, 0700)
}
func (s *site) create(items []string, mode string) (Exam, error) {
	ex := Exam{ID: token(), Mode: mode, Items: items, Picks: make([]string, len(items))}
	return ex, s.save(ex)
}
func (s *site) save(ex Exam) error {
	f, err := os.CreateTemp(s.state, ".writing-")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if err = json.NewEncoder(f).Encode(ex); err == nil {
		err = f.Sync()
	}
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(f.Name(), filepath.Join(s.state, ex.ID+".json"))
}
func (s *site) load(id string) (Exam, error) {
	var ex Exam
	if !validID(id) {
		return ex, os.ErrNotExist
	}
	b, err := os.ReadFile(filepath.Join(s.state, id+".json"))
	if err != nil {
		return ex, err
	}
	if err = json.Unmarshal(b, &ex); err != nil {
		return ex, err
	}
	if ex.ID != id || len(ex.Items) == 0 || len(ex.Items) != len(ex.Picks) {
		return ex, errors.New("invalid stored exam")
	}
	for _, q := range ex.Items {
		if _, ok := s.items[q]; !ok {
			return ex, errors.New("stored question unavailable")
		}
	}
	return ex, nil
}
func send(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
func fail(w http.ResponseWriter, status int, msg string) { send(w, status, obj{"error": msg}) }
func decode(w http.ResponseWriter, r *http.Request, v any) bool {
	if media, _, _ := strings.Cut(r.Header.Get("Content-Type"), ";"); strings.TrimSpace(media) != "application/json" {
		fail(w, 415, "请重新提交")
		return false
	}
	d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 2048))
	d.DisallowUnknownFields()
	if err := d.Decode(v); err != nil {
		fail(w, 400, "提交内容有误")
		return false
	}
	if err := d.Decode(&struct{}{}); err != io.EOF {
		fail(w, 400, "提交内容有误")
		return false
	}
	return true
}
func peer(r *http.Request) string {
	ip, _, _ := net.SplitHostPort(r.RemoteAddr)
	if parsed := net.ParseIP(ip); parsed != nil && parsed.IsLoopback() {
		hops := strings.Split(r.Header.Get("X-Forwarded-For"), ",")
		if client := net.ParseIP(strings.TrimSpace(hops[len(hops)-1])); client != nil {
			return client.String()
		}
	}
	return ip
}
func (s *site) login(w http.ResponseWriter, r *http.Request) {
	var form struct {
		Password string `json:"password"`
	}
	if !decode(w, r, &form) {
		return
	}
	now, ip := time.Now(), peer(r)
	s.auth.Lock()
	for k, v := range s.tokens {
		if !v.After(now) {
			delete(s.tokens, k)
		}
	}
	for k, v := range s.limits {
		if !v.until.After(now) {
			delete(s.limits, k)
		}
	}
	b := s.limits[ip]
	if b.failures >= 10 {
		s.auth.Unlock()
		w.Header().Set("Retry-After", strconv.Itoa(int(time.Until(b.until).Seconds())+1))
		fail(w, 429, "尝试过于频繁，请两分钟后再试")
		return
	}
	if b.failures == 0 {
		b.until = now.Add(2 * time.Minute)
	}
	b.failures++
	s.limits[ip] = b
	s.auth.Unlock()
	if form.Password == "" || subtle.ConstantTimeCompare(key(form.Password, s.salt), s.passwordKey) != 1 {
		fail(w, 401, "密码不正确，请重新输入")
		return
	}
	t := token()
	s.auth.Lock()
	s.tokens[t] = now.Add(24 * time.Hour)
	delete(s.limits, ip)
	s.auth.Unlock()
	send(w, 200, obj{"token": t})
}
func (s *site) authorized(w http.ResponseWriter, r *http.Request) bool {
	t, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	if !ok || !validID(t) {
		fail(w, 401, "请先输入访问密码")
		return false
	}
	s.auth.Lock()
	until := s.tokens[t]
	s.auth.Unlock()
	if !until.After(time.Now()) {
		fail(w, 401, "请重新输入访问密码")
		return false
	}
	return true
}
func shuffled(in []string) []string {
	a := slices.Clone(in)
	mathrand.Shuffle(len(a), func(i, j int) { a[i], a[j] = a[j], a[i] })
	return a
}
func (s *site) summary(ex Exam) obj {
	marks := make([]string, len(ex.Items))
	sc, mc, st, mt := 0, 0, 0, 0
	for i, id := range ex.Items {
		q := s.items[id]
		if q.Kind == "single" {
			st++
		} else {
			mt++
		}
		if ex.Picks[i] == "" {
			continue
		}
		if ex.Picks[i] == q.Answer {
			marks[i] = "right"
			if q.Kind == "single" {
				sc++
			} else {
				mc++
			}
		} else {
			marks[i] = "wrong"
		}
	}
	o := obj{"id": ex.ID, "mode": ex.Mode, "marks": marks, "closed": ex.Closed, "single": st, "multi": mt}
	if ex.Closed {
		o["score"] = math.Round(float64(sc+2*mc)*1000/float64(st+2*mt)) / 10
		o["singleRight"] = sc
		o["multiRight"] = mc
	}
	return o
}
func (s *site) item(ex Exam, i int) obj {
	q := s.items[ex.Items[i]]
	o := obj{"kind": q.Kind, "number": q.Number, "page": q.Page, "endPage": q.EndPage, "subject": q.Subject, "stem": q.Stem, "options": q.Options}
	if p := ex.Picks[i]; p != "" {
		o["feedback"] = feedback(q, p)
	}
	return o
}

func feedback(q Item, pick string) obj {
	r := obj{"pick": pick, "answer": q.Answer, "right": pick == q.Answer}
	if pick != q.Answer {
		r["note"] = q.Note
	}
	return r
}
func (s *site) serveExam(w http.ResponseWriter, r *http.Request) {
	if !s.authorized(w, r) {
		return
	}
	s.exams.Lock()
	defer s.exams.Unlock()
	ex, err := s.load(r.PathValue("id"))
	if errors.Is(err, os.ErrNotExist) {
		fail(w, 404, "这份练习已找不到，可以开始新一卷")
		return
	}
	if err != nil {
		fail(w, 500, "暂时无法读取进度，请重试")
		return
	}
	switch r.Pattern {
	case "GET /api/exams/{id}":
		send(w, 200, s.summary(ex))
		return
	case "POST /api/exams/{id}/finish":
		if slices.Contains(ex.Picks, "") {
			fail(w, 409, "请先完成全部题目")
			return
		}
		if !ex.Closed {
			ex.Closed = true
			if err = s.save(ex); err != nil {
				fail(w, 500, "成绩保存失败，请重试")
				return
			}
		}
		send(w, 200, s.summary(ex))
		return
	case "POST /api/exams/{id}/retry":
		if !ex.Closed {
			fail(w, 409, "交卷后可以重练错题")
			return
		}
		var wrong []string
		for i, id := range ex.Items {
			if ex.Picks[i] != s.items[id].Answer {
				wrong = append(wrong, id)
			}
		}
		if len(wrong) == 0 {
			fail(w, 409, "这份练习没有错题")
			return
		}
		next, e := s.create(wrong, "retry")
		if e != nil {
			fail(w, 500, "练习创建失败，请重试")
			return
		}
		send(w, 201, s.summary(next))
		return
	}
	pos, e := strconv.Atoi(r.PathValue("pos"))
	if e != nil || pos < 1 || pos > len(ex.Items) {
		fail(w, 404, "题号不存在")
		return
	}
	i := pos - 1
	if r.Method == "POST" {
		var f struct {
			Choice string `json:"choice"`
		}
		if !decode(w, r, &f) {
			return
		}
		if ex.Picks[i] == "" {
			q := s.items[ex.Items[i]]
			if ex.Closed || !choices(f.Choice, len(q.Options)) || (q.Kind == "single" && len(f.Choice) != 1) {
				fail(w, 400, "请选择本题的有效选项")
				return
			}
			ex.Picks[i] = f.Choice
			if err = s.save(ex); err != nil {
				fail(w, 500, "答案保存失败，请重试")
				return
			}
		}
		send(w, 200, obj{"feedback": feedback(s.items[ex.Items[i]], ex.Picks[i])})
		return
	}
	send(w, 200, s.item(ex, i))
}
func (s *site) handler() http.Handler {
	m := http.NewServeMux()
	m.HandleFunc("POST /api/login", s.login)
	m.HandleFunc("POST /api/logout", func(w http.ResponseWriter, r *http.Request) {
		s.auth.Lock()
		delete(s.tokens, strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer "))
		s.auth.Unlock()
		w.WriteHeader(204)
	})
	m.HandleFunc("POST /api/exams", func(w http.ResponseWriter, r *http.Request) {
		if !s.authorized(w, r) {
			return
		}
		questions := append(slices.Clone(shuffled(s.single)[:81]), shuffled(s.multi)[:9]...)
		ex, err := s.create(shuffled(questions), "exam")
		if err != nil {
			fail(w, 500, "试卷创建失败，请重试")
			return
		}
		send(w, 201, s.summary(ex))
	})
	for _, pattern := range []string{"GET /api/exams/{id}", "POST /api/exams/{id}/finish", "POST /api/exams/{id}/retry", "GET /api/exams/{id}/items/{pos}", "POST /api/exams/{id}/items/{pos}"} {
		m.HandleFunc(pattern, s.serveExam)
	}
	public := map[string]string{"/": "index.html", "/app.css": "app.css", "/app.js": "app.js", "/mark.svg": "mark.svg"}
	m.HandleFunc("GET /", func(w http.ResponseWriter, r *http.Request) {
		name, ok := public[r.URL.Path]
		if !ok {
			http.NotFound(w, r)
			return
		}
		b, err := web.ReadFile("web/" + name)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		types := map[string]string{".html": "text/html; charset=utf-8", ".css": "text/css; charset=utf-8", ".js": "text/javascript; charset=utf-8", ".svg": "image/svg+xml"}
		w.Header().Set("Content-Type", types[filepath.Ext(name)])
		_, _ = w.Write(b)
	})
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "private, no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("X-Robots-Tag", "noindex, noarchive")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self'; connect-src 'self'; frame-ancestors 'none'; base-uri 'none'; form-action 'self'")
		m.ServeHTTP(w, r)
	})
}
func main() {
	listen := flag.String("listen", "127.0.0.1:37843", "loopback HTTP address")
	data := flag.String("data", "bank", "private question bank directory")
	state := flag.String("state", "state", "private attempt directory")
	cred := flag.String("credential", "credential", "salted password digest file")
	flag.Parse()
	s, err := openSite(*data, *state, *cred)
	if err != nil {
		log.Fatal(err)
	}
	server := http.Server{Addr: *listen, Handler: s.handler(), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 10 * time.Second, WriteTimeout: 30 * time.Second, IdleTimeout: 60 * time.Second, MaxHeaderBytes: 8192}
	log.Fatal(server.ListenAndServe())
}
