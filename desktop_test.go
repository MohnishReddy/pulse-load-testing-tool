package main

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestDesktopMigration(t *testing.T) {
	root := t.TempDir()
	legacy := filepath.Join(root, "pulse.db")
	dir := filepath.Join(root, "desktop")
	old, err := sql.Open("sqlite", legacy)
	if err != nil {
		t.Fatal(err)
	}
	_, err = old.Exec(`CREATE TABLE data(id TEXT PRIMARY KEY,val TEXT);
 INSERT INTO data VALUES('draft','{"flows":[{"name":"existing"}],"envs":[{}]}'),('history1','{"sent":5}')`)
	if err != nil {
		t.Fatal(err)
	}
	old.Close()
	before, _ := os.ReadFile(legacy)
	desktop, err := openStore(dir, legacy)
	if err != nil {
		t.Fatal(err)
	}
	orig := db
	defer func() { db = orig }()
	db = desktop
	a := &Desktop{}
	for action, want := range map[string]string{"load": `{"flows":[{"name":"existing"}],"envs":[{}]}`, "history": `[{"sent":5}]`} {
		v, e := a.Call(action, "{}")
		if e != nil || v != want {
			t.Fatalf("%s: %s %v", action, v, e)
		}
	}
	if _, err = a.Call("save", `{"flows":[{"name":"updated"}]}`); err != nil {
		t.Fatal(err)
	}
	desktop.Close()
	db, err = openStore(dir, legacy)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if v, _ := a.Call("load", "{}"); v != `{"flows":[{"name":"updated"}]}` {
		t.Fatal(v)
	}
	after, _ := os.ReadFile(legacy)
	if !bytes.Equal(before, after) {
		t.Fatal("legacy database changed")
	}
}
func TestDesktopRun(t *testing.T) {
	a := &Desktop{}
	prev := active
	defer func() { active = prev }()
	m := M{"name": "desktop", "users": 1, "duration": 10, "limit": 5, "iterations": 1, "p95": 5000, "hosts": demoOrigin, "steps": []M{
		{"name": "login", "id": "login", "method": "POST", "url": demoOrigin + "/demo/login", "extract": []M{{"path": "token", "name": "auth"}}},
		{"name": "cart", "id": "cart", "method": "POST", "url": demoOrigin + "/demo/cart", "auth": "{{auth}}"},
	}}
	if _, e := a.Call("start", encode(m)); e != nil {
		t.Fatal(e)
	}
	a.runs.Wait()
	v, e := a.Call("status", "{}")
	var result M
	if e != nil || json.Unmarshal([]byte(v), &result) != nil || n(result, "sent") != 2 || result["pass"] != true {
		t.Fatal(v, e)
	}
	m["iterations"] = 0
	m["gap"] = 10
	if _, e = a.Call("start", encode(m)); e != nil {
		t.Fatal(e)
	}
	time.Sleep(50 * time.Millisecond)
	a.Call("stop", `{"now":true}`)
	a.runs.Wait()
	if !active.finished() {
		t.Fatal("cancel did not finish")
	}
}
func TestSetupInTemporaryFolder(t *testing.T) {
	root := t.TempDir()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(root, "Program", "Pulse.exe")
	if err = installFiles(exe, target, root); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{target, filepath.Join(root, "Pulse.lnk")} {
		if stat, e := os.Stat(p); e != nil || stat.Size() == 0 {
			t.Fatal(p, e)
		}
	}
}
