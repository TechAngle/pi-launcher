//go:build windows

package overlay

import (
	"errors"
	"fmt"
	"image"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"
	"syscall"
	"time"
	"unsafe"

	"github.com/nicksnyder/go-i18n/v2/i18n"
	"golang.org/x/sys/windows"

	"pi/internal/applog"
	"pi/internal/config"
	"pi/internal/logs"
)

var (
	user32   = windows.NewLazySystemDLL("user32.dll")
	gdi32    = windows.NewLazySystemDLL("gdi32.dll")
	kernel32 = windows.NewLazySystemDLL("kernel32.dll")

	pRegisterClassExW             = user32.NewProc("RegisterClassExW")
	pCreateWindowExW              = user32.NewProc("CreateWindowExW")
	pDefWindowProcW               = user32.NewProc("DefWindowProcW")
	pGetMessageW                  = user32.NewProc("GetMessageW")
	pTranslateMessage             = user32.NewProc("TranslateMessage")
	pDispatchMessageW             = user32.NewProc("DispatchMessageW")
	pSetTimer                     = user32.NewProc("SetTimer")
	pShowWindow                   = user32.NewProc("ShowWindow")
	pSetWindowPos                 = user32.NewProc("SetWindowPos")
	pUpdateLayeredWindow          = user32.NewProc("UpdateLayeredWindow")
	pGetDC                        = user32.NewProc("GetDC")
	pReleaseDC                    = user32.NewProc("ReleaseDC")
	pRegisterHotKey               = user32.NewProc("RegisterHotKey")
	pUnregisterHotKey             = user32.NewProc("UnregisterHotKey")
	pGetForegroundWindow          = user32.NewProc("GetForegroundWindow")
	pSetForegroundWindow          = user32.NewProc("SetForegroundWindow")
	pGetWindowThreadProcessId     = user32.NewProc("GetWindowThreadProcessId")
	pGetClientRect                = user32.NewProc("GetClientRect")
	pGetWindowRect                = user32.NewProc("GetWindowRect")
	pClientToScreen               = user32.NewProc("ClientToScreen")
	pIsIconic                     = user32.NewProc("IsIconic")
	pGetWindowLongW               = user32.NewProc("GetWindowLongW")
	pSetWindowLongW               = user32.NewProc("SetWindowLongW")
	pGetDpiForWindow              = user32.NewProc("GetDpiForWindow")
	pSetThreadDpiAwarenessContext = user32.NewProc("SetThreadDpiAwarenessContext")
	pMonitorFromWindow            = user32.NewProc("MonitorFromWindow")
	pGetMonitorInfoW              = user32.NewProc("GetMonitorInfoW")
	pLoadCursorW                  = user32.NewProc("LoadCursorW")
	pSetCursor                    = user32.NewProc("SetCursor")
	pCreateCompatibleDC           = gdi32.NewProc("CreateCompatibleDC")
	pCreateDIBSection             = gdi32.NewProc("CreateDIBSection")
	pSelectObject                 = gdi32.NewProc("SelectObject")
	pDeleteObject                 = gdi32.NewProc("DeleteObject")
	pDeleteDC                     = gdi32.NewProc("DeleteDC")
	pK32GetProcessMemoryInfo      = kernel32.NewProc("K32GetProcessMemoryInfo")
	pGetModuleHandleW             = kernel32.NewProc("GetModuleHandleW")
)

const (
	wsPopup         = 0x80000000
	wsCaption       = 0x00C00000
	wsExLayered     = 0x00080000
	wsExTopmost     = 0x00000008
	wsExToolWindow  = 0x00000080
	wsExNoActivate  = 0x08000000
	wsExTransparent = 0x00000020
	gwlStyle        = -16
	gwlExStyle      = -20

	swHide           = 0
	swShowNoActivate = 4
	swpNoSize        = 0x0001
	swpNoMove        = 0x0002
	swpNoActivate    = 0x0010
	swpFrameChanged  = 0x0020
	hwndTopmost      = ^uintptr(0) // (HWND)-1

	wmTimer         = 0x0113
	wmHotkey        = 0x0312
	wmKeyDown       = 0x0100
	wmMouseMove     = 0x0200
	wmLButtonDown   = 0x0201
	wmSetCursor     = 0x0020
	wmMouseActivate = 0x0021
	maNoActivate    = 3

	modShift    = 0x0004
	modNoRepeat = 0x4000
	vkF1        = 0x70
	vkEscape    = 0x1B
	hotkeyID    = 1

	ulwAlpha    = 2
	acSrcAlpha  = 1
	idcArrow    = 32512
	monitorNear = 2

	// DPI_AWARENESS_CONTEXT_PER_MONITOR_AWARE_V2: this thread's windows are
	// drawn sharp at any scale; the rest of the launcher is unaffected
	dpiPerMonitorV2 = ^uintptr(3) // (DPI_AWARENESS_CONTEXT)-4
)

