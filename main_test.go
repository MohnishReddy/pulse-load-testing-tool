package main

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"
)

func scenario(t *testing.T, host string, steps ...M) *Run {
	m := M{"csv": "id\na\nb\nc", "name": "test", "steps": steps, "hosts": host, "duration": 10, "users": 1, "limit": 2000, "iterations": 1, "p95": 5000, "trial": true}
	var cfg M
	json.Unmarshal([]byte(encode(m)), &cfg)
	r, e := prepare(cfg)
	if e != nil {
		t.Fatal(e)
	}
	return r
}
func TestMain(m *testing.M) {
	if len(os.Args) > 1 && os.Args[1] == "generator" {
		worker()
		return
	}
	db, _ = sql.Open("sqlite", ":memory:")
	db.Exec("CREATE TABLE data(id TEXT,val TEXT)")
	os.Exit(m.Run())
}
func TestBatch(t *testing.T) {
	var lock sync.Mutex
	var times []time.Time
	ids := map[string]bool{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		lock.Lock()
		defer lock.Unlock()
		times = append(times, time.Now())
		ids[r.Header.Get("X-User")] = true
	}))
	defer server.Close()
	r := scenario(t, server.URL, M{"id": "s", "url": server.URL, "method": "GET", "batch": 100, "repeat": 1000, "wait": .025, "cap": 100, "headers": []M{{"name": "X-User", "source": "UUID", "scope": "User", "id": "key"}}})
	r.cfg["trial"] = false
	r.cfg["iterations"] = 1
	r.run()
	lock.Lock()
	defer lock.Unlock()
	if len(times) != 1000 || len(ids) != 1 {
		t.Fatal(len(times), len(ids))
	}
	for j := 100; j < len(times); j += 100 {
		if times[j].Sub(times[j-1]) < 20*time.Millisecond {
			t.Fatal("Missing pause", j)
		}
	}
}
func TestJourney(t *testing.T) {
	var mu sync.Mutex
	seen := map[string]int{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/login") {
			id := r.URL.Query().Get("id")
			http.SetCookie(w, &http.Cookie{Name: "session", Value: id})
			fmt.Fprint(w, encode(M{"id": id}))
			return
		}
		c, e := r.Cookie("session")
		if e != nil || r.Header.Get("Authorization") != "Bearer "+c.Value {
			w.WriteHeader(401)
			return
		}
		mu.Lock()
		seen[c.Value]++
		mu.Unlock()
	}))
	defer server.Close()
	r := scenario(t, server.URL, M{"id": "a", "url": server.URL + "/login?id={{csv.id}}", "method": "GET", "extract": []M{{"name": "token", "path": "id"}}, "cap": 5}, M{"id": "b", "url": server.URL, "method": "GET", "auth": "{{token}}", "cap": 5}, M{"id": "c", "url": server.URL, "method": "GET", "chance": 0})
	r.cfg["users"] = 3
	r.run()
	if len(seen) != 3 || r.failed != 0 || r.detail["c"].Skipped != 3 || r.sent != 6 {
		t.Fatal(r.report())
	}
}
func TestGenerator(t *testing.T) {
	v, e := script("return input*2", 4, 1)
	if e != nil || num(v) != 8 {
		t.Fatal(v, e)
	}
	if _, e = script("while(true){}", nil, 1); e == nil {
		t.Fatal("expected timeout")
	}
}
func TestStats(t *testing.T) {
	a := stats()
	for i := 1; i <= 100; i++ {
		a.add(i, "200", false)
	}
	if n(a.view(), "p95") != 95 {
		t.Fatal(a.view())
	}
}

func TestEnvironmentAndControl(t *testing.T) {
	for _, name := range []string{"local", "staging"} {
		t.Run(name, func(t *testing.T) {
			var mu sync.Mutex
			count := 0
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				mu.Lock()
				count++
				mu.Unlock()
				fmt.Fprint(w, encode(M{"name": name}))
			}))
			defer server.Close()
			m := M{"users": 1, "duration": 5, "iterations": 1, "limit": 5, "trial": true, "env": []any{M{"name": "baseUrl", "value": server.URL}}, "hosts": server.URL, "steps": []any{M{"method": "GET", "id": "one", "url": "{{baseUrl}}/name", "checks": []any{M{"kind": "JSON", "path": "name", "op": "=", "value": name}}}}}
			r, e := prepare(m)
			if e != nil {
				t.Fatal(e)
			}
			rows(m["env"])[0]["value"] = "http://invalid.test"
			r.run()
			mu.Lock()
			defer mu.Unlock()
			if r.failed != 0 || count != 1 || r.sent != count {
				t.Fatal(r.report())
			}
			if _, e = prepare(m); e == nil {
				t.Fatal("unapproved origin accepted")
			}
		})
	}
}
func TestCancellationAndArrivals(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { time.Sleep(180 * time.Millisecond) }))
	defer server.Close()
	r := scenario(t, server.URL, M{"id": "one", "method": "GET", "url": server.URL})
	r.cfg["mode"] = "Arrival"
	r.cfg["arrival"] = 50
	r.cfg["iterations"] = 4
	r.run()
	if r.dropped == 0 || r.scheduled != 4 || r.sent+r.dropped != 4 {
		t.Fatal(r.report())
	}
	r = scenario(t, server.URL, M{"id": "one", "method": "GET", "url": server.URL})
	r.cancel()
	r.run()
	if r.sent != 0 {
		t.Fatal("cancelled test issued requests")
	}
}
