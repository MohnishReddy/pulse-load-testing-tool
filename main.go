package main

import (
	"context"
	"crypto/rand"
	"database/sql"
	"embed"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"github.com/dop251/goja"
	"io"
	"math"
	mr "math/rand"
	_ "modernc.org/sqlite"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

type M = map[string]any

func str(x any) string {
	if x == nil {
		return ""
	}
	return fmt.Sprint(x)
}
func s(m M, k string) string { return str(m[k]) }
func num(x any) float64      { v, _ := strconv.ParseFloat(str(x), 64); return v }
func n(m M, k string) int    { return int(num(m[k])) }
func rows(x any) []M {
	a, _ := x.([]any)
	var r []M
	for _, i := range a {
		if m, ok := i.(M); ok {
			r = append(r, m)
		}
	}
	return r
}
func encode(x any) string { b, _ := json.Marshal(x); return string(b) }
func id() string {
	b := make([]byte, 16)
	rand.Read(b)
	b[6] = b[6]&15 | 64
	b[8] = b[8]&63 | 128
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[:4], b[4:6], b[6:8], b[8:10], b[10:])
}

var db *sql.DB

const demoOrigin = "http://127.0.0.1:7431"

var guard sync.Mutex
var active *Run

//go:embed public/*
var files embed.FS

func main() {
	if len(os.Args) > 1 && os.Args[1] == "generator" {
		worker()
		return
	}
	if err := launch(); err != nil {
		alert(err.Error())
	}
}

// Preserve legacy demo URLs without opening a listening socket.
type pulseTransport struct{}

func (pulseTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	if origin(r.URL.String()) != demoOrigin || !strings.HasPrefix(r.URL.Path, "/demo/") {
		return http.DefaultTransport.RoundTrip(r)
	}
	w := httptest.NewRecorder()
	demo(w, r)
	result := w.Result()
	result.Request = r
	return result, nil
}
func demo(w http.ResponseWriter, r *http.Request) {
	p := r.URL.Path
	w.Header().Set("X-Frame-Options", "DENY")
	if strings.HasPrefix(p, "/demo/") {
		w.Header().Set("Content-Type", "application/json")
		switch p {
		case "/demo/login":
			http.SetCookie(w, &http.Cookie{Name: "session", Value: "demo", Path: "/demo"})
			fmt.Fprint(w, encode(M{"token": "demo-token", "userId": 42}))
		case "/demo/search":
			fmt.Fprint(w, `{"items":[{"id":123,"name":"Headphones"}]}`)
		case "/demo/cart":
			if r.Header.Get("Authorization") != "Bearer demo-token" {
				w.WriteHeader(401)
			}
			fmt.Fprint(w, `{"added":true,"productId":123}`)
		default:
			fmt.Fprint(w, `{"ok":true}`)
		}
		return
	}
}

func (app *Desktop) Call(action string, payload string) (string, error) {
	var m M
	if err := json.Unmarshal([]byte(payload), &m); err != nil {
		return "", err
	}
	p := "/" + action
	guard.Lock()
	defer guard.Unlock()
	var result any = M{}
	switch p {
	case "/save":
		if _, e := db.Exec("REPLACE INTO data VALUES('draft',?)", encode(m)); e != nil {
			return "", fmt.Errorf("%s", e.Error())
		}
	case "/load":
		var v string
		if err := db.QueryRow("SELECT val FROM data WHERE id='draft'").Scan(&v); err == nil {
			return v, nil
		} else if err != sql.ErrNoRows {
			return "", err
		}
	case "/history":
		a := []json.RawMessage{}
		q, e := db.Query("SELECT val FROM data WHERE id!='draft' ORDER BY rowid DESC LIMIT 100")
		if e == nil {
			defer q.Close()
			for q.Next() {
				var v string
				q.Scan(&v)
				a = append(a, json.RawMessage(v))
			}
		}
		result = a
	case "/stop":
		if active != nil {
			active.Lock()
			active.stop("Stopped by user")
			active.Unlock()
			if m["now"] == true {
				active.cancel()
			}
		}
	case "/status":
		if active != nil {
			result = active.report()
		}
	case "/csv":
		a, e := csv.NewReader(strings.NewReader(s(m, "csv"))).ReadAll()
		if e != nil || len(a) < 2 {
			return "", fmt.Errorf("%s", "CSV needs a header and data rows of equal width")
		}
		result = a
	case "/generate":
		v, e := script(s(m, "code"), m["input"], 1)
		if e != nil {
			return "", fmt.Errorf("%s", e.Error())
		}
		result = M{"value": v}
	case "/start", "/preview":
		if app.closing.Load() {
			return "", fmt.Errorf("Pulse is closing")
		}
		if p == "/start" && active != nil && !active.finished() {
			return "", fmt.Errorf("%s", "A test is running")
		}
		t, e := prepare(m)
		if e != nil {
			return "", fmt.Errorf("%s", e.Error())
		}
		if p == "/preview" {
			defer t.cancel()
			u := t.user(1)
			u.assign(0)
			a := []M{}
			for _, st := range t.steps {
				req, body, e := u.build(st)
				if e != nil {
					a = append(a, M{"error": e.Error()})
					continue
				}
				var value any
				if json.Unmarshal([]byte(body), &value) != nil {
					value = body
				}
				a = append(a, M{"url": req.URL.String(), "headers": req.Header, "body": value})
			}
			result = a
		} else {
			active = t
			app.runs.Add(1)
			go func() { defer app.runs.Done(); t.run(); app.completed(t.report()) }()
			result = t.report()
		}
	default:
		return "", fmt.Errorf("Unknown operation")
	}
	return encode(result), nil
}