type point struct{ X, Y int32 }
type rect struct{ Left, Top, Right, Bottom int32 }

type msg struct {
	Hwnd    uintptr
	Message uint32
	WParam  uintptr
	LParam  uintptr
	Time    uint32
	Pt      point
	Private uint32
}

type wndClassEx struct {
	Size       uint32
	Style      uint32
	WndProc    uintptr
	ClsExtra   int32
	WndExtra   int32
	Instance   uintptr
	Icon       uintptr
	Cursor     uintptr
	Background uintptr
	MenuName   *uint16
	ClassName  *uint16
	IconSm     uintptr
}

type bitmapInfoHeader struct {
	Size          uint32
	Width         int32
	Height        int32
	Planes        uint16
	BitCount      uint16
	Compression   uint32
	SizeImage     uint32
	XPelsPerMeter int32
	YPelsPerMeter int32
	ClrUsed       uint32
	ClrImportant  uint32
}

type monitorInfo struct {
	Size    uint32
	Monitor rect
	Work    rect
	Flags   uint32
}

type memCounters struct {
	Cb                         uint32
	PageFaultCount             uint32
	PeakWorkingSetSize         uintptr
	WorkingSetSize             uintptr
	QuotaPeakPagedPoolUsage    uintptr
	QuotaPagedPoolUsage        uintptr
	QuotaPeakNonPagedPoolUsage uintptr
	QuotaNonPagedPoolUsage     uintptr
	PagefileUsage              uintptr
	PeakPagefileUsage          uintptr
}

type mode int

const (
	hidden mode = iota
	toasting
	panelOpen
)

// ui lives on one locked OS thread: the window, its message loop and all of
// this state belong to it.
type ui struct {
	hwnd   uintptr
	fonts  *fontSet
	mode   mode
	hotkey bool
	arrow  uintptr

	// the game in front, or the one the panel belongs to
	game    tracked
	gameWnd uintptr

	toastUntil time.Time
	hello      map[int]bool // pids that were told about Shift+F1

	noActivate bool // fullscreen: the game keeps the focus
	scale      float64
	lay        panelLayout
	hover      int
	armedUntil time.Time
	lastDraw   time.Time
}

var theUI *ui

func run() {
	defer applog.Recover("overlay")
	runtime.LockOSThread()
	pSetThreadDpiAwarenessContext.Call(dpiPerMonitorV2) // fails quietly before Windows 10 1607
	u := &ui{fonts: loadFonts(), hover: -1, hello: map[int]bool{}}
	theUI = u
	if err := u.create(); err != nil {
		slog.Error("overlay: window", "err", err)
		return
	}
	slog.Info("overlay started")
	var m msg
	for {
		r, _, _ := pGetMessageW.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(r) <= 0 {
			return
		}
		pTranslateMessage.Call(uintptr(unsafe.Pointer(&m)))
		pDispatchMessageW.Call(uintptr(unsafe.Pointer(&m)))
	}
}

func (u *ui) create() error {
	inst, _, _ := pGetModuleHandleW.Call(0)
	cls, _ := syscall.UTF16PtrFromString("PILauncherOverlay")
	u.arrow, _, _ = pLoadCursorW.Call(0, idcArrow)
	wc := wndClassEx{WndProc: windows.NewCallback(wndProc), Instance: inst, ClassName: cls, Cursor: u.arrow}
	wc.Size = uint32(unsafe.Sizeof(wc))
	if r, _, err := pRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc))); r == 0 {
		return err
	}
	title, _ := syscall.UTF16PtrFromString("PI Launcher overlay")
	h, _, err := pCreateWindowExW.Call(wsExLayered|wsExTopmost|wsExToolWindow|wsExNoActivate|wsExTransparent,
		uintptr(unsafe.Pointer(cls)), uintptr(unsafe.Pointer(title)), wsPopup, 0, 0, 1, 1, 0, 0, inst, 0)
	if h == 0 {
		return err
	}
	u.hwnd = h
	pSetTimer.Call(h, 1, 150, 0)
	return nil
}

