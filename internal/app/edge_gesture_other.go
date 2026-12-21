//go:build !windows

package app

func setWindowDisableEdgeGestures(_ uintptr, _ bool) bool { return false }
