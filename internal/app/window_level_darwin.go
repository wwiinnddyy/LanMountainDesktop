//go:build darwin && !ios

package app

import (
	"sync"

	"github.com/ebitengine/purego/objc"
	"github.com/egoist/mygo"
)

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

var (
	darwinWinSelOnce            sync.Once
	selWinLevel                 objc.SEL
	selWinSetLevel              objc.SEL
	selWinCollectionBehavior    objc.SEL
	selWinSetCollectionBehavior objc.SEL
	selWinSetHidesOnDeactivate  objc.SEL
	selWinOrderBack             objc.SEL
	selWinOrderFrontRegardless  objc.SEL
)

func initDarwinWinSelectors() {
	darwinWinSelOnce.Do(func() {
		selWinLevel = objc.RegisterName("level")
		selWinSetLevel = objc.RegisterName("setLevel:")
		selWinCollectionBehavior = objc.RegisterName("collectionBehavior")
		selWinSetCollectionBehavior = objc.RegisterName("setCollectionBehavior:")
		selWinSetHidesOnDeactivate = objc.RegisterName("setHidesOnDeactivate:")
		selWinOrderBack = objc.RegisterName("orderBack:")
		selWinOrderFrontRegardless = objc.RegisterName("orderFrontRegardless")
	})
}

// applyNativeBoardLayer sets Board Mode's macOS NSWindow Z-order strictly on
// the Cocoa main thread in sequence with mygo's SetAlwaysOnTop so w.onTop and
// AppKit's actual window level never disagree or race:
//   - BoardLayerTop:    NSFloatingWindowLevel (3), hidesOnDeactivate=NO, raises above normal apps.
//   - BoardLayerBottom: kCGNormalWindowLevel - 1 (-1), stationary, ordered back; stays below
//     every normal window even when clicked while remaining interactive above desktop icons.
//   - BoardLayerNormal: NSNormalWindowLevel (0), clears stationary.
func applyNativeBoardLayer(w *mygo.Window, layer BoardLayer) {
	if w == nil {
		return
	}
	initDarwinWinSelectors()
	mygo.RunOnMain(func() {
		handle := w.NativeHandle()
		if handle == 0 {
			return
		}
		nsWin := objc.ID(handle)
		prevLevel := objc.Send[int64](nsWin, selWinLevel)
		prevBehavior := objc.Send[uint64](nsWin, selWinCollectionBehavior)
		spec, nextBehavior := computeDarwinBoardLayer(layer, prevLevel, prevBehavior)

		// Sync mygo's internal w.onTop flag FIRST so its applyLevel() never
		// overwrites our custom level afterwards.
		w.SetAlwaysOnTop(layer == BoardLayerTop)

		if nextBehavior != prevBehavior {
			objc.Send[struct{}](nsWin, selWinSetCollectionBehavior, nextBehavior)
		}
		objc.Send[struct{}](nsWin, selWinSetHidesOnDeactivate, spec.hidesOnDeactivate)
		objc.Send[struct{}](nsWin, selWinSetLevel, spec.level)
		if spec.orderBack {
			objc.Send[struct{}](nsWin, selWinOrderBack, uintptr(0))
		} else if spec.orderFrontRegardless {
			objc.Send[struct{}](nsWin, selWinOrderFrontRegardless)
		}
	})
}

func setNativeWindowBottom(handle uintptr, bottom bool) {
	if handle == 0 {
		return
	}
	initDarwinWinSelectors()
	mygo.RunOnMain(func() {
		nsWin := objc.ID(handle)
		prevLevel := objc.Send[int64](nsWin, selWinLevel)
		prevBehavior := objc.Send[uint64](nsWin, selWinCollectionBehavior)
		layer := BoardLayerNormal
		if bottom {
			layer = BoardLayerBottom
		}
		spec, nextBehavior := computeDarwinBoardLayer(layer, prevLevel, prevBehavior)
		if nextBehavior != prevBehavior {
			objc.Send[struct{}](nsWin, selWinSetCollectionBehavior, nextBehavior)
		}
		objc.Send[struct{}](nsWin, selWinSetHidesOnDeactivate, spec.hidesOnDeactivate)
		objc.Send[struct{}](nsWin, selWinSetLevel, spec.level)
		if spec.orderBack {
			objc.Send[struct{}](nsWin, selWinOrderBack, uintptr(0))
		}
	})
}

func startNativeWindowDrag(_ uintptr) bool { return false }

func startNativeWindowResize(_ uintptr, _ int) bool { return false }
