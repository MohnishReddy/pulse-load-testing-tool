package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/go-ole/go-ole"
	"github.com/go-ole/go-ole/oleutil"
)

// Setup is the desktop binary with a different entry mode. The installed
// copy launches normally, including when invoked as a generator worker.
var setup = "no"

func install(exe, legacy string) (bool, error) {
	target := filepath.Join(os.Getenv("LOCALAPPDATA"), "Programs", "Pulse", "Pulse.exe")
	if setup != "yes" || strings.EqualFold(exe, target) {
		return false, nil
	}
	if message("Install Pulse for this user and create a Start menu shortcut?\n\n"+target+"\n\nAn existing Pulse installation will be updated. Workflows stay in your profile.", 0x24) != 6 {
		return true, nil
	}
	store, e := openStore(dataDir(), legacy)
	if e != nil {
		return true, e
	}
	store.Close()
	programs := filepath.Join(os.Getenv("APPDATA"), "Microsoft", "Windows", "Start Menu", "Programs")
	if e = installFiles(exe, target, programs); e != nil {
		return true, e
	}
	if message("Pulse is installed. Open it now?", 0x24) == 6 {
		return true, exec.Command(target).Start()
	}
	return true, nil
}
func installFiles(source, target, programs string) error {
	dir := filepath.Dir(target)
	if e := os.MkdirAll(dir, 0700); e != nil {
		return e
	}
	if e := os.MkdirAll(programs, 0700); e != nil {
		return e
	}
	b, e := os.ReadFile(source)
	if e != nil {
		return e
	}
	tmp, e := os.CreateTemp(dir, "setup-*.tmp")
	if e != nil {
		return e
	}
	defer os.Remove(tmp.Name())
	_, e = tmp.Write(b)
	closeErr := tmp.Close()
	if e != nil {
		return e
	}
	if closeErr != nil {
		return closeErr
	}
	if e = os.Rename(tmp.Name(), target); e != nil {
		return fmt.Errorf("Close Pulse and retry setup: %w", e)
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if e = ole.CoInitializeEx(0, ole.COINIT_APARTMENTTHREADED); e != nil && e.(*ole.OleError).Code() != 1 {
		return e
	}
	defer ole.CoUninitialize()
	obj, e := oleutil.CreateObject("WScript.Shell")
	if e != nil {
		return e
	}
	defer obj.Release()
	shell, e := obj.QueryInterface(ole.IID_IDispatch)
	if e != nil {
		return e
	}
	defer shell.Release()
	link, e := oleutil.CallMethod(shell, "CreateShortcut", filepath.Join(programs, "Pulse.lnk"))
	if e != nil {
		return e
	}
	defer link.Clear()
	shortcut := link.ToIDispatch()
	for name, value := range map[string]string{"TargetPath": target, "WorkingDirectory": dir, "IconLocation": target + ",0", "Description": "Pulse load tester"} {
		if _, e = oleutil.PutProperty(shortcut, name, value); e != nil {
			return e
		}
	}
	_, e = oleutil.CallMethod(shortcut, "Save")
	return e
}
