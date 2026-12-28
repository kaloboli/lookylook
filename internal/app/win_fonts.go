//go:build windows

package app

import (
	"slices"
	"strings"
	"sync"
	"syscall"
	"unsafe"

	"lookylook/internal/win"
)

var (
	pEnumFonts = win.Gdi32.NewProc("EnumFontFamiliesExW")
	pDropDC    = win.User32.NewProc("ReleaseDC")
)

// fontNames lists the typefaces on this PC, asked for once and kept.
var fontNames = sync.OnceValue(func() []string {
	dc, _, _ := win.ProcGetDC.Call(0)
	if dc == 0 {
		return nil
	}
	defer pDropDC.Call(0, dc)
	seen := map[string]bool{}
	each := syscall.NewCallback(func(lf, tm, kind, arg uintptr) uintptr {
		charset := byte(win.Rd32(lf+20) >> 24)
		if n := win.Wstr(lf+28, 32); n != "" && n[0] != '@' && charset != 2 { // sideways twins and picture fonts
			seen[n] = true
		}
		return 1
	})
	var want [92]byte // LOGFONTW, all charsets
	want[23] = 1
	pEnumFonts.Call(dc, uintptr(unsafe.Pointer(&want[0])), each, 0, 0)
	l := make([]string, 0, len(seen))
	for n := range seen {
		l = append(l, n)
	}
	slices.SortFunc(l, func(a, b string) int { return strings.Compare(strings.ToLower(a), strings.ToLower(b)) })
	return l
})
