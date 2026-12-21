//go:build windows

package app

import (
	"syscall"

	"github.com/egoist/mygo"
)

var (
	user32SetWindowPos   = syscall.NewLazyDLL("user32.dll").NewProc("SetWindowPos")
	user32ReleaseCapture = syscall.NewLazyDLL("user32.dll").NewProc("ReleaseCapture")
	user32SendMessageW   = syscall.NewLazyDLL("user32.dll").NewProc("SendMessageW")
)

const (
	winHWNDNotTopMost = ^uintptr(1) // (HWND)-2
	winHWNDBottom     = uintptr(1)  // (HWND)1
	winSWPNoSize      = 0x0001
	winSWPNoMove      = 0x0002
	winSWPNoActivate  = 0x0010

	winWMNCLButtonDown = 0x00A1
	winHTCaption       = 2
	winHTLeft          = 10
	winHTRight         = 11
	winHTTop           = 12
	winHTTopLeft       = 13
	winHTTopRight      = 14
	winHTBottom        = 15
	winHTBottomLeft    = 16
	winHTBottomRight   = 17
)

// Native window resize edge codes used by board adjust handles.
const (
	boardResizeNone = iota
	boardResizeLeft
	boardResizeRight
	boardResizeTop
	boardResizeBottom
	boardResizeTopLeft
	boardResizeTopRight
	boardResizeBottomLeft
	boardResizeBottomRight
)

func applyNativeBoardLayer(w *mygo.Window, layer BoardLayer) {
	if w == nil {
		return
	}
	hwnd := w.NativeHandle()
	switch layer {
	case BoardLayerTop:
		setNativeWindowBottom(hwnd, false)
		w.SetAlwaysOnTop(true)
	case BoardLayerBottom:
		w.SetAlwaysOnTop(false)
		setNativeWindowBottom(hwnd, true)
	default:
		w.SetAlwaysOnTop(false)
		setNativeWindowBottom(hwnd, false)
	}
}

// setNativeWindowBottom places hwnd directly behind normal application windows
// (HWND_BOTTOM) when bottom is true, or restores standard Z-order (HWND_NOTOPMOST).
func setNativeWindowBottom(hwnd uintptr, bottom bool) {
	if hwnd == 0 {
		return
	}
	after := winHWNDNotTopMost
	if bottom {
		after = winHWNDBottom
	}
	_, _, _ = user32SetWindowPos.Call(hwnd, after, 0, 0, 0, 0, winSWPNoMove|winSWPNoSize|winSWPNoActivate)
}

// startNativeWindowDrag hands window repositioning off to Windows' native
// compositor drag loop (WM_NCLBUTTONDOWN / HTCAPTION) for silky 120Hz tracking,
// zero feedback jitter, proper DPI scaling, and Aero Snap support.
func startNativeWindowDrag(hwnd uintptr) bool {
	if hwnd == 0 {
		return false
	}
	_, _, _ = user32ReleaseCapture.Call()
	_, _, _ = user32SendMessageW.Call(hwnd, winWMNCLButtonDown, winHTCaption, 0)
	return true
}

// startNativeWindowResize hands window resizing from edge/corner grips directly
// to Windows' native sizing loop so the frameless Board resizes at full refresh rate.
func startNativeWindowResize(hwnd uintptr, edge int) bool {
	if hwnd == 0 {
		return false
	}
	var ht uintptr
	switch edge {
	case boardResizeLeft:
		ht = winHTLeft
	case boardResizeRight:
		ht = winHTRight
	case boardResizeTop:
		ht = winHTTop
	case boardResizeBottom:
		ht = winHTBottom
	case boardResizeTopLeft:
		ht = winHTTopLeft
	case boardResizeTopRight:
		ht = winHTTopRight
	case boardResizeBottomLeft:
		ht = winHTBottomLeft
	case boardResizeBottomRight:
		ht = winHTBottomRight
	default:
		return false
	}
	_, _, _ = user32ReleaseCapture.Call()
	_, _, _ = user32SendMessageW.Call(hwnd, winWMNCLButtonDown, ht, 0)
	return true
}
