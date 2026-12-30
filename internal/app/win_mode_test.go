//go:build windows

package app

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
	"unsafe"

	"lookylook/internal/mini"
	"lookylook/internal/win"
)

// TestModes goes the whole way in the demo: the welcome screen, a real click on
// Mini, back to the whole window, back to the mini one, and out.
func TestModes(t *testing.T) {
	out := os.Getenv("LOOKYLOOK_WINDOW")
	if out == "" {
		t.Skip("set LOOKYLOOK_WINDOW to a folder to run this")
	}
	exe := filepath.Join(t.TempDir(), "LookyLook.exe")
	if b, err := exec.Command("go", "build", "-ldflags", "-H windowsgui", "-o", exe, "lookylook/cmd/lookylook").CombinedOutput(); err != nil {
		t.Fatal(string(b))
	}
	c := exec.Command(exe, "-demo")
	if err := c.Start(); err != nil {
		t.Fatal(err)
	}
	gone := make(chan struct{})
	go func() { c.Wait(); close(gone) }()
	defer c.Process.Kill()
	defer closeWindows()
	find := func(class string) uintptr {
		h, _, _ := pFindWindow.Call(win.At(win.UTF16(class)), 0)
		if h == 0 {
			return 0
		}
		if r, _, _ := win.User32.NewProc("IsWindowVisible").Call(h); r == 0 {
			return 0
		}
		return h
	}
	full, small := func() uintptr { return find("LookyLookWindow47811") }, func() uintptr { return find(mini.Class) }
	shot := func(name string) {
		ps := `Add-Type -AssemblyName System.Windows.Forms,System.Drawing; $r=[System.Windows.Forms.SystemInformation]::VirtualScreen; $b=New-Object System.Drawing.Bitmap $r.Width,$r.Height; $g=[System.Drawing.Graphics]::FromImage($b); $g.CopyFromScreen($r.Location,[System.Drawing.Point]::Empty,$r.Size,[System.Drawing.CopyPixelOperation]'SourceCopy,CaptureBlt'); $b.Save('` + filepath.Join(out, name+".png") + `')`
		if b, err := exec.Command("powershell", "-NoProfile", "-Command", ps).CombinedOutput(); err != nil {
			t.Logf("picture %s: %v %s", name, err, b)
		}
	}
	until := func(what string, ok func() bool) {
		t.Helper()
		for i := 0; i < 120; i++ {
			if ok() {
				return
			}
			time.Sleep(250 * time.Millisecond)
		}
		shot("mode-failed")
		t.Fatal("never happened: " + what)
	}
	until("the welcome screen", func() bool { return full() != 0 })
	if pDpiAware.Find() == nil {
		pDpiAware.Call(^uintptr(3))
	}
	time.Sleep(12 * time.Second) // the page, with its pictures
	shot("mode-1-welcome")
	if small() != 0 {
		t.Error("the mini window came before it was chosen")
	}
	var r [4]int32
	win.User32.NewProc("GetWindowRect").Call(full(), uintptr(unsafe.Pointer(&r[0])))
	d, _, _ := pWinDpi.Call(full())
	win.User32.NewProc("SetCursorPos").Call(uintptr((r[0]+r[2])/2+185*int32(d)/96), uintptr((r[1]+r[3])/2))
	time.Sleep(300 * time.Millisecond)
	press := win.User32.NewProc("mouse_event")
	press.Call(2, 0, 0, 0, 0)
	time.Sleep(60 * time.Millisecond)
	press.Call(4, 0, 0, 0, 0)
	until("a click on Mini closing the window", func() bool { return full() == 0 })
	until("the mini window", func() bool { return small() != 0 })
	time.Sleep(4 * time.Second)
	shot("mode-2-mini")
	if !wake() {
		t.Error("opening LookyLook again got no answer")
	}
	until("the whole window again", func() bool { return full() != 0 })
	until("the mini one making way", func() bool { return small() == 0 })
	time.Sleep(8 * time.Second)
	shot("mode-3-normal")
	pShowWin.Call(full(), 6)
	until("the mini window beside a minimised one", func() bool { return small() != 0 })
	pPostMsg.Call(full(), 0x10, 0, 0)
	until("closing", func() bool { return full() == 0 })
	if small() == 0 {
		t.Error("the mini window went with the whole one")
	}
	if !takeOver() { // the way an update asks the older version to go
		t.Error("it didn't quit when asked")
	}
	select {
	case <-gone:
	case <-time.After(10 * time.Second):
		t.Error("it is still running")
	}
	if small() != 0 {
		t.Error("the mini window stayed behind")
	}
}