func wndProc(hwnd, m, wp, lp uintptr) uintptr {
	u := theUI
	if u == nil || u.hwnd == 0 {
		r, _, _ := pDefWindowProcW.Call(hwnd, m, wp, lp)
		return r
	}
	switch m {
	case wmTimer:
		u.tick()
		return 0
	case wmHotkey:
		if u.mode == panelOpen {
			u.closePanel(true)
		} else if t, w := u.front(); w != 0 {
			u.openPanel(t, w)
		}
		return 0
	case wmKeyDown:
		if wp == vkEscape && u.mode == panelOpen {
			u.closePanel(true)
		}
		return 0
	case wmMouseActivate:
		if u.noActivate || u.mode != panelOpen {
			return maNoActivate
		}
	case wmSetCursor:
		pSetCursor.Call(u.arrow)
		return 1
	case wmMouseMove:
		if u.mode == panelOpen {
			if h := u.hit(lp); h != u.hover {
				u.hover = h
				u.drawPanel()
			}
		}
		return 0
	case wmLButtonDown:
		if u.mode == panelOpen {
			u.click(lp)
		}
		return 0
	}
	r, _, _ := pDefWindowProcW.Call(hwnd, m, wp, lp)
	return r
}

func windowPID(h uintptr) int {
	var pid uint32
	pGetWindowThreadProcessId.Call(h, uintptr(unsafe.Pointer(&pid)))
	return int(pid)
}

// front returns the game whose window is in front, if any.
func (u *ui) front() (tracked, uintptr) {
	fg, _, _ := pGetForegroundWindow.Call()
	if fg == 0 || fg == u.hwnd {
		return tracked{}, 0
	}
	if r, _, _ := pIsIconic.Call(fg); r != 0 {
		return tracked{}, 0
	}
	pid := windowPID(fg)
	for _, t := range snapshot() {
		if t.g.PID() == pid {
			return t, fg
		}
	}
	return tracked{}, 0
}

// gameInFront reports whether a tracked game's window is the active one.
func gameInFront() bool {
	fg, _, _ := pGetForegroundWindow.Call()
	if fg == 0 {
		return false
	}
	pid := windowPID(fg)
	for _, t := range snapshot() {
		if t.g.PID() == pid {
			return true
		}
	}
	return false
}

func alive(g Game) bool {
	for _, t := range snapshot() {
		if t.g == g {
			return true
		}
	}
	return false
}

func (u *ui) tick() {
	enabled := !config.Get().NoOverlay
	t, fg := u.front()
	now := time.Now()

	if u.mode == panelOpen {
		cur, _, _ := pGetForegroundWindow.Call()
		switch {
		case !enabled || !alive(u.game.g):
			u.closePanel(false)
		case cur != u.hwnd && cur != u.gameWnd:
			u.closePanel(false) // switched to another program
		default:
			if now.Sub(u.lastDraw) >= time.Second || (!u.armedUntil.IsZero() && now.After(u.armedUntil)) {
				if now.After(u.armedUntil) {
					u.armedUntil = time.Time{}
				}
				u.place()
				u.drawPanel()
			}
		}
	}

	u.setHotkey(enabled && (fg != 0 || u.mode == panelOpen))
	if u.mode == panelOpen {
		return
	}
	if u.mode == toasting && (now.After(u.toastUntil) || fg == 0) {
		u.hide()
	}
	if fg == 0 || !enabled {
		return
	}
	u.game, u.gameWnd = t, fg
	if u.mode == hidden {
		if !u.hello[t.g.PID()] && u.hotkey {
			u.hello[t.g.PID()] = u.showToast(text(t.text, "overlay.hello", nil), false)
		} else if n, ok := nextNotice(); ok {
			u.showToast(n.msg, n.isErr)
		}
	}
}

func text(t Text, id string, args map[string]any) string {
	return t(&i18n.LocalizeConfig{MessageID: id, TemplateData: args})
}

func (u *ui) setHotkey(on bool) {
	if on == u.hotkey {
		return
	}
	if on {
		if r, _, err := pRegisterHotKey.Call(u.hwnd, hotkeyID, modShift|modNoRepeat, vkF1); r == 0 {
			slog.Warn("overlay: Shift+F1 is taken by another program", "err", err)
			return
		}
	} else {
		pUnregisterHotKey.Call(u.hwnd, hotkeyID)
	}
	u.hotkey = on
}

// gameRect is the game's client area on the screen, and its scale.
func (u *ui) gameRect() (rect, float64) {
	var r rect
	pGetClientRect.Call(u.gameWnd, uintptr(unsafe.Pointer(&r)))
	p := point{}
	pClientToScreen.Call(u.gameWnd, uintptr(unsafe.Pointer(&p)))
	r.Left, r.Top, r.Right, r.Bottom = p.X, p.Y, p.X+r.Right, p.Y+r.Bottom
	scale := 1.0
	if dpi, _, _ := pGetDpiForWindow.Call(u.gameWnd); dpi > 0 {
		scale = float64(dpi) / 96
	}
	return r, scale
}

