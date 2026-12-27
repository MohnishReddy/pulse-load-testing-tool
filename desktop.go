package main

import (
	"context"
	"database/sql"
	"fmt"
	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/windows"
	wr "github.com/wailsapp/wails/v2/pkg/runtime"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

type Desktop struct {
	ctx                    context.Context
	runs                   sync.WaitGroup
	closing, allow, hidden atomic.Bool
	flush                  chan bool
	tray                   atomic.Uintptr
	once                   sync.Once
	done                   chan struct{}
	width, height          int
}

func dataDir() string { return filepath.Join(os.Getenv("LOCALAPPDATA"), "Pulse") }
func openStore(dir, legacy string) (*sql.DB, error) {
	if e := os.MkdirAll(dir, 0700); e != nil {
		return nil, e
	}
	dest := filepath.Join(dir, "pulse.db")
	if _, e := os.Stat(dest); os.IsNotExist(e) {
		if _, e = os.Stat(legacy); e == nil {
			source, err := sql.Open("sqlite", legacy)
			if err != nil {
				return nil, err
			}
			defer source.Close()
			tmp, err := os.CreateTemp(dir, "import-*.db")
			if err != nil {
				return nil, err
			}
			tmp.Close()
			defer os.Remove(tmp.Name())
			var count int
			if err = source.QueryRow("SELECT count(*) FROM data").Scan(&count); err != nil {
				return nil, err
			}
			if _, err = source.Exec("VACUUM INTO ?", tmp.Name()); err != nil {
				return nil, err
			}
			if err = os.Link(tmp.Name(), dest); err != nil && !os.IsExist(err) {
				return nil, err
			}
		} else if !os.IsNotExist(e) {
			return nil, e
		}
	}
	store, err := sql.Open("sqlite", dest)
	if err != nil {
		return nil, err
	}
	store.SetMaxOpenConns(1)
	_, err = store.Exec("CREATE TABLE IF NOT EXISTS data(id TEXT PRIMARY KEY,val TEXT); CREATE TABLE IF NOT EXISTS window_size(id INTEGER PRIMARY KEY,w INT,h INT)")
	if err != nil {
		store.Close()
		return nil, err
	}
	return store, nil
}
func launch() error {
	exe, e := os.Executable()
	if e != nil {
		return e
	}
	dir := dataDir()
	legacy := filepath.Join(filepath.Dir(exe), "pulse.db")
	if _, err := os.Stat(legacy); os.IsNotExist(err) && strings.EqualFold(filepath.Base(filepath.Dir(exe)), "dist") {
		legacy = filepath.Join(filepath.Dir(filepath.Dir(exe)), "pulse.db")
	}
	if handled, err := install(exe, legacy); handled {
		return err
	}
	db, e = openStore(dir, legacy)
	if e != nil {
		return e
	}
	defer db.Close()
	a := &Desktop{flush: make(chan bool, 1), done: make(chan struct{}), width: 1330, height: 880}
	db.QueryRow("SELECT w,h FROM window_size WHERE id=1").Scan(&a.width, &a.height)
	assets, _ := fs.Sub(files, "public")
	return wails.Run(&options.App{
		Title: "Pulse — Load Tester", Width: a.width, Height: a.height, MinWidth: 840, MinHeight: 580,
		AssetServer: &assetserver.Options{Assets: assets}, Bind: []interface{}{a},
		Windows:            &windows.Options{WindowClassName: "PulseDesktopWindow", WebviewUserDataPath: filepath.Join(dir, "WebView2")},
		SingleInstanceLock: &options.SingleInstanceLock{UniqueId: "049d1958-4501-416a-b71a-f148653751d7", OnSecondInstanceLaunch: func(options.SecondInstanceData) { a.restore() }},
		OnStartup:          func(ctx context.Context) { a.ctx = ctx },
		OnDomReady:         func(ctx context.Context) { a.once.Do(func() { go a.trayLoop(); go a.watch() }) },
		OnBeforeClose:      a.beforeClose, OnShutdown: func(context.Context) { close(a.done); a.removeTray() },
	})
}
func (a *Desktop) Flushed(ok bool) {
	select {
	case a.flush <- ok:
	default:
	}
}
func (a *Desktop) beforeClose(ctx context.Context) bool {
	if a.allow.Load() {
		return false
	}
	if !a.closing.CompareAndSwap(false, true) {
		return true
	}
	go func() {
		defer a.closing.Store(false)
		guard.Lock()
		running := active != nil && !active.finished()
		guard.Unlock()
		if running {
			answer := message("A test is running. Stop it and exit Pulse?\n\nYes: stop and exit\nNo: keep running in the background\nCancel: return to Pulse", 0x23|0x200)
			if answer == 7 {
				a.hide()
				return
			}
			if answer != 6 {
				return
			}
		}
		select {
		case <-a.flush:
		default:
		}
		wr.EventsEmit(ctx, "flushDraft")
		saved := false
		select {
		case saved = <-a.flush:
		case <-time.After(3 * time.Second):
		}
		if !saved && message("The draft could not be saved. Exit anyway?", 0x134) != 6 {
			return
		}
		guard.Lock()
		if !running && active != nil && !active.finished() {
			guard.Unlock()
			return
		}
		if active != nil && !active.finished() {
			active.Lock()
			active.stop("Stopped by user")
			active.Unlock()
			active.cancel()
		}
		guard.Unlock()
		a.runs.Wait()
		a.remember()
		a.allow.Store(true)
		wr.Quit(ctx)
	}()
	return true
}
func (a *Desktop) remember() {
	if wr.WindowIsMinimised(a.ctx) || wr.WindowIsMaximised(a.ctx) || a.hidden.Load() {
		return
	}
	w, h := wr.WindowGetSize(a.ctx)
	if w >= 840 && h >= 580 {
		db.Exec("REPLACE INTO window_size VALUES(1,?,?)", w, h)
	}
}
func (a *Desktop) watch() {
	ticker := time.NewTicker(300 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-a.done:
			return
		case <-ticker.C:
			if !a.hidden.Load() && wr.WindowIsMinimised(a.ctx) && a.tray.Load() != 0 {
				a.hide()
			}
		}
	}
}
func (a *Desktop) hide() {
	if a.tray.Load() == 0 {
		return
	}
	a.hidden.Store(true)
	wr.WindowHide(a.ctx)
	a.notify("Pulse is running in the background", "Click the Pulse tray icon to return.")
}
func (a *Desktop) restore() {
	if a.ctx == nil {
		return
	}
	wr.WindowShow(a.ctx)
	wr.WindowUnminimise(a.ctx)
	a.hidden.Store(false)
}
func (a *Desktop) completed(r M) {
	if a.closing.Load() {
		return
	}
	status := "Test passed"
	if r["pass"] != true {
		status = "Test finished with issues"
	}
	if r["reason"] != "" {
		status = s(r, "reason")
	}
	a.notify(status, fmt.Sprintf("%s · %d requests", r["name"], n(r, "sent")))
}
func (a *Desktop) ImportCSV() (string, error) {
	path, e := wr.OpenFileDialog(a.ctx, wr.OpenDialogOptions{Title: "Choose dataset", Filters: []wr.FileFilter{{DisplayName: "CSV files", Pattern: "*.csv"}}})
	if e != nil || path == "" {
		return "", e
	}
	data, e := os.ReadFile(path)
	return strings.TrimPrefix(string(data), "\ufeff"), e
}
func (a *Desktop) Export(name, content string) error {
	ext := filepath.Ext(name)
	if ext != ".csv" && ext != ".json" {
		return fmt.Errorf("Unsupported report type")
	}
	path, e := wr.SaveFileDialog(a.ctx, wr.SaveDialogOptions{Title: "Save report", DefaultFilename: filepath.Base(name), Filters: []wr.FileFilter{{DisplayName: "Report", Pattern: "*" + ext}}})
	if e != nil || path == "" {
		return e
	}
	if !strings.EqualFold(filepath.Ext(path), ext) {
		return fmt.Errorf("Choose a %s filename", ext)
	}
	return os.WriteFile(path, []byte(content), 0600)
}
