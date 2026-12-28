package main

import (
	"os"
	"syscall"
)

var setMode = syscall.NewLazyDLL("kernel32.dll").NewProc("SetConsoleMode")

// hide stops what is typed from showing, and returns how to undo that.
func hide() func() {
	h := syscall.Handle(os.Stdin.Fd())
	var m uint32
	if syscall.GetConsoleMode(h, &m) != nil {
		return func() {} // not typed at a console
	}
	setMode.Call(uintptr(h), uintptr(m&^4))
	return func() { setMode.Call(uintptr(h), uintptr(m)) }
}
