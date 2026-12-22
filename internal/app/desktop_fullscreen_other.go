//go:build !windows

package app

import "github.com/egoist/mygo"

func setDesktopFullscreenMark(_ uintptr, _ bool) bool {
	return false
}

func applyDesktopFullscreenCover(_ *mygo.Window, _ bool) bool {
	return false
}
