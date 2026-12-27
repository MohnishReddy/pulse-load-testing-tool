package main

import (
	"runtime"
	"strings"
	"syscall"
	"unsafe"
)

var user32 = syscall.NewLazyDLL("user32.dll")
var shellNotify = syscall.NewLazyDLL("shell32.dll").NewProc("Shell_NotifyIconW")

func ptr(s string) uintptr { p, _ := syscall.UTF16PtrFromString(s); return uintptr(unsafe.Pointer(p)) }
func win(name string, args ...uintptr) uintptr {
	r, _, _ := user32.NewProc(name).Call(args...)
	return r
}
func message(body string, flags uintptr) uintptr {
	text, _ := syscall.UTF16PtrFromString(body)
	title, _ := syscall.UTF16PtrFromString("Pulse")
	r, _, _ := user32.NewProc("MessageBoxW").Call(0, uintptr(unsafe.Pointer(text)), uintptr(unsafe.Pointer(title)), flags|0x10000)
	return r
}
func alert(body string) { message(body, 0x10) }

type notification struct {
	Size                uint32
	Wnd                 uintptr
	Id, Flags, Callback uint32
	Icon                uintptr
	Tip                 [128]uint16
	State, Mask         uint32
	Info                [256]uint16
	Timeout             uint32
	Title               [64]uint16
	InfoFlags           uint32
	Guid                [16]byte
	Balloon             uintptr
}

func notifyWindows(op uintptr, n *notification) bool {
	n.Size = uint32(unsafe.Sizeof(*n))
	n.Id = 1
	status, _, _ := shellNotify.Call(op, uintptr(unsafe.Pointer(n)))
	return status != 0
}
func (a *Desktop) notify(title, detail string) {
	h := a.tray.Load()
	if h == 0 {
		return
	}
	n := notification{Wnd: h, Flags: 16, InfoFlags: 1}
	copy(n.Title[:63], syscall.StringToUTF16(title))
	copy(n.Info[:255], syscall.StringToUTF16(strings.ReplaceAll(detail, "\x00", "")))
	notifyWindows(1, &n)
}
func (a *Desktop) removeTray() {
	if h := a.tray.Swap(0); h != 0 {
		notifyWindows(2, &notification{Wnd: h})
		win("PostMessageW", h, 0x10, 0, 0)
	}
}
func (a *Desktop) trayLoop() {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	// A dedicated invisible window receives Shell_NotifyIcon events on its owning thread.
	const callback = 0x8001
	h := win("CreateWindowExW", 0, ptr("STATIC"), 0, 0x80000000, 0, 0, 0, 0, 0, 0, 0, 0)
	if h == 0 {
		return
	}
	exe, _, _ := syscall.NewLazyDLL("kernel32.dll").NewProc("GetModuleHandleW").Call(0)
	icon := win("LoadIconW", exe, 2)
	if icon == 0 {
		icon = win("LoadIconW", 0, 32512)
	}
	if main := win("FindWindowW", ptr("PulseDesktopWindow"), 0); main != 0 {
		win("SendMessageW", main, 0x80, 0, icon)
		win("SendMessageW", main, 0x80, 1, icon)
	}
	n := notification{Wnd: h, Flags: 7, Callback: callback, Icon: icon}
	copy(n.Tip[:], syscall.StringToUTF16("Pulse · Click to open"))
	restart := win("RegisterWindowMessageW", ptr("TaskbarCreated"))
	var old uintptr
	proc := syscall.NewCallback(func(hwnd, msg, w, l uintptr) uintptr {
		switch msg {
		case restart:
			notifyWindows(0, &n)
		case callback:
			if l == 0x202 || l == 0x205 || l == 0x405 {
				go a.restore()
			}
			return 0
		case 2:
			win("PostQuitMessage", 0)
		}
		return win("CallWindowProcW", old, hwnd, msg, w, l)
	})
	old = win("SetWindowLongPtrW", h, ^uintptr(3), proc)
	if old == 0 || !notifyWindows(0, &n) {
		win("DestroyWindow", h)
		return
	}
	a.tray.Store(h)
	msg := new([8]uintptr)
	var pin runtime.Pinner
	pin.Pin(msg)
	defer pin.Unpin()
	p := uintptr(unsafe.Pointer(&msg[0]))
	for win("GetMessageW", p, 0, 0, 0) > 0 {
		win("TranslateMessage", p)
		win("DispatchMessageW", p)
	}
}
