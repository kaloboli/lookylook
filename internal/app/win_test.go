//go:build windows

package app

import (
	"syscall"
	"testing"
)

func TestShowRefuses(t *testing.T) {
	a := &app{}
	for _, c := range [][2]string{{"folder", `C:\nope\nothing.exe`}, {"folder", `C:\x" /c calc.exe`}, {"device", "x\"\r\n"}} {
		if a.Show(c[0], c[1]) == nil {
			t.Errorf("opened %q", c[1])
		}
	}
	_ = syscall.EINVAL
}