var slots = make(chan bool, 4)

func script(code string, input any, seed int64) (any, error) {
	slots <- true
	defer func() { <-slots }()
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	path, _ := os.Executable()
	cmd := exec.CommandContext(ctx, path, "generator")
	cmd.Env = append(os.Environ(), "GOMEMLIMIT=32MiB")
	cmd.Stdin = strings.NewReader(encode(M{"code": code, "input": input, "seed": seed}))
	out, e := cmd.Output()
	var v M
	if e != nil || json.Unmarshal(out, &v) != nil {
		return nil, fmt.Errorf("Generator timed out or exceeded limits")
	}
	if v["error"] != nil {
		return nil, fmt.Errorf("%s", v["error"])
	}
	return v["value"], nil
}
func worker() {
	var m M
	json.NewDecoder(os.Stdin).Decode(&m)
	go func() {
		for {
			var mem runtime.MemStats
			runtime.ReadMemStats(&mem)
			if mem.Alloc > 48<<20 {
				os.Exit(1)
			}
			time.Sleep(time.Millisecond * 5)
		}
	}()
	vm := goja.New()
	vm.SetMaxCallStackSize(256)
	vm.SetRandSource(mr.New(mr.NewSource(int64(n(m, "seed")))).Float64)
	time.AfterFunc(150*time.Millisecond, func() { vm.Interrupt("Time limit") })
	v, e := vm.RunString("JSON.stringify((function(input){const random={int:(a,b)=>a+Math.floor(Math.random()*(b-a+1))};\n" + s(m, "code") + "\n})(" + encode(m["input"]) + "))")
	if e != nil || goja.IsUndefined(v) || len(v.String()) > 65536 {
		fmt.Print(`{"error":"Check your code, return a JSON value within 150 ms"}`)
		return
	}
	fmt.Print("{\"value\":" + v.String() + "}")
}

var token = regexp.MustCompile("\\{\\{([^{}]+)\\}\\}")

func resolve(x string, v M) (string, error) {
	var e error
	y := token.ReplaceAllStringFunc(x, func(k string) string {
		name := strings.TrimSpace(k[2 : len(k)-2])
		a, ok := v[name]
		if !ok {
			e = fmt.Errorf("Missing variable %s", name)
		}
		return str(a)
	})
	return y, e
}
func lookup(x any, path string) (any, bool) {
	for _, p := range strings.FieldsFunc(strings.TrimPrefix(path, "$"), func(r rune) bool { return strings.ContainsRune(".[]", r) }) {
		switch a := x.(type) {
		case M:
			var ok bool
			x, ok = a[p]
			if !ok {
				return nil, false
			}
		case []any:
			i, e := strconv.Atoi(p)
			if e != nil || i < 0 || i >= len(a) {
				return nil, false
			}
			x = a[i]
		default:
			return nil, false
		}
	}
	return x, true
}
func match(a any, op, b string, exists bool) bool {
	switch op {
	case "exists":
		return exists
	case "missing":
		return !exists
	}
	if !exists {
		return false
	}
	switch op {
	case "contains":
		return strings.Contains(str(a), b)
	case "matches":
		ok, _ := regexp.MatchString(b, str(a))
		return ok
	case "one of":
		for _, i := range strings.Split(b, ",") {
			parts := strings.Split(strings.TrimSpace(i), "-")
			if parts[0] == str(a) || len(parts) == 2 && num(a) >= num(parts[0]) && num(a) <= num(parts[1]) {
				return true
			}
		}
		return false
	case "<", ">", "<=", ">=":
		x, e := strconv.ParseFloat(str(a), 64)
		y, f := strconv.ParseFloat(b, 64)
		return e == nil && f == nil && (op == "<" && x < y || op == ">" && x > y || op == "<=" && x <= y || op == ">=" && x >= y)
	case "!=":
		return str(a) != b
	case "type":
		return map[string]string{"float64": "number", "string": "string", "bool": "boolean", "[]interface {}": "array", "map[string]interface {}": "object", "<nil>": "null"}[fmt.Sprintf("%T", a)] == b
	}
	return str(a) == b
}

