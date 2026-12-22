//go:build windows

package app

import (
	"syscall"
	"unsafe"

	"github.com/egoist/mygo"
)

type iTaskbarList2Vtbl struct {
	queryInterface       uintptr
	addRef               uintptr
	release              uintptr
	hrInit               uintptr
	addTab               uintptr
	deleteTab            uintptr
	activateTab          uintptr
	setActiveAlt         uintptr
	markFullscreenWindow uintptr
}

type iTaskbarList2 struct {
	vtbl *iTaskbarList2Vtbl
}

type winRect struct {
	Left, Top, Right, Bottom int32
}

type winMonitorInfo struct {
	cbSize    uint32
	rcMonitor winRect
	rcWork    winRect
	dwFlags   uint32
}

var (
	ole32CoInitializeEx   = syscall.NewLazyDLL("ole32.dll").NewProc("CoInitializeEx")
	ole32CoCreateInstance = syscall.NewLazyDLL("ole32.dll").NewProc("CoCreateInstance")
	user32MonitorFromWin  = syscall.NewLazyDLL("user32.dll").NewProc("MonitorFromWindow")
	user32GetMonitorInfoW = syscall.NewLazyDLL("user32.dll").NewProc("GetMonitorInfoW")

	// CLSID_TaskbarList: {56FDF344-FD6D-11D0-958A-006097C9A090}
	clsidTaskbarList = winGUID{
		Data1: 0x56fdf344,
		Data2: 0xfd6d,
		Data3: 0x11d0,
		Data4: [8]byte{0x95, 0x8a, 0x00, 0x60, 0x97, 0xc9, 0xa0, 0x90},
	}

	// IID_ITaskbarList2: {602D4995-B13A-429B-A66E-1935E44F4317}
	iidITaskbarList2 = winGUID{
		Data1: 0x602d4995,
		Data2: 0xb13a,
		Data3: 0x429b,
		Data4: [8]byte{0xa6, 0x6e, 0x19, 0x35, 0xe4, 0x4f, 0x43, 0x17},
	}
)

const (
	winCOINITApartmentThreaded = 0x2
	winCLSCTXInprocServer      = 0x1
	winMonitorDefaultToNearest = 2
	winHWNDTop                 = uintptr(0)
	winSWPShowWindow           = 0x0040
	winSWPFrameChanged         = 0x0020
)

func setDesktopFullscreenMark(hwnd uintptr, fullscreen bool) bool {
	if hwnd == 0 {
		return false
	}
	// Ensure COM is initialized on the calling thread (ignore RPC_E_CHANGED_MODE).
	_, _, _ = ole32CoInitializeEx.Call(0, winCOINITApartmentThreaded)

	var tbl *iTaskbarList2
	hr, _, _ := ole32CoCreateInstance.Call(
		uintptr(unsafe.Pointer(&clsidTaskbarList)),
		0,
		winCLSCTXInprocServer,
		uintptr(unsafe.Pointer(&iidITaskbarList2)),
		uintptr(unsafe.Pointer(&tbl)),
	)
	if hr != 0 || tbl == nil || tbl.vtbl == nil {
		return false
	}
	defer syscall.SyscallN(tbl.vtbl.release, uintptr(unsafe.Pointer(tbl)))
	hrInit, _, _ := syscall.SyscallN(tbl.vtbl.hrInit, uintptr(unsafe.Pointer(tbl)))
	if hrInit != 0 {
		return false
	}
	flag := uintptr(0)
	if fullscreen {
		flag = 1
	}
	hrMark, _, _ := syscall.SyscallN(tbl.vtbl.markFullscreenWindow, uintptr(unsafe.Pointer(tbl)), hwnd, flag)
	return hrMark == 0
}

// applyDesktopFullscreenCover instructs Windows Explorer to treat hwnd as a
// true fullscreen surface via ITaskbarList2::MarkFullscreenWindow and stretches
// it cleanly over the entire monitor rect (including the taskbar band) so the
// Desktop Mode Dock is never obscured. Unlike hiding Shell_TrayWnd globally,
// Alt+Tab, Start, and auxiliary settings windows continue working normally.
func applyDesktopFullscreenCover(w *mygo.Window, fullscreen bool) bool {
	if w == nil || w.IsDestroyed() {
		return false
	}
	hwnd := w.NativeHandle()
	if hwnd == 0 {
		return false
	}
	ok := setDesktopFullscreenMark(hwnd, fullscreen)
	if !fullscreen {
		return ok
	}

	// Ensure the window physically spans the full monitor rect (not just WorkArea).
	hMon, _, _ := user32MonitorFromWin.Call(hwnd, winMonitorDefaultToNearest)
	if hMon != 0 {
		var mi winMonitorInfo
		mi.cbSize = uint32(unsafe.Sizeof(mi))
		if ret, _, _ := user32GetMonitorInfoW.Call(hMon, uintptr(unsafe.Pointer(&mi))); ret != 0 {
			mw := uintptr(mi.rcMonitor.Right - mi.rcMonitor.Left)
			mh := uintptr(mi.rcMonitor.Bottom - mi.rcMonitor.Top)
			if mw > 0 && mh > 0 {
				_, _, _ = user32SetWindowPos.Call(
					hwnd,
					winHWNDTop,
					uintptr(int64(mi.rcMonitor.Left)),
					uintptr(int64(mi.rcMonitor.Top)),
					mw,
					mh,
					winSWPFrameChanged|winSWPShowWindow,
				)
			}
		}
	}
	return ok
}
