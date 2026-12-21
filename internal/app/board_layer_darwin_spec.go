package app

// macOS AppKit / CoreGraphics NSWindow constants used for Board Mode Z-order.
const (
	nsWindowLevelBelowNormal int64 = -1 // kCGNormalWindowLevel - 1 (behind all normal apps, still interactive)
	nsWindowLevelNormal      int64 = 0  // NSNormalWindowLevel / kCGNormalWindowLevel
	nsWindowLevelFloating    int64 = 3  // NSFloatingWindowLevel / kCGFloatingWindowLevel

	// NSWindowCollectionBehaviorStationary keeps a bottom-pinned board anchored
	// in place during Mission Control / Exposé / Show Desktop without conflicting
	// with FullScreenPrimary or FullScreenAuxiliary.
	nsCollectionBehaviorStationary uint64 = 1 << 4
)

type darwinLayerTransition struct {
	level                int64
	hidesOnDeactivate    bool
	setStationary        bool
	orderBack            bool
	orderFrontRegardless bool
}

// computeDarwinBoardLayer computes the exact AppKit NSWindow mutations needed
// to transition a Board window from prevLevel/prevBehavior to layer.
func computeDarwinBoardLayer(layer BoardLayer, prevLevel int64, prevBehavior uint64) (darwinLayerTransition, uint64) {
	switch layer {
	case BoardLayerTop:
		nextBehavior := prevBehavior &^ nsCollectionBehaviorStationary
		return darwinLayerTransition{
			level:                nsWindowLevelFloating,
			hidesOnDeactivate:    false,
			setStationary:        false,
			orderFrontRegardless: prevLevel < nsWindowLevelFloating,
		}, nextBehavior
	case BoardLayerBottom:
		nextBehavior := prevBehavior | nsCollectionBehaviorStationary
		return darwinLayerTransition{
			level:             nsWindowLevelBelowNormal,
			hidesOnDeactivate: false,
			setStationary:     true,
			orderBack:         true,
		}, nextBehavior
	default:
		nextBehavior := prevBehavior &^ nsCollectionBehaviorStationary
		return darwinLayerTransition{
			level:             nsWindowLevelNormal,
			hidesOnDeactivate: false,
			setStationary:     false,
		}, nextBehavior
	}
}
