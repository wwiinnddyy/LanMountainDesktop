//go:build windows

package app

import (
	"syscall"
	"unsafe"
)

type winGUID struct {
	Data1 uint32
	Data2 uint16
	Data3 uint16
	Data4 [8]byte
}

type winPropertyKey struct {
	fmtid winGUID
	pid   uint32
}

// PROPVARIANT layout on 64-bit Windows (24 bytes).
type winPropVariant struct {
	vt   uint16
	res1 uint16
	res2 uint16
	res3 uint16
	val  int64
	pad  int64
}

type iPropertyStoreVtbl struct {
	queryInterface uintptr
	addRef         uintptr
	release        uintptr
	getCount       uintptr
	getAt          uintptr
	getValue       uintptr
	setValue       uintptr
	commit         uintptr
}

type iPropertyStore struct {
	vtbl *iPropertyStoreVtbl
}

var (
	shell32SHGetPropertyStoreForWindow = syscall.NewLazyDLL("shell32.dll").NewProc("SHGetPropertyStoreForWindow")

	// {886D8EEB-8CF2-4446-8D02-CDBA1DBDCF99}
	iidIPropertyStore = winGUID{
		Data1: 0x886d8eeb,
		Data2: 0x8cf2,
		Data3: 0x4446,
		Data4: [8]byte{0x8d, 0x02, 0xcd, 0xba, 0x1d, 0xbd, 0xcf, 0x99},
	}

	// System.EdgeGesture.DisableTouchWhenFullscreen
	// {32CE38B2-2C9A-41B1-9BC5-B3784394AA44}, pid 2
	pkeyDisableEdgeGesture = winPropertyKey{
		fmtid: winGUID{
			Data1: 0x32ce38b2,
			Data2: 0x2c9a,
			Data3: 0x41b1,
			Data4: [8]byte{0x9b, 0xc5, 0xb3, 0x78, 0x43, 0x94, 0xaa, 0x44},
		},
		pid: 2,
	}
)

const (
	winVTBool      uint16 = 11
	winVariantTrue int64  = 0xFFFF // VARIANT_TRUE (-1 as int16)
)

// setWindowDisableEdgeGestures toggles Windows' documented per-HWND
// System.EdgeGesture.DisableTouchWhenFullscreen property so touch swipes near
// screen edges belong to the fullscreen desktop instead of accidentally opening
// Action Center, Task View, or revealing the taskbar.
func setWindowDisableEdgeGestures(hwnd uintptr, disable bool) bool {
	if hwnd == 0 {
		return false
	}
	var store *iPropertyStore
	hr, _, _ := shell32SHGetPropertyStoreForWindow.Call(
		hwnd,
		uintptr(unsafe.Pointer(&iidIPropertyStore)),
		uintptr(unsafe.Pointer(&store)),
	)
	if hr != 0 || store == nil || store.vtbl == nil {
		return false
	}
	defer syscall.SyscallN(store.vtbl.release, uintptr(unsafe.Pointer(store)))

	pv := winPropVariant{vt: winVTBool}
	if disable {
		pv.val = winVariantTrue
	}
	hr, _, _ = syscall.SyscallN(
		store.vtbl.setValue,
		uintptr(unsafe.Pointer(store)),
		uintptr(unsafe.Pointer(&pkeyDisableEdgeGesture)),
		uintptr(unsafe.Pointer(&pv)),
	)
	if hr != 0 {
		return false
	}
	hr, _, _ = syscall.SyscallN(store.vtbl.commit, uintptr(unsafe.Pointer(store)))
	return hr == 0
}
