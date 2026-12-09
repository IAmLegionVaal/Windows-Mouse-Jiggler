package main

import (
	"bytes"
	"crypto/sha256"
	_ "embed"
	"encoding/binary"
	"fmt"
	w "mousejiggler/internal/win"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"syscall"
	"unicode/utf16"
	"unsafe"
)

//go:embed payload.exe
var payload []byte

const title = "Mouse Jiggler Setup"
const regPath = `Software\Microsoft\Windows\CurrentVersion\Uninstall\MouseJigglerLocal`
const hkcu = 0x80000001

func msg(s string, flags uintptr) uintptr { return w.Message(0, s, title, flags) }
func paths() (dir, app, setup, link string, err error) {
	local, roam := os.Getenv("LOCALAPPDATA"), os.Getenv("APPDATA")
	if !filepath.IsAbs(local) || !filepath.IsAbs(roam) {
		err = fmt.Errorf("Windows profile paths unavailable")
		return
	}
	dir = filepath.Join(local, "Programs", "MouseJigglerLocal")
	app = filepath.Join(dir, "MouseJiggler.exe")
	setup = filepath.Join(dir, "Uninstall.exe")
	link = filepath.Join(roam, "Microsoft", "Windows", "Start Menu", "Programs", "Mouse Jiggler.lnk")
	return
}
func writeNew(path string, b []byte) error {
	f, e := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if e != nil {
		return e
	}
	_, e = f.Write(b)
	if e == nil {
		e = f.Sync()
	}
	ce := f.Close()
	if e == nil {
		e = ce
	}
	if e != nil {
		_ = os.Remove(path)
	}
	return e
}
func regDelete() error {
	r, _, _ := w.Advapi.NewProc("RegDeleteKeyW").Call(hkcu, uintptr(unsafe.Pointer(w.W(regPath))))
	if r != 0 && r != 2 {
		return syscall.Errno(r)
	}
	return nil
}
func register(app, setup, dir string) error {
	var k syscall.Handle
	r, _, _ := w.Advapi.NewProc("RegCreateKeyExW").Call(hkcu, uintptr(unsafe.Pointer(w.W(regPath))), 0, 0, 0, 2, 0, uintptr(unsafe.Pointer(&k)), 0)
	if r != 0 {
		return syscall.Errno(r)
	}
	defer syscall.RegCloseKey(k)
	for _, v := range [][2]string{{"DisplayName", "Mouse Jiggler"}, {"DisplayVersion", "2.0"}, {"InstallLocation", dir}, {"DisplayIcon", app}, {"UninstallString", `"` + setup + `" /uninstall`}} {
		data, e := syscall.UTF16FromString(v[1])
		if e != nil {
			return e
		}
		r, _, _ := w.Advapi.NewProc("RegSetValueExW").Call(uintptr(k), uintptr(unsafe.Pointer(w.W(v[0]))), 0, 1, uintptr(unsafe.Pointer(&data[0])), uintptr(len(data)*2))
		if r != 0 {
			return syscall.Errno(r)
		}
	}
	for _, name := range []string{"NoModify", "NoRepair"} {
		v := uint32(1)
		r, _, _ := w.Advapi.NewProc("RegSetValueExW").Call(uintptr(k), uintptr(unsafe.Pointer(w.W(name))), 0, 4, uintptr(unsafe.Pointer(&v)), 4)
		if r != 0 {
			return syscall.Errno(r)
		}
	}
	return nil
}

