//go:build windows

package winicon

import (
	"os"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	user32   = windows.NewLazySystemDLL("user32.dll")
	kernel32 = windows.NewLazySystemDLL("kernel32.dll")

	pLoadImageW               = user32.NewProc("LoadImageW")
	pGetSystemMetrics         = user32.NewProc("GetSystemMetrics")
	pSendMessageW             = user32.NewProc("SendMessageW")
	pEnumWindows              = user32.NewProc("EnumWindows")
	pGetWindowThreadProcessId = user32.NewProc("GetWindowThreadProcessId")
	pGetClassNameW            = user32.NewProc("GetClassNameW")
	pGetModuleHandleW         = kernel32.NewProc("GetModuleHandleW")
)

const (
	imageIcon  = 1
	smCxIcon   = 11
	smCyIcon   = 12
	smCxSmIcon = 49
	smCySmIcon = 50
	wmSetIcon  = 0x0080
	iconSmall  = 0
	iconBig    = 1
)

// load returns the exe's "APP" icon at the size of system metrics cx, cy
// (0 if the exe has none, e.g. under go test).
func load(cx, cy uintptr) uintptr {
	inst, _, _ := pGetModuleHandleW.Call(0)
	name, _ := syscall.UTF16PtrFromString("APP")
	w, _, _ := pGetSystemMetrics.Call(cx)
	h, _, _ := pGetSystemMetrics.Call(cy)
	icon, _, _ := pLoadImageW.Call(inst, uintptr(unsafe.Pointer(name)), imageIcon, w, h, 0)
	return icon
}

// Set gives window hwnd the launcher's icon (title bar, taskbar, Alt+Tab).
func Set(hwnd uintptr) bool {
	big, small := load(smCxIcon, smCyIcon), load(smCxSmIcon, smCySmIcon)
	if hwnd == 0 || big == 0 {
		return false
	}
	pSendMessageW.Call(hwnd, wmSetIcon, iconBig, big)
	pSendMessageW.Call(hwnd, wmSetIcon, iconSmall, small)
	return true
}

var (
	findClass string
	found     uintptr
	enumProc  = windows.NewCallback(func(hwnd, _ uintptr) uintptr {
		var pid uint32
		pGetWindowThreadProcessId.Call(hwnd, uintptr(unsafe.Pointer(&pid)))
		if int(pid) != os.Getpid() {
			return 1
		}
		buf := make([]uint16, 64)
		pGetClassNameW.Call(hwnd, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
		if syscall.UTF16ToString(buf) == findClass {
			found = hwnd
			return 0
		}
		return 1
	})
)

// SetWhenOpen waits (up to 10 s) for this process' first window of the
// given class to appear and gives it the icon. It returns at once.
func SetWhenOpen(class string) {
	go func() {
		for range 100 {
			time.Sleep(100 * time.Millisecond)
			findClass, found = class, 0
			pEnumWindows.Call(enumProc, 0)
			if found != 0 {
				Set(found)
				return
			}
		}
	}()
}