type Stat struct {
	Count, Failed, Skipped, Sum, Min, Max int
	Hist                                  map[int]int
	Codes                                 map[string]int
}

func stats() *Stat { return &Stat{Hist: map[int]int{}, Codes: map[string]int{}} }
func (a *Stat) add(ms int, code string, bad bool) {
	if a.Count == 0 || a.Min > ms {
		a.Min = ms
	}
	a.Max = max(ms, a.Max)
	a.Count++
	a.Sum += ms
	a.Hist[ms]++
	a.Codes[code]++
	if bad {
		a.Failed++
	}
}
func (a *Stat) view() M {
	v := M{"count": a.Count, "errors": a.Failed, "min": a.Min, "max": a.Max, "avg": a.Sum / max(1, a.Count), "codes": encode(a.Codes), "skip": a.Skipped, "rate": 100 * float64(a.Failed) / float64(max(1, a.Count))}
	keys := []int{}
	for k := range a.Hist {
		keys = append(keys, k)
	}
	sort.Ints(keys)
	for _, p := range []int{50, 90, 95, 99} {
		c := 0
		for _, k := range keys {
			c += a.Hist[k]
			if c*100 >= p*a.Count {
				v[fmt.Sprintf("p%d", p)] = k
				break
			}
		}
	}
	return v
}

type Gate struct {
	sync.Mutex
	sem   chan bool
	next  time.Time
	calls int
}
type Run struct {
	sync.Mutex
	ctx, accept                                                    context.Context
	cancel, drain                                                  context.CancelFunc
	cfg, env, cache                                                M
	steps                                                          []M
	hosts                                                          map[string]bool
	data                                                           [][]string
	start, end                                                     time.Time
	all                                                            *Stat
	detail                                                         map[string]*Stat
	gates                                                          map[string]*Gate
	sent, users, done, failed, dropped, seq, scheduled, last, slow int
	points, logs                                                   []M
	reason                                                         string
}

