//go:build windows

package app

import (
	"path/filepath"
	"syscall"
	"time"
	"unsafe"

	"lookylook/internal/win"
)

// The settings WebView2 starts with, as the COM object it wants them in.
type webOptions struct{ vt *[11]uintptr }

var (
	optionsVt *[11]uintptr
	webArgs   string // extra settings for the browser part
	keptOpts  *webOptions
	pComAlloc = ole32.NewProc("CoTaskMemAlloc")
)

func giveText(out uintptr, s string) uintptr {
	u, _ := syscall.UTF16FromString(s)
	p, _, _ := pComAlloc.Call(uintptr(len(u) * 2))
	if p == 0 {
		return 0x8007000e // out of memory
	}
	copy(unsafe.Slice((*uint16)(win.Ptr(p)), len(u)), u)
	*(*uintptr)(win.Ptr(out)) = p
	return 0
}

func startOptions(args string) uintptr {
	if args == "" {
		return 0
	}
	webArgs = args
	if optionsVt == nil {
		id := comID("2fde08a8-1e9a-4766-8c05-95a9ceb9d1c5")
		one := syscall.NewCallback(func(uintptr) uintptr { return 1 })
		skip := syscall.NewCallback(func(_, _ uintptr) uintptr { return 0 })
		text := func(f func() string) uintptr {
			return syscall.NewCallback(func(_, out uintptr) uintptr { return giveText(out, f()) })
		}
		optionsVt = &[11]uintptr{
			syscall.NewCallback(func(o, want, out uintptr) uintptr {
				if g := *(*syscall.GUID)(win.Ptr(want)); g != iUnknown && g != id {
					*(*uintptr)(win.Ptr(out)) = 0
					return 0x80004002 // no such interface
				}
				*(*uintptr)(win.Ptr(out)) = o
				return 0
			}), one, one,
			text(func() string { return webArgs }), skip,
			text(func() string { return "" }), skip,
			text(func() string { return "118.0.2088.41" }), skip, // the oldest WebView2 that will do
			syscall.NewCallback(func(_, out uintptr) uintptr { *(*int32)(win.Ptr(out)) = 0; return 0 }), skip,
		}
	}
	keptOpts = &webOptions{optionsVt}
	return uintptr(unsafe.Pointer(keptOpts))
}

// waitForEdge waits until the browser part of a window that has just closed is
// gone. It holds a file for as long as it runs, and a new one can't start with
// other settings in the same folder before that.
func waitForEdge(dir string) {
	lock := filepath.Join(dir, "EBWebView", "lockfile")
	for i := 0; i < 80 && win.FileExists(lock); i++ {
		time.Sleep(100 * time.Millisecond)
	}
}