// fullscreen: the game covers its monitor and has no title bar.
func (u *ui) fullscreen() bool {
	style, _, _ := pGetWindowLongW.Call(u.gameWnd, uintptr(gwlStyleArg()))
	var wr rect
	pGetWindowRect.Call(u.gameWnd, uintptr(unsafe.Pointer(&wr)))
	mon, _, _ := pMonitorFromWindow.Call(u.gameWnd, monitorNear)
	mi := monitorInfo{}
	mi.Size = uint32(unsafe.Sizeof(mi))
	pGetMonitorInfoW.Call(mon, uintptr(unsafe.Pointer(&mi)))
	return uint32(style)&wsCaption == 0 && wr == mi.Monitor
}

func gwlStyleArg() int32   { return gwlStyle }
func gwlExStyleArg() int32 { return gwlExStyle }

func (u *ui) setExStyle(s uintptr) {
	pSetWindowLongW.Call(u.hwnd, uintptr(gwlExStyleArg()), s)
	pSetWindowPos.Call(u.hwnd, hwndTopmost, 0, 0, 0, 0, swpNoMove|swpNoSize|swpNoActivate|swpFrameChanged)
}

func (u *ui) hide() {
	pShowWindow.Call(u.hwnd, swHide)
	u.mode = hidden
}

// showToast reports whether the notice could be shown.
func (u *ui) showToast(msg string, isErr bool) bool {
	r, scale := u.gameRect()
	img := u.fonts.toast(scale, msg, isErr)
	if r.Right-r.Left < int32(img.Bounds().Dx())+40 {
		return false // the window is too small (still starting)
	}
	u.setExStyle(wsExLayered | wsExTopmost | wsExToolWindow | wsExNoActivate | wsExTransparent)
	m := int32(16 * scale)
	u.present(img, point{r.Right - int32(img.Bounds().Dx()) - m, r.Top + m})
	pShowWindow.Call(u.hwnd, swShowNoActivate)
	pSetWindowPos.Call(u.hwnd, hwndTopmost, 0, 0, 0, 0, swpNoMove|swpNoSize|swpNoActivate)
	u.mode, u.toastUntil = toasting, time.Now().Add(4*time.Second)
	return true
}

func (u *ui) openPanel(t tracked, gameWnd uintptr) {
	u.game, u.gameWnd = t, gameWnd
	u.noActivate = u.fullscreen()
	u.hover, u.armedUntil = -1, time.Time{}
	ex := uintptr(wsExLayered | wsExTopmost | wsExToolWindow)
	if u.noActivate {
		ex |= wsExNoActivate
	}
	u.setExStyle(ex)
	u.mode = panelOpen
	u.place()
	u.drawPanel()
	pShowWindow.Call(u.hwnd, swShowNoActivate)
	pSetWindowPos.Call(u.hwnd, hwndTopmost, 0, 0, 0, 0, swpNoMove|swpNoSize|swpNoActivate)
	if !u.noActivate {
		// the game loses the focus: Minecraft pauses and frees the mouse
		pSetForegroundWindow.Call(u.hwnd)
	}
}

func (u *ui) closePanel(refocus bool) {
	u.hide()
	if refocus && !u.noActivate {
		pSetForegroundWindow.Call(u.gameWnd)
	}
}

// place follows the game window's scale (it may move to another monitor).
func (u *ui) place() { _, u.scale = u.gameRect() }

func (u *ui) drawPanel() {
	r, _ := u.gameRect()
	w, h := int(r.Right-r.Left), int(r.Bottom-r.Top)
	if w < 100 || h < 100 {
		return
	}
	g, t := u.game.g, u.game.text
	v := panelView{
		Name:        g.Name(),
		Status:      g.Status(),
		PlayedLabel: text(t, "overlay.played", nil),
		Played:      formatPlayed(time.Since(g.Started())),
		MemoryLabel: text(t, "overlay.memory", map[string]any{"Max": gb(int64(g.MaxMemoryMB()) << 20)}),
		Memory:      gb(memoryOf(g.PID())),
		Clock:       time.Now().Format("15:04"),
		Hover:       u.hover,
		Armed:       !u.armedUntil.IsZero(),
		Hint:        text(t, "overlay.hint", nil),
	}
	if u.noActivate {
		v.Hint = text(t, "overlay.hintFullscreen", nil)
	}
	for i, id := range [nButtons]string{"overlay.screenshots", "overlay.folder", "overlay.log", "overlay.stop"} {
		v.Buttons[i] = text(t, id, nil)
	}
	if v.Armed {
		v.Buttons[btnStop] = text(t, "overlay.stopConfirm", nil)
	}
	img, lay := u.fonts.panel(w, h, u.scale, v)
	u.lay = lay
	u.present(img, point{r.Left, r.Top})
	u.lastDraw = time.Now()
}

