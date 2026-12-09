package win

import (
	"fmt"
	"os"
	"path/filepath"
	"syscall"
	"unsafe"
)

var User = SystemDLL("user32.dll")
var Kernel = SystemDLL("kernel32.dll")
var Shell = SystemDLL("shell32.dll")
var Advapi = SystemDLL("advapi32.dll")

func SystemDLL(name string) *syscall.LazyDLL {
	root := os.Getenv("SystemRoot")
	if root == "" {
		panic("SystemRoot unavailable")
	}
	return syscall.NewLazyDLL(filepath.Join(root, "System32", name))
}

func W(s string) *uint16 {
	p, e := syscall.UTF16PtrFromString(s)
	if e != nil {
		panic(e)
	}
	return p
}

func Message(owner uintptr, text, title string, flags uintptr) uintptr {
	r, _, _ := User.NewProc("MessageBoxW").Call(owner, uintptr(unsafe.Pointer(W(text))), uintptr(unsafe.Pointer(W(title))), flags)
	return r
}
func Error(op string, e error) error { return fmt.Errorf("%s: %v", op, e) }
