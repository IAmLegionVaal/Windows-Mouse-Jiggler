package main

import (
	"fmt"
	"mousejiggler/internal/core"
	w "mousejiggler/internal/win"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

const (
	wmDestroy  = 2
	wmClose    = 0x10
	wmSize     = 5
	wmCommand  = 0x111
	wmTimer    = 0x113
	wmPower    = 0x218
	wmSession  = 0x2B1
	wmTray     = 0x8001
	idStart    = 101
	idStop     = 102
	idInterval = 103
	idDistance = 104
	idOpen     = 105
	idExit     = 106
	timerID    = 1
)

var (
	user                                                                = w.User
	kernel                                                              = w.Kernel
	shell                                                               = w.Shell
	gdi                                                                 = w.SystemDLL("gdi32.dll")
	wts                                                                 = w.SystemDLL("wtsapi32.dll")
	def                                                                 = user.NewProc("DefWindowProcW")
	setText                                                             = user.NewProc("SetWindowTextW")
	enable                                                              = user.NewProc("EnableWindow")
	show                                                                = user.NewProc("ShowWindow")
	send                                                                = user.NewProc("SendMessageW")
	getCursor                                                           = user.NewProc("GetCursorPos")
	sendInput                                                           = user.NewProc("SendInput")
	getAsync                                                            = user.NewProc("GetAsyncKeyState")
	getLast                                                             = user.NewProc("GetLastInputInfo")
	ticks                                                               = kernel.NewProc("GetTickCount")
	hwnd, interval, distance, start, stop, status, icon, instance, font uintptr
	scale                                                               = 96
	running, registered, tray                                           bool
	movement                                                            int32
	successes                                                           uint64
	nextDue                                                             time.Time
	period                                                              time.Duration
	taskbarMsg                                                          uint32
)

type point struct{ X, Y int32 }
type rect struct{ L, T, R, B int32 }
type monitorInfo struct {
	Size          uint32
	Monitor, Work rect
	Flags         uint32
}
type lastInput struct{ Size, Tick uint32 }
type mouseInput struct {
	Dx, Dy            int32
	Data, Flags, Time uint32
	Extra             uintptr
}
type input struct {
	Type  uint32
	Mouse mouseInput
}
type msg struct {
	Hwnd           uintptr
	Message        uint32
	WParam, LParam uintptr
	Time           uint32
	Pt             point
	Private        uint32
}
type windowClass struct {
	Size, Style                        uint32
	Proc                               uintptr
	ClsExtra, WndExtra                 int32
	Instance, Icon, Cursor, Background uintptr
	MenuName, ClassName                *uint16
	IconSmall                          uintptr
}
type guid struct {
	Data1        uint32
	Data2, Data3 uint16
	Data4        [8]byte
}
type notify struct {
	Size                uint32
	Hwnd                uintptr
	ID, Flags, Callback uint32
	Icon                uintptr
	Tip                 [128]uint16
	State, StateMask    uint32
	Info                [256]uint16
	Version             uint32
	InfoTitle           [64]uint16
	InfoFlags           uint32
	GUID                guid
	BalloonIcon         uintptr
}

func s(n int) uintptr { return uintptr(n * scale / 96) }
func label(t string, x, y, width, height int) uintptr {
	return control("STATIC", t, 0, x, y, width, height, 0)
}
func control(class, text string, style uintptr, x, y, width, height int, id uintptr) uintptr {
	ex := uintptr(0)
	if class == "EDIT" {
		ex = 0x200
	}
	h, _, e := user.NewProc("CreateWindowExW").Call(ex, uintptr(unsafe.Pointer(w.W(class))), uintptr(unsafe.Pointer(w.W(text))), 0x50000000|style, s(x), s(y), s(width), s(height), hwnd, id, instance, 0)
	if h == 0 {
		panic(w.Error("CreateWindowExW "+class, e))
	}
	send.Call(h, 0x30, font, 1)
	return h
}
func text(h uintptr) string {
	var b [32]uint16
	user.NewProc("GetWindowTextW").Call(h, uintptr(unsafe.Pointer(&b[0])), uintptr(len(b)))
	return syscall.UTF16ToString(b[:])
}
func state(t string) {
	setText.Call(status, uintptr(unsafe.Pointer(w.W(t))))
	if tray {
		updateTray(1)
	}
}
func setRunning(v bool) {
	running = v
	for _, h := range []uintptr{start, interval, distance} {
		if v {
			enable.Call(h, 0)
		} else {
			enable.Call(h, 1)
		}
	}
	if v {
		enable.Call(stop, 1)
	} else {
		enable.Call(stop, 0)
	}
}
func halt(reason string) {
	if running {
		user.NewProc("KillTimer").Call(hwnd, timerID)
	}
	setRunning(false)
	state(reason)
}
func begin() {
	if running {
		return
	}
	if !registered {
		w.Message(hwnd, "Session notifications are unavailable. Start is disabled for safety.", "Mouse Jiggler", 0x30)
		return
	}
	a, e1 := strconv.Atoi(strings.TrimSpace(text(interval)))
	b, e2 := strconv.Atoi(strings.TrimSpace(text(distance)))
	ms, d, e := core.Validate(a, b)
	if e1 != nil || e2 != nil || e != nil {
		w.Message(hwnd, "Enter whole numbers: interval 5-3600 seconds, distance 1-20 units.", "Invalid settings", 0x30)
		return
	}
	movement = d
	period = time.Duration(ms) * time.Millisecond
	nextDue = time.Now().Add(period)
	successes = 0
	r, _, err := user.NewProc("SetTimer").Call(hwnd, timerID, uintptr(ms), 0)
	if r == 0 {
		state("Could not start timer.")
		w.Message(hwnd, w.Error("SetTimer", err).Error(), "Mouse Jiggler", 0x10)
		return
	}
	setRunning(true)
	state(fmt.Sprintf("Running | first movement in %d seconds", a))
}
func jiggle() (bool, error) {
	// Avoid interfering with active pointer use or dragging.
	for _, key := range []uintptr{1, 2, 4, 5, 6} {
		v, _, _ := getAsync.Call(key)
		if v&0x8000 != 0 {
			return false, nil
		}
	}
	li := lastInput{Size: uint32(unsafe.Sizeof(lastInput{}))}
	r, _, e := getLast.Call(uintptr(unsafe.Pointer(&li)))
	if r == 0 {
		return false, w.Error("GetLastInputInfo", e)
	}
	now, _, _ := ticks.Call()
	if uint32(now)-li.Tick < 2000 {
		return false, nil
	}
	var p point
	r, _, e = getCursor.Call(uintptr(unsafe.Pointer(&p)))
	if r == 0 {
		return false, w.Error("GetCursorPos", e)
	}
	// MonitorFromPoint passes POINT by value (64-bit ABI). Builds are x64 only.
	packed := uintptr(uint64(uint32(p.X)) | uint64(uint32(p.Y))<<32)
	mon, _, e := user.NewProc("MonitorFromPoint").Call(packed, 2)
	if mon == 0 {
		return false, w.Error("MonitorFromPoint", e)
	}
	mi := monitorInfo{Size: uint32(unsafe.Sizeof(monitorInfo{}))}
	r, _, e = user.NewProc("GetMonitorInfoW").Call(mon, uintptr(unsafe.Pointer(&mi)))
	if r == 0 {
		return false, w.Error("GetMonitorInfoW", e)
	}
	dx := core.Direction(p.X, mi.Monitor.L, mi.Monitor.R, movement)
	inputs := [2]input{{Mouse: mouseInput{Dx: dx, Flags: 0x2001}}, {Mouse: mouseInput{Dx: -dx, Flags: 0x2001}}}
	r, _, e = sendInput.Call(2, uintptr(unsafe.Pointer(&inputs[0])), unsafe.Sizeof(input{}))
	runtime.KeepAlive(inputs)
	if r != 2 {
		return false, fmt.Errorf("SendInput accepted %d of 2 events (%v). Windows may block synthetic input.", r, e)
	}
	return true, nil
}
func tick() {
	if !running || time.Now().Before(nextDue) {
		return
	}
	nextDue = time.Now().Add(period)
	ok, e := jiggle()
	if e != nil {
		halt("Stopped | input failed")
		restore()
		w.Message(hwnd, e.Error(), "Mouse Jiggler", 0x30)
		return
	}
	if ok {
		successes++
		state(fmt.Sprintf("Running | %d cycles | last %s", successes, time.Now().Format("15:04:05")))
	} else {
		state("Running | skipped: recent input or mouse button held")
	}
}
func updateTray(op uintptr) bool {
	n := notify{Size: uint32(unsafe.Sizeof(notify{})), Hwnd: hwnd, ID: 1, Flags: 7, Callback: wmTray, Icon: icon}
	tip := "Mouse Jiggler - Stopped"
	if running {
		tip = "Mouse Jiggler - Running"
	}
	v, _ := syscall.UTF16FromString(tip)
	copy(n.Tip[:], v)
	r, _, _ := shell.NewProc("Shell_NotifyIconW").Call(op, uintptr(unsafe.Pointer(&n)))
	return r != 0
}
func restore() { show.Call(hwnd, 9); user.NewProc("SetForegroundWindow").Call(hwnd) }
func trayMenu() {
	menu, _, _ := user.NewProc("CreatePopupMenu").Call()
	if menu == 0 {
		return
	}
	defer user.NewProc("DestroyMenu").Call(menu)
	ap := user.NewProc("AppendMenuW")
	ap.Call(menu, 0, idOpen, uintptr(unsafe.Pointer(w.W("Open"))))
	ap.Call(menu, 0, idStop, uintptr(unsafe.Pointer(w.W("Stop"))))
	ap.Call(menu, 0, idExit, uintptr(unsafe.Pointer(w.W("Exit"))))
	var p point
	getCursor.Call(uintptr(unsafe.Pointer(&p)))
	user.NewProc("SetForegroundWindow").Call(hwnd)
	r, _, _ := user.NewProc("TrackPopupMenu").Call(menu, 0x102, uintptr(p.X), uintptr(p.Y), 0, hwnd, 0)
	if r == idOpen {
		restore()
	} else if r == idStop {
		halt("Stopped")
	} else if r == idExit {
		user.NewProc("DestroyWindow").Call(hwnd)
	}
	user.NewProc("PostMessageW").Call(hwnd, 0, 0, 0)
}
func wnd(h uintptr, m uint32, wp, lp uintptr) uintptr {
	if taskbarMsg != 0 && m == taskbarMsg {
		tray = updateTray(0)
		if !tray {
			restore()
		}
		return 0
	}
	switch m {
	case wmCommand:
		switch wp & 0xffff {
		case idStart:
			begin()
		case idStop:
			halt("Stopped")
		}
		return 0
	case wmTimer:
		if wp == timerID {
			tick()
		}
		return 0
	case wmSize:
		if wp == 1 && tray {
			show.Call(h, 0)
		}
		return 0
	case wmTray:
		switch lp & 0xffff {
		case 0x203:
			restore()
		case 0x205:
			trayMenu()
		}
		return 0
	case wmSession:
		if wp == 7 || wp == 2 || wp == 4 || wp == 6 {
			halt("Stopped | session locked or disconnected")
		}
		return 0
	case wmPower:
		if wp == 4 || wp == 7 || wp == 18 {
			halt("Stopped | system sleep or resume")
		}
		return 1
	case wmClose:
		user.NewProc("DestroyWindow").Call(h)
		return 0
	case wmDestroy:
		if running {
			user.NewProc("KillTimer").Call(h, timerID)
		}
		if tray {
			updateTray(2)
		}
		if registered {
			wts.NewProc("WTSUnRegisterSessionNotification").Call(h)
		}
		user.NewProc("PostQuitMessage").Call(0)
		return 0
	}
	r, _, _ := def.Call(h, uintptr(m), wp, lp)
	return r
}
func main() {
	runtime.LockOSThread()
	defer func() {
		if e := recover(); e != nil {
			w.Message(0, fmt.Sprint(e), "Mouse Jiggler - Startup error", 0x10)
		}
	}()
	if unsafe.Sizeof(input{}) != 40 {
		panic("Invalid native INPUT structure size")
	}
	// Restrict to one instance in this Windows session.
	mutex, _, e := kernel.NewProc("CreateMutexW").Call(0, 0, uintptr(unsafe.Pointer(w.W("Local\\MouseJiggler-7F716E93-89B0-4FCA-A889-D1EA6CB85455"))))
	if mutex == 0 {
		panic(w.Error("CreateMutexW", e))
	}
	defer syscall.CloseHandle(syscall.Handle(mutex))
	if e == syscall.Errno(183) {
		w.Message(0, "Mouse Jiggler is already open. Check the notification area.", "Mouse Jiggler", 0x40)
		return
	}
	user.NewProc("SetProcessDPIAware").Call()
	if p := user.NewProc("GetDpiForSystem"); p.Find() == nil {
		d, _, _ := p.Call()
		if d >= 96 && d <= 384 {
			scale = int(d)
		}
	}
	instance, _, _ = kernel.NewProc("GetModuleHandleW").Call(0)
	icon, _, _ = user.NewProc("LoadIconW").Call(0, 32512)
	cursor, _, _ := user.NewProc("LoadCursorW").Call(0, 32512)
	font, _, _ = gdi.NewProc("GetStockObject").Call(17)
	name, _ := syscall.UTF16PtrFromString("MouseJigglerWindowV2")
	wc := windowClass{Size: uint32(unsafe.Sizeof(windowClass{})), Proc: syscall.NewCallback(wnd), Instance: instance, Icon: icon, Cursor: cursor, Background: 16, ClassName: name, IconSmall: icon}
	r, _, err := user.NewProc("RegisterClassExW").Call(uintptr(unsafe.Pointer(&wc)))
	if r == 0 {
		panic(w.Error("RegisterClassExW", err))
	}
	hwnd, _, err = user.NewProc("CreateWindowExW").Call(0, uintptr(unsafe.Pointer(name)), uintptr(unsafe.Pointer(w.W("Mouse Jiggler 2.0"))), 0x00CA0000, 0x80000000, 0x80000000, s(490), s(350), 0, 0, instance, 0)
	if hwnd == 0 {
		panic(w.Error("CreateWindowExW", err))
	}
	label("Mouse Jiggler | Local input utility", 20, 18, 440, 25)
	label("Interval (seconds, 5-3600)", 20, 64, 290, 23)
	interval = control("EDIT", "30", 0x10000|0x80|0x2000, 315, 60, 120, 27, idInterval)
	label("Movement (relative units, 1-20)", 20, 105, 290, 23)
	distance = control("EDIT", "2", 0x10000|0x80|0x2000, 315, 101, 120, 27, idDistance)
	start = control("BUTTON", "Start", 0x10000, 20, 147, 130, 34, idStart)
	stop = control("BUTTON", "Stop", 0x10000, 165, 147, 130, 34, idStop)
	enable.Call(stop, 0)
	status = label("Stopped", 20, 200, 440, 42)
	label("Minimize to notification area; double-click icon to open.\r\nStops on lock, sleep or exit. Use on authorized systems only.", 20, 248, 440, 49)
	r, _, _ = wts.NewProc("WTSRegisterSessionNotification").Call(hwnd, 0)
	registered = r != 0
	if !registered {
		enable.Call(start, 0)
		state("Unavailable | cannot register session notifications")
	}
	r, _, _ = user.NewProc("RegisterWindowMessageW").Call(uintptr(unsafe.Pointer(w.W("TaskbarCreated"))))
	taskbarMsg = uint32(r)
	tray = updateTray(0)
	show.Call(hwnd, 5)
	user.NewProc("UpdateWindow").Call(hwnd)
	var m msg
	for {
		r, _, e := user.NewProc("GetMessageW").Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(r) == -1 {
			panic(w.Error("GetMessageW", e))
		}
		if r == 0 {
			break
		}
		handled, _, _ := user.NewProc("IsDialogMessageW").Call(hwnd, uintptr(unsafe.Pointer(&m)))
		if handled == 0 {
			user.NewProc("TranslateMessage").Call(uintptr(unsafe.Pointer(&m)))
			user.NewProc("DispatchMessageW").Call(uintptr(unsafe.Pointer(&m)))
		}
	}
}