func gb(b int64) string {
	if b <= 0 {
		return "—"
	}
	return fmt.Sprintf("%.1f GB", float64(b)/(1<<30))
}

func memoryOf(pid int) int64 {
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION|windows.PROCESS_VM_READ, false, uint32(pid))
	if err != nil {
		return 0
	}
	defer windows.CloseHandle(h)
	var pmc memCounters
	pmc.Cb = uint32(unsafe.Sizeof(pmc))
	if r, _, _ := pK32GetProcessMemoryInfo.Call(uintptr(h), uintptr(unsafe.Pointer(&pmc)), uintptr(pmc.Cb)); r == 0 {
		return 0
	}
	return int64(pmc.WorkingSetSize)
}

func lparamPoint(lp uintptr) image.Point {
	return image.Pt(int(int16(lp&0xffff)), int(int16((lp>>16)&0xffff)))
}

func (u *ui) hit(lp uintptr) int {
	p := lparamPoint(lp)
	for i, r := range u.lay.buttons {
		if p.In(r) {
			return i
		}
	}
	return -1
}

func (u *ui) click(lp uintptr) {
	b := u.hit(lp)
	g := u.game.g
	var err error
	switch b {
	case -1:
		if !lparamPoint(lp).In(u.lay.card) {
			u.closePanel(true) // a click next to the card
		}
		return
	case btnScreenshots:
		dir := filepath.Join(g.Folder(), "screenshots")
		os.MkdirAll(dir, 0o755)
		err = logs.OpenDefault(dir)
	case btnFolder:
		err = logs.OpenDefault(g.Folder())
	case btnLog:
		err = logs.OpenInEditor(g.LogPath())
	case btnStop:
		if u.armedUntil.IsZero() {
			u.armedUntil = time.Now().Add(3 * time.Second)
			u.drawPanel()
			return
		}
		slog.Info("overlay: stopping the game", "instance", g.Name())
		g.Stop()
		u.closePanel(false)
		return
	}
	if err != nil {
		slog.Warn("overlay: open failed", "err", err)
	}
	u.closePanel(false) // the folder or editor comes to the front
}

// present shows img (premultiplied RGBA) as the window's picture at pos.
func (u *ui) present(img *image.RGBA, pos point) error {
	w, h := img.Bounds().Dx(), img.Bounds().Dy()
	screen, _, _ := pGetDC.Call(0)
	defer pReleaseDC.Call(0, screen)
	mem, _, _ := pCreateCompatibleDC.Call(screen)
	defer pDeleteDC.Call(mem)
	bi := bitmapInfoHeader{Width: int32(w), Height: -int32(h), Planes: 1, BitCount: 32}
	bi.Size = uint32(unsafe.Sizeof(bi))
	var bits unsafe.Pointer
	bmp, _, _ := pCreateDIBSection.Call(mem, uintptr(unsafe.Pointer(&bi)), 0, uintptr(unsafe.Pointer(&bits)), 0, 0)
	if bmp == 0 {
		return errors.New("overlay: CreateDIBSection failed")
	}
	defer pDeleteObject.Call(bmp)
	old, _, _ := pSelectObject.Call(mem, bmp)
	defer pSelectObject.Call(mem, old)

	dst := unsafe.Slice((*byte)(bits), w*h*4)
	src := img.Pix
	for i := 0; i < len(dst); i += 4 { // RGBA → BGRA, both premultiplied
		dst[i], dst[i+1], dst[i+2], dst[i+3] = src[i+2], src[i+1], src[i], src[i+3]
	}
	size := point{int32(w), int32(h)}
	zero := point{}
	blend := [4]byte{0, 0, 255, acSrcAlpha} // AC_SRC_OVER, 0, opaque, per-pixel alpha
	if r, _, err := pUpdateLayeredWindow.Call(u.hwnd, screen, uintptr(unsafe.Pointer(&pos)), uintptr(unsafe.Pointer(&size)),
		mem, uintptr(unsafe.Pointer(&zero)), 0, uintptr(unsafe.Pointer(&blend)), ulwAlpha); r == 0 {
		slog.Warn("overlay: UpdateLayeredWindow", "err", err)
		return err
	}
	return nil
}
