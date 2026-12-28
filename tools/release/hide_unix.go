//go:build !windows

package main

import (
	"os"
	"os/exec"
)

// hide stops what is typed from showing, and returns how to undo that.
func hide() func() {
	stty := func(a string) error { c := exec.Command("stty", a); c.Stdin = os.Stdin; return c.Run() }
	if stty("-echo") != nil {
		return func() {} // not typed at a terminal
	}
	return func() { stty("echo") }
}
