//go:build !windows && !(darwin && !ios)

package app

import "github.com/egoist/mygo"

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
	w.SetAlwaysOnTop(layer == BoardLayerTop)
}

func setNativeWindowBottom(_ uintptr, _ bool) {}

func startNativeWindowDrag(_ uintptr) bool { return false }

func startNativeWindowResize(_ uintptr, _ int) bool { return false }