// MS-SHLLINK: Unicode RelativePath and WorkingDir StringData.
func shortcut(link, app, dir string) error {
	rel, e := filepath.Rel(filepath.Dir(link), app)
	if e != nil {
		return e
	}
	h := make([]byte, 76)
	binary.LittleEndian.PutUint32(h, 76)
	copy(h[4:], []byte{1, 0x14, 2, 0, 0, 0, 0, 0, 0xc0, 0, 0, 0, 0, 0, 0, 0x46})
	binary.LittleEndian.PutUint32(h[20:], 0x98)
	binary.LittleEndian.PutUint32(h[24:], 0x80)
	binary.LittleEndian.PutUint32(h[60:], 1)
	b := bytes.NewBuffer(h)
	for _, s := range []string{rel, dir} {
		u := utf16.Encode([]rune(s))
		if len(u) > 65535 {
			return fmt.Errorf("shortcut path too long")
		}
		_ = binary.Write(b, binary.LittleEndian, uint16(len(u)))
		_ = binary.Write(b, binary.LittleEndian, u)
	}
	_ = binary.Write(b, binary.LittleEndian, uint32(0))
	return writeNew(link, b.Bytes())
}
func remove(path string) error {
	e := os.Remove(path)
	if os.IsNotExist(e) {
		return nil
	}
	return e
}
func install() error {
	dir, app, setup, link, e := paths()
	if e != nil {
		return e
	}
	if _, e = os.Stat(dir); e == nil {
		return fmt.Errorf("installation folder exists; uninstall the previous version first: %s", dir)
	} else if !os.IsNotExist(e) {
		return e
	}
	if msg("Install Mouse Jiggler 2.0 for your Windows account?\n\nNo administrator rights required. The app starts only when you open it.", 0x24) != 6 {
		return nil
	}
	self, e := os.Executable()
	if e != nil {
		return e
	}
	data, e := os.ReadFile(self)
	if e != nil {
		return e
	}
	if e = os.MkdirAll(filepath.Dir(dir), 0700); e != nil {
		return e
	}
	if e = os.Mkdir(dir, 0700); e != nil {
		return e
	}
	complete := false
	linkCreated := false
	regTouched := false
	defer func() {
		if !complete {
			if regTouched {
				_ = regDelete()
			}
			if linkCreated {
				_ = remove(link)
			}
			_ = remove(app)
			_ = remove(setup)
			_ = remove(dir)
		}
	}()
	if e = writeNew(app, payload); e != nil {
		return e
	}
	check, e := os.ReadFile(app)
	if e != nil {
		return e
	}
	if sha256.Sum256(check) != sha256.Sum256(payload) {
		return fmt.Errorf("installed file verification failed")
	}
	if e = writeNew(setup, data); e != nil {
		return e
	}
	if e = os.MkdirAll(filepath.Dir(link), 0700); e != nil {
		return e
	}
	if e = shortcut(link, app, dir); e != nil {
		return e
	}
	linkCreated = true
	regTouched = true
	if e = register(app, setup, dir); e != nil {
		return e
	}
	complete = true
	if msg("Installation complete. Open Mouse Jiggler now?", 0x24) == 6 {
		c := exec.Command(app)
		if e = c.Start(); e != nil {
			return fmt.Errorf("installed, but launch failed: %w", e)
		}
		_ = c.Process.Release()
	}
	return nil
}
func uninstall() error {
	if msg("Uninstall Mouse Jiggler? Close the application first.", 0x24) != 6 {
		return nil
	}
	_, app, _, _, e := paths()
	if e != nil {
		return e
	}
	if e = remove(app); e != nil {
		return fmt.Errorf("close Mouse Jiggler and retry: %w", e)
	}
	self, e := os.Executable()
	if e != nil {
		return e
	}
	b, e := os.ReadFile(self)
	if e != nil {
		return e
	}
	f, e := os.CreateTemp("", "MouseJigglerCleanup-*.exe")
	if e != nil {
		return e
	}
	tmp := f.Name()
	if _, e = f.Write(b); e != nil {
		f.Close()
		_ = remove(tmp)
		return e
	}
	if e = f.Close(); e != nil {
		_ = remove(tmp)
		return e
	}
	c := exec.Command(tmp, "/cleanup", strconv.Itoa(os.Getpid()))
	if e = c.Start(); e != nil {
		_ = remove(tmp)
		return e
	}
	_ = c.Process.Release()
	return nil
}
func cleanup(pid int) error {
	if pid <= 0 {
		return fmt.Errorf("invalid parent process")
	}
	h, _, _ := w.Kernel.NewProc("OpenProcess").Call(0x100000, 0, uintptr(pid))
	if h != 0 {
		r, _, _ := w.Kernel.NewProc("WaitForSingleObject").Call(h, 30000)
		_ = syscall.CloseHandle(syscall.Handle(h))
		if r != 0 {
			return fmt.Errorf("uninstaller did not exit; retry")
		}
	}
	dir, app, setup, link, e := paths()
	if e != nil {
		return e
	}
	for _, p := range []string{app, setup, link} {
		if e = remove(p); e != nil {
			return e
		}
	}
	if e = remove(dir); e != nil {
		return e
	}
	if e = regDelete(); e != nil {
		return e
	}
	msg("Mouse Jiggler removed. A temporary cleanup executable may remain in your Windows Temp folder.", 0x40)
	return nil
}
func main() {
	var e error
	switch {
	case len(os.Args) == 1:
		e = install()
	case len(os.Args) == 2 && os.Args[1] == "/uninstall":
		e = uninstall()
	case len(os.Args) == 3 && os.Args[1] == "/cleanup":
		var p int
		p, e = strconv.Atoi(os.Args[2])
		if e == nil {
			e = cleanup(p)
		}
	default:
		e = fmt.Errorf("unsupported command line")
	}
	if e != nil {
		msg(e.Error(), 0x10)
		os.Exit(1)
	}
}