func origin(raw string) string {
	u, e := url.Parse(raw)
	if e != nil || u.User != nil || u.Host == "" || u.Scheme != "http" && u.Scheme != "https" {
		return ""
	}
	return u.Scheme + "://" + u.Host
}
func prepare(m M) (*Run, error) {
	t := &Run{cfg: m, env: M{}, cache: M{}, hosts: map[string]bool{}, start: time.Now(), all: stats(), detail: map[string]*Stat{}, gates: map[string]*Gate{}}
	if n(m, "users") < 1 || n(m, "users") > 2000 || n(m, "duration") < 1 || n(m, "duration") > 86400 || n(m, "limit") < 1 || n(m, "limit") > 10000000 {
		return nil, fmt.Errorf("Use 1–2000 users, 1–86400 seconds and a request limit up to 10 million")
	}
	for _, a := range rows(m["env"]) {
		t.env[s(a, "name")] = a["value"]
	}
	for _, h := range strings.Split(s(m, "hosts"), ",") {
		if o := origin(strings.TrimSpace(h)); o != "" {
			t.hosts[o] = true
		}
	}
	if s(m, "csv") != "" {
		d, e := csv.NewReader(strings.NewReader(s(m, "csv"))).ReadAll()
		if e != nil || len(d) < 2 {
			return nil, fmt.Errorf("Check CSV format")
		}
		t.data = d
		if m["shuffle"] == true {
			mr.New(mr.NewSource(int64(n(m, "seed")))).Shuffle(len(d)-1, func(i, j int) { d[i+1], d[j+1] = d[j+1], d[i+1] })
		}
	}
	names := M{}
	for k, v := range t.env {
		if str(v) != "" {
			names[k] = true
		}
	}
	if t.data != nil {
		for _, k := range t.data[0] {
			names["csv."+k] = true
		}
	}
	for _, st := range rows(m["steps"]) {
		if st["disabled"] == true {
			continue
		}
		k := s(st, "id")
		if t.gates[k] != nil || k == "" {
			return nil, fmt.Errorf("Invalid step ID")
		}
		if st["method"] != "WAIT" {
			if n(st, "repeat") < 1 || n(st, "batch") < 1 || n(st, "batch") > 2000 || n(st, "cap") < 1 || n(st, "cap") > 2000 {
				if st["repeat"] != nil {
					return nil, fmt.Errorf("Use at least one call and a batch and concurrency of 1–2000")
				}
			}
			if n(st, "batch") > 1 && len(rows(st["extract"])) > 0 && (n(st, "output") < 1 || n(st, "output") > n(st, "batch")) {
				return nil, fmt.Errorf("Select a result number in Timing for %s", s(st, "name"))
			}
			for _, part := range []string{"query", "headers", "body"} {
				if part == "body" && st["format"] == "Raw" {
					continue
				}
				for _, field := range rows(st[part]) {
					name := s(field, "value")
					if field["source"] == "CSV" {
						name = "csv." + name
					}
					if (field["source"] == "Variable" || field["source"] == "CSV") && names[name] == nil {
						return nil, fmt.Errorf("%s needs %s. Check variable order, values and dataset columns", s(st, "name"), name)
					}
				}
			}
			path := strings.ReplaceAll(s(st, "url"), "{{baseUrl}}", s(t.env, "baseUrl"))
			if !t.hosts[origin(path)] {
				return nil, fmt.Errorf("Approve the exact destination for %s in Environments", s(st, "name"))
			}
			for _, part := range []string{"url", "query", "headers", "body", "raw", "checks", "auth"} {
				if part == "body" && st["format"] == "Raw" || part == "raw" && st["format"] != "Raw" {
					continue
				}
				for _, ref := range token.FindAllStringSubmatch(str(st[part]), -1) {
					if names[strings.TrimSpace(ref[1])] == nil {
						return nil, fmt.Errorf("%s needs %s from the environment, dataset or an earlier step", s(st, "name"), ref[1])
					}
				}
			}
		}
		for _, a := range rows(st["extract"]) {
			names[s(a, "name")] = true
		}
		names["lastOK"] = true
		t.steps = append(t.steps, st)
		t.detail[k] = stats()
		t.gates[k] = &Gate{sem: make(chan bool, min(2000, max(1, n(st, "cap"))))}
	}
	if len(t.steps) == 0 {
		return nil, fmt.Errorf("Enable at least one step")
	}
	if m["mode"] == "Arrival" && num(m["arrival"]) <= 0 {
		return nil, fmt.Errorf("Set an arrival rate above zero")
	}
	if n(m, "warm") >= n(m, "duration") {
		return nil, fmt.Errorf("Warm-up must be shorter than the test")
	}
	calls := false
	for _, st := range t.steps {
		if st["method"] != "WAIT" {
			calls = true
		}
	}
	if !calls {
		return nil, fmt.Errorf("Include at least one API request")
	}
	t.ctx, t.cancel = context.WithTimeout(context.Background(), time.Duration(n(m, "duration"))*time.Second)
	t.accept, t.drain = context.WithCancel(t.ctx)
	return t, nil
}

type User struct {
	t                 *Run
	v, cache, journey M
	scope             *sync.Mutex
	r                 *mr.Rand
	client            *http.Client
}

