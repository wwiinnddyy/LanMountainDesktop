//go:build !windows

package app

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

func setNativeWindowBottom(_ uintptr, _ bool) {}

func startNativeWindowDrag(_ uintptr) bool { return false }

func startNativeWindowResize(_ uintptr, _ int) bool { return false }
