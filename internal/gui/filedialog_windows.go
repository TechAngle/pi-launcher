package gui

import (
	"runtime"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

var procGetOpenFileName = windows.NewLazySystemDLL("comdlg32.dll").NewProc("GetOpenFileNameW")

// openFileName is OPENFILENAMEW.
type openFileName struct {
	structSize    uint32
	owner         uintptr
	instance      uintptr
	filter        *uint16
	customFilter  *uint16
	maxCustFilter uint32
	filterIndex   uint32
	file          *uint16
	maxFile       uint32
	fileTitle     *uint16
	maxFileTitle  uint32
	initialDir    *uint16
	title         *uint16
	flags         uint32
	fileOffset    uint16
	fileExtension uint16
	defExt        *uint16
	custData      uintptr
	hook          uintptr
	templateName  *uint16
	reserved      uintptr
	reserved2     uint32
	flagsEx       uint32
}

const (
	ofnFileMustExist = 0x00001000
	ofnPathMustExist = 0x00000800
	ofnNoChangeDir   = 0x00000008
	ofnExplorer      = 0x00080000
)

// pickFile shows the Windows "Open" dialog and returns the chosen file, or
// "" when cancelled. filter is "Name|*.ext;*.ext2". It blocks, so call it
// from a goroutine.
func pickFile(title, filter string) string {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	windows.CoInitializeEx(0, windows.COINIT_APARTMENTTHREADED)
	defer windows.CoUninitialize()

	f := []uint16{}
	for _, part := range strings.Split(filter, "|") {
		u, _ := windows.UTF16FromString(part)
		f = append(f, u...) // keeps each part's NUL
	}
	f = append(f, 0)
	buf := make([]uint16, 32768)
	t, _ := windows.UTF16PtrFromString(title)
	ofn := openFileName{
		filter:  &f[0],
		file:    &buf[0],
		maxFile: uint32(len(buf)),
		title:   t,
		flags:   ofnFileMustExist | ofnPathMustExist | ofnNoChangeDir | ofnExplorer,
	}
	ofn.structSize = uint32(unsafe.Sizeof(ofn))
	if r, _, _ := procGetOpenFileName.Call(uintptr(unsafe.Pointer(&ofn))); r == 0 {
		return ""
	}
	return windows.UTF16ToString(buf)
}

const canPickFile = true