func (t *Run) user(i int) *User {
	jar, _ := cookiejar.New(nil)
	u := &User{scope: &sync.Mutex{}, t: t, v: M{}, cache: M{}, journey: M{}, r: mr.New(mr.NewSource(int64(n(t.cfg, "seed") + i))), client: &http.Client{Jar: jar, Transport: pulseTransport{}}}
	for k, v := range t.env {
		u.v[k] = v
	}
	return u
}
func (u *User) assign(i int) bool {
	d := u.t.data
	if len(d) == 0 {
		return true
	}
	if i >= len(d)-1 && u.t.cfg["reuse"] != true {
		return false
	}
	for j, k := range d[0] {
		u.v["csv."+k] = d[1+i%(len(d)-1)][j]
	}
	return true
}
func (u *User) value(f M) (any, error) {
	k := s(f, "id")
	var cache M
	switch s(f, "scope") {
	case "Run":
		u.t.Lock()
		defer u.t.Unlock()
		cache = u.t.cache
	case "User":
		u.scope.Lock()
		defer u.scope.Unlock()
		cache = u.cache
	case "Journey":
		u.scope.Lock()
		defer u.scope.Unlock()
		cache = u.journey
	}
	if x, ok := cache[k]; ok && k != "" {
		return x, nil
	}
	val := s(f, "value")
	var x any
	var e error
	switch s(f, "source") {
	case "JavaScript":
		var input any
		if s(f, "input") != "" {
			input = u.v[s(f, "input")]
		}
		x, e = script(val, input, u.r.Int63()>>12)
	case "Variable", "CSV":
		if f["source"] == "CSV" {
			val = "csv." + val
		}
		var ok bool
		x, ok = u.v[val]
		if !ok {
			e = fmt.Errorf("Missing %s", val)
		}
	case "UUID":
		x = id()
	case "Timestamp":
		x = time.Now().UTC().Format(time.RFC3339Nano)
	case "Counter":
		if cache == nil || f["scope"] != "Run" {
			u.t.Lock()
			defer u.t.Unlock()
		}
		u.t.seq++
		x = u.t.seq
	case "Number":
		a, b := n(f, "min"), n(f, "max")
		if b < a || b-a < 0 || b-a > 1e12 {
			return nil, fmt.Errorf("Check numeric range")
		}
		x = a + u.r.Intn(b-a+1)
	case "Choice":
		total := 0.
		for _, p := range strings.Split(val, ",") {
			v, w, ok := strings.Cut(p, ":")
			weight := 1.
			if ok {
				weight = num(w)
			}
			total += weight
			if u.r.Float64()*total < weight {
				x = strings.TrimSpace(v)
			}
		}
		if x == nil {
			e = fmt.Errorf("Provide choices with positive weights")
		}
	case "Email":
		x = fmt.Sprintf("user%d@example.test", u.r.Intn(1000000))
	case "Name":
		x = []string{"Sam", "Mira", "Alex", "Jo", "Kay"}[u.r.Intn(5)]
	case "String":
		var b strings.Builder
		for i := 0; i < min(1024, max(1, int(num(val)))); i++ {
			b.WriteByte(byte(97 + u.r.Intn(26)))
		}
		x = b.String()
	default:
		var r string
		r, e = resolve(val, u.v)
		x = r
		if e == nil && f["source"] == "JSON" {
			e = json.Unmarshal([]byte(r), &x)
		}
	}
	if cache != nil && e == nil && k != "" {
		cache[k] = x
	}
	return x, e
}
func (u *User) build(st M) (*http.Request, string, error) {
	raw, e := resolve(s(st, "url"), u.v)
	if e != nil {
		return nil, "", e
	}
	if !u.t.hosts[origin(raw)] {
		return nil, "", fmt.Errorf("Destination not approved")
	}
	req, e := http.NewRequest(s(st, "method"), raw, nil)
	if e != nil {
		return nil, "", fmt.Errorf("Invalid URL or method")
	}
	q := req.URL.Query()
	body := M{}
	form := url.Values{}
	for _, part := range []string{"query", "headers", "body"} {
		if part == "body" && st["format"] == "Raw" {
			continue
		}
		for _, f := range rows(st[part]) {
			k := s(f, "name")
			if k == "" {
				continue
			}
			v, e := u.value(f)
			if e != nil {
				return nil, "", e
			}
			switch part {
			case "query":
				q.Add(k, str(v))
			case "headers":
				req.Header.Set(k, str(v))
			case "body":
				obj := body
				bits := strings.Split(k, ".")
				for _, b := range bits[:len(bits)-1] {
					if obj[b] == nil {
						obj[b] = M{}
					}
					child, ok := obj[b].(M)
					if !ok {
						return nil, "", fmt.Errorf("Conflicting nested keys")
					}
					obj = child
				}
				obj[bits[len(bits)-1]] = v
				form.Add(k, str(v))
			}
		}
	}
	req.URL.RawQuery = q.Encode()
	if s(st, "auth") != "" {
		v, e := resolve(s(st, "auth"), u.v)
		if e != nil {
			return nil, "", e
		}
		req.Header.Set("Authorization", "Bearer "+v)
	}
	payload, ct := "", "application/json"
	if st["format"] == "Raw" {
		payload, e = resolve(s(st, "raw"), u.v)
		ct = "text/plain"
		if json.Valid([]byte(payload)) {
			ct = "application/json"
		}
	} else if len(body) > 0 {
		payload = encode(body)
		if st["format"] == "Form" {
			payload = form.Encode()
			ct = "application/x-www-form-urlencoded"
		}
	}
	if payload != "" {
		req.Body = io.NopCloser(strings.NewReader(payload))
		req.ContentLength = int64(len(payload))
		if req.Header.Get("Content-Type") == "" {
			req.Header.Set("Content-Type", ct)
		}
	}
	return req, payload, e
}
func pause(ctx context.Context, d time.Duration) bool {
	if d <= 0 {
		return ctx.Err() == nil
	}
	tm := time.NewTimer(d)
	defer tm.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-tm.C:
		return true
	}
}
func (t *Run) stop(reason string) {
	if t.reason == "" {
		t.reason = reason
	}
	t.drain()
}
func (u *User) call(st M) bool {
	t := u.t
	k := s(st, "id")
	g := t.gates[k]
	select {
	case g.sem <- true:
	case <-t.ctx.Done():
		return false
	}
	defer func() { <-g.sem }()
	g.Lock()
	if n(st, "budget") > 0 && g.calls >= n(st, "budget") {
		g.Unlock()
		return true
	}
	g.calls++
	wait := time.Until(g.next)
	if n(st, "rate") > 0 {
		d := time.Second
		if st["unit"] == "minute" {
			d *= 60
		}
		g.next = time.Now().Add(max(0, wait) + d/time.Duration(n(st, "rate")))
	}
	g.Unlock()
	if !pause(t.ctx, wait) {
		return false
	}
	req, _, err := u.build(st)
	code := "Setup"
	msg := ""
	sample := ""
	var checks []string
	start := time.Now()
	ms := 0
	if err != nil {
		msg = "Check request fields or missing variables"
	} else {
		t.Lock()
		if t.sent >= n(t.cfg, "limit") {
			t.stop("Request limit")
			t.Unlock()
			return false
		}
		t.sent++
		t.Unlock()
		ctx, cancel := context.WithTimeout(t.ctx, time.Duration(min(600, max(1, n(st, "timeout"))))*time.Second)
		defer cancel()
		client := *u.client
		client.CheckRedirect = func(r *http.Request, via []*http.Request) error {
			if st["redirect"] != true {
				return http.ErrUseLastResponse
			}
			if len(via) > 5 || origin(r.URL.String()) != origin(req.URL.String()) {
				return fmt.Errorf("Blocked redirect")
			}
			return nil
		}
		res, e := client.Do(req.WithContext(ctx))
		var b []byte
		if e == nil {
			b, e = io.ReadAll(io.LimitReader(res.Body, 2<<20))
			res.Body.Close()
		}
		ms = int(time.Since(start).Milliseconds())
		if e != nil {
			code = "Transport"
			if ctx.Err() != nil {
				code = "Timeout / cancelled"
			}
			msg = code
		} else {
			code = strconv.Itoa(res.StatusCode)
			var data any
			json.Unmarshal(b, &data)
			if t.cfg["trial"] == true && len(b) < 65536 {
				sample = string(b)
			}
			rules := rows(st["checks"])
			if len(rules) == 0 {
				rules = []M{{"kind": "Status", "op": "one of", "value": "200-299"}}
			}
			passed := 0
			for _, a := range rules {
				var val any = code
				ok := true
				path := s(a, "path")
				switch s(a, "kind") {
				case "Duration (ms)":
					val = ms
				case "JSON":
					val, ok = lookup(data, path)
				case "Header":
					val = res.Header.Get(path)
					ok = val != ""
				case "Body":
					val = string(b)
				case "Length":
					v, _ := lookup(data, path)
					arr, yes := v.([]any)
					ok = yes
					val = len(arr)
				}
				want, e := resolve(s(a, "value"), u.v)
				if e == nil && match(val, s(a, "op"), want, ok) {
					passed++
				} else {
					detail := s(a, "kind") + " " + path + " failed"
					if t.cfg["trial"] == true {
						detail += fmt.Sprintf(": expected %s %.120s, got %.120s", s(a, "op"), want, str(val))
					}
					checks = append(checks, detail)
				}
			}
			if passed == 0 || st["combine"] != "Any" && passed < len(rules) {
				msg = strings.Join(checks, ", ")
			}
			for _, a := range rows(st["extract"]) {
				name := s(a, "name")
				p := s(a, "path")
				v, ok := lookup(data, p)
				if a["kind"] == "Header" {
					v = res.Header.Get(p)
					ok = v != ""
				}
				if ok {
					u.v[name] = v
				} else {
					delete(u.v, name)
					msg = "Missing response value: " + name
				}
			}
		}
	}
	t.Lock()
	defer t.Unlock()
	if time.Since(t.start) >= time.Duration(n(t.cfg, "warm"))*time.Second {
		t.all.add(ms, code, msg != "")
		t.detail[k].add(ms, code, msg != "")
	}
	if (msg != "" || t.cfg["trial"] == true) && len(t.logs) < 50 {
		t.logs = append(t.logs, M{"id": k, "name": st["name"], "code": code, "ms": ms, "error": msg, "sample": sample})
	}
	return msg == ""
}

var parallelSlots = make(chan struct{}, 2000)

func (u *User) visit() bool {
	t := u.t
	delete(u.v, "lastOK")
	for _, st := range t.steps {
		for _, field := range rows(st["extract"]) {
			delete(u.v, s(field, "name"))
		}
	}
	u.journey = M{}
	good := true
	for _, st := range t.steps {
		if t.ctx.Err() != nil {
			return false
		}
		delay := func() bool {
			lo := num(st["wait"])
			return pause(t.ctx, time.Duration((lo+max(0., num(st["waitMax"])-lo)*u.r.Float64())*1e9))
		}
		v, ok := u.v[s(st, "ifKey")]
		if st["chance"] != nil && u.r.Float64()*100 >= num(st["chance"]) || s(st, "ifKey") != "" && !match(v, s(st, "ifOp"), s(st, "ifValue"), ok) {
			t.Lock()
			t.detail[s(st, "id")].Skipped++
			if len(t.logs) < 20 {
				t.logs = append(t.logs, M{"name": st["name"], "code": "Skipped", "error": "Condition or probability"})
			}
			t.Unlock()
			continue
		}
		if st["method"] == "WAIT" {
			if !delay() {
				return false
			}
			continue
		}
		for _, a := range rows(st["extract"]) {
			delete(u.v, s(a, "name"))
		}
		count := min(10000000, max(1, n(st, "repeat")))
		batch := min(2000, max(1, n(st, "batch")))
		if t.cfg["trial"] == true {
			count = 1
		}
		for i := 0; i < count; i += batch {
			size := min(count-i, batch)
			passed := true
			attempt := func(x *User) bool {
				for j := 0; j <= min(10, max(0, n(st, "retries"))); j++ {
					if j > 0 && !pause(t.ctx, time.Duration(1<<uint(j-1))*time.Second) {
						return false
					}
					if x.call(st) {
						return true
					}
					if t.accept.Err() != nil {
						return false
					}
				}
				return false
			}
			if size == 1 {
				passed = attempt(u)
			} else {
				ch := make(chan bool, size)
				var chosen M
				for j := 0; j < size; j++ {
					parallelSlots <- struct{}{}
					x := *u
					x.v = M{}
					for k, v := range u.v {
						x.v[k] = v
					}
					x.r = mr.New(mr.NewSource(u.r.Int63()))
					if j == min(size-1, max(0, n(st, "output")-1)) {
						chosen = x.v
					}
					go func(x *User) { defer func() { <-parallelSlots }(); ch <- attempt(x) }(&x)
				}
				for j := 0; j < size; j++ {
					if !<-ch {
						passed = false
					}
				}
				u.v = chosen
			}
			u.v["lastOK"] = passed
			if !passed {
				good = false
				if st["failure"] == "Stop test" {
					t.Lock()
					t.stop("Step failed")
					t.Unlock()
					t.cancel()
				}
				if st["failure"] != "Continue" || t.accept.Err() != nil {
					return false
				}
			}
			if i+batch < count && !delay() {
				return false
			}
		}
	}
	return good
}
func (t *Run) factor() float64 {
	m := t.cfg
	sec := time.Since(t.start).Seconds()
	length := num(m["duration"])
	f := 1.
	if num(m["ramp"]) > 0 {
		f = min(f, sec/num(m["ramp"]))
	}
	if num(m["down"]) > 0 {
		f = min(f, (length-sec)/num(m["down"]))
	}
	switch s(m, "profile") {
	case "Spike":
		if sec < length*.4 || sec > length*.6 {
			f *= .1
		}
	case "Steps":
		f *= math.Ceil(sec/length*5) / 5
	case "Wave":
		f *= .55 - .45*math.Cos(sec/length*math.Pi*6)
	case "Custom":
		for _, part := range strings.Split(s(m, "schedule"), ",") {
			at, p, _ := strings.Cut(part, ":")
			if sec >= num(at) {
				f = num(p) / 100
			}
		}
	}
	return min(1., max(0., f))
}
func (t *Run) run() {
	m := t.cfg
	limit := n(m, "users")
	it := n(m, "iterations")
	var wg sync.WaitGroup
	go func() {
		for pause(t.ctx, time.Second) {
			t.Lock()
			t.tick()
			t.Unlock()
		}
	}()
	runUser := func(i int, once bool) {
		defer wg.Done()
		defer func() { t.Lock(); t.users--; t.Unlock() }()
		u := t.user(i)
		for j := 0; t.accept.Err() == nil && (it == 0 || j < it); {
			if !once && i > max(1, int(math.Ceil(t.factor()*float64(limit)))) {
				if !pause(t.accept, 100*time.Millisecond) {
					return
				}
				continue
			}
			t.Lock()
			idx := i - 1
			if m["allocation"] == "Journey" {
				idx = t.scheduled
			}
			if !once {
				t.scheduled++
			} else if m["allocation"] == "Journey" {
				idx = i - 1
			}
			if !u.assign(idx) {
				t.stop("Dataset exhausted")
				t.Unlock()
				return
			}
			t.Unlock()
			good := u.visit()
			j++
			t.Lock()
			t.done++
			if !good {
				t.failed++
			}
			t.Unlock()
			if once || it > 0 && j >= it {
				return
			}
			if !pause(t.accept, time.Duration(num(m["gap"])*1e9)) {
				return
			}
		}
	}
	if m["mode"] == "Arrival" {
		for i := 1; t.accept.Err() == nil && (it == 0 || i <= it); i++ {
			t.Lock()
			t.scheduled++
			if t.users >= limit {
				t.dropped++
			} else {
				t.users++
				wg.Add(1)
				go runUser(i, true)
			}
			t.Unlock()
			if it > 0 && i >= it {
				break
			}
			rate := max(0.01, num(m["arrival"])*max(.01, t.factor()))
			if m["unit"] == "minute" {
				rate /= 60
			}
			pause(t.accept, time.Duration(1e9/rate))
		}
	} else {
		for i := 1; i <= limit; i++ {
			for i > max(1, int(math.Ceil(t.factor()*float64(limit)))) && t.accept.Err() == nil {
				pause(t.accept, 50*time.Millisecond)
			}
			if t.accept.Err() != nil {
				break
			}
			t.Lock()
			t.users++
			t.Unlock()
			wg.Add(1)
			go runUser(i, false)
		}
	}
	wg.Wait()
	t.Lock()
	t.end = time.Now()
	t.tick()
	t.cancel()
	t.Unlock()
	if m["trial"] != true {
		v := t.report()
		snapshot := M{}
		for k, x := range m {
			if k != "env" && k != "csv" {
				snapshot[k] = x
			}
		}
		v["snapshot"] = snapshot
		db.Exec("INSERT INTO data VALUES(?,?)", id(), encode(v))
	}
}
func (t *Run) tick() {
	a := t.all.view()
	if len(t.points) >= 1800 {
		t.points = t.points[1:]
	}
	t.points = append(t.points, M{"sec": int(time.Since(t.start).Seconds()), "count": t.sent - t.last, "users": t.users, "p95": a["p95"], "errors": t.all.Failed})
	t.last = t.sent
	if num(t.cfg["abort"]) > 0 && num(a["rate"]) >= num(t.cfg["abort"]) && t.all.Count >= 10 {
		t.slow++
		if t.slow >= 3 {
			t.stop("Error threshold")
			t.cancel()
		}
	} else {
		t.slow = 0
	}
}
func (t *Run) finished() bool { t.Lock(); defer t.Unlock(); return !t.end.IsZero() }
func (t *Run) report() M {
	t.Lock()
	defer t.Unlock()
	end := t.end
	if end.IsZero() {
		end = time.Now()
	}
	elapsed := end.Sub(t.start).Seconds()
	a := t.all.view()
	st := []M{}
	for _, x := range t.steps {
		v := t.detail[s(x, "id")].view()
		v["name"] = x["name"]
		st = append(st, v)
	}
	var mem runtime.MemStats
	runtime.ReadMemStats(&mem)
	pass := t.all.Count > 0 && num(a["rate"]) <= num(t.cfg["errors"]) && n(a, "p95") <= n(t.cfg, "p95") && float64(t.all.Count)/max(.001, elapsed-num(t.cfg["warm"])) >= num(t.cfg["minRate"]) && 100*float64(t.failed) <= num(t.cfg["journeyErrors"])*float64(t.done) && t.reason == ""
	return M{"name": t.cfg["name"], "trial": t.cfg["trial"], "start": t.start, "duration": elapsed, "finished": !t.end.IsZero(), "pass": pass, "reason": t.reason, "stats": a, "steps": st, "logs": append([]M{}, t.logs...), "points": append([]M{}, t.points...), "users": t.users, "sent": t.sent, "journeys": t.done, "failed": t.failed, "scheduled": t.scheduled, "dropped": t.dropped, "memory": mem.Alloc >> 20, "workers": runtime.NumGoroutine()}
}
