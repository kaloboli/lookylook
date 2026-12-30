//go:build windows

package app

import (
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unsafe"

	"lookylook/internal/demo"
	"lookylook/internal/hub"
	"lookylook/internal/win"
)

// TestWindow opens the real window on a real desktop and works its buttons with
// the mouse. It needs a screen and WebView2, so it only runs when asked:
// LOOKYLOOK_WINDOW=<folder for the pictures> go test -run TestWindow .
func TestWindow(t *testing.T) {
	out := os.Getenv("LOOKYLOOK_WINDOW")
	if out == "" {
		t.Skip("set LOOKYLOOK_WINDOW to a folder to run this")
	}
	exe := filepath.Join(t.TempDir(), "LookyLook.exe")
	if b, err := exec.Command("go", "build", "-ldflags", "-H windowsgui", "-o", exe, "lookylook/cmd/lookylook").CombinedOutput(); err != nil {
		t.Fatal(string(b))
	}
	h, err := hub.New(t.TempDir(), true)
	if err != nil {
		t.Fatal(err)
	}
	n := h.Settings()
	n.Mode = "full" // or the welcome screen comes first, which TestModes is about
	h.KeepSettings(n)
	s, ln, err := NewServer(h)
	if err != nil {
		t.Fatal(err)
	}
	stop := make(chan struct{})
	still := make(chan struct{})
	go func() { demo.New(h).Run(1.5, stop); close(still) }()
	go http.Serve(ln, s)
	defer h.Close()
	defer func() { close(stop); <-still }() // or it opens a file again while the folder is being removed
	link, home := s.Link(), t.TempDir()
	c := exec.Command(exe, "-window", link)
	c.Env = append(os.Environ(), "LOCALAPPDATA="+home)
	if err := c.Start(); err != nil {
		t.Fatal(err)
	}
	gone := make(chan struct{})
	go func() { c.Wait(); close(gone) }()
	defer c.Process.Kill()

	shot := func(name string) {
		ps := `Add-Type -AssemblyName System.Windows.Forms,System.Drawing; $r=[System.Windows.Forms.SystemInformation]::VirtualScreen; $b=New-Object System.Drawing.Bitmap $r.Width,$r.Height; [System.Drawing.Graphics]::FromImage($b).CopyFromScreen($r.Location,[System.Drawing.Point]::Empty,$r.Size); $b.Save('` + filepath.Join(out, name+".png") + `')`
		if b, err := exec.Command("powershell", "-NoProfile", "-Command", ps).CombinedOutput(); err != nil {
			t.Logf("picture %s: %v %s", name, err, b)
		}
	}
	var hwnd uintptr
	for i := 0; i < 60 && hwnd == 0; i++ {
		time.Sleep(500 * time.Millisecond)
		hwnd, _, _ = pFindWindow.Call(win.At(win.UTF16(windowClass(link))), 0)
	}
	if hwnd == 0 {
		b, _ := os.ReadFile(filepath.Join(dataIn(home), "window.log"))
		shot("failed")
		t.Fatalf("no window came up: %s", b)
	}
	if pDpiAware.Find() == nil {
		pDpiAware.Call(^uintptr(3))
	}
	getText, winRect := win.User32.NewProc("GetWindowTextW"), win.User32.NewProc("GetWindowRect")
	setPos, mouse := win.User32.NewProc("SetCursorPos"), win.User32.NewProc("mouse_event")
	title := func() string {
		b := make([]uint16, 200)
		getText.Call(hwnd, uintptr(unsafe.Pointer(&b[0])), 200)
		return win.Wstr(uintptr(unsafe.Pointer(&b[0])), 200)
	}
	for i := 0; (title() == "LookyLook" || strings.HasPrefix(title(), "Starting")) && i < 80; i++ { // the page puts its headline in the title
		time.Sleep(500 * time.Millisecond)
	}
	time.Sleep(4 * time.Second)
	t.Logf("title: %q", title())
	if title() == "LookyLook" {
		b, _ := os.ReadFile(filepath.Join(dataIn(home), "window.log"))
		shot("failed")
		t.Fatalf("the page never loaded: %s", b)
	}
	shot("1-open")
	rect := func() (r [4]int32) { winRect.Call(hwnd, uintptr(unsafe.Pointer(&r[0]))); return }
	client := func() (r [4]int32) { pClientRect.Call(hwnd, uintptr(unsafe.Pointer(&r[0]))); return }
	if r, c := rect(), client(); r[3]-r[1]-c[3] > 12 {
		t.Errorf("there is still a title bar: window %v, page %v", r, c)
	}
	d, _, _ := pWinDpi.Call(hwnd)
	px := func(n int32) int32 { return n * int32(d) / 96 }
	const down, lift = 2, 4
	move := func(x, y int32) { setPos.Call(uintptr(x), uintptr(y)); time.Sleep(120 * time.Millisecond) }
	press := func(fromRight, y int32) {
		r, side := rect(), int32(0)
		side = (r[2] - r[0] - client()[2]) / 2
		move(r[2]-side-px(fromRight), r[1]+px(y))
		mouse.Call(down, 0, 0, 0, 0)
		time.Sleep(60 * time.Millisecond)
		mouse.Call(lift, 0, 0, 0, 0)
		time.Sleep(1200 * time.Millisecond)
	}
	big := func() bool { z, _, _ := pIsZoomed.Call(hwnd); return z != 0 }

	// drag it by the empty part of the menu row
	was := rect()
	x, y := was[0]+px(8), was[1]+px(30)
	move(x+px(4), y)
	mouse.Call(down, 0, 0, 0, 0)
	time.Sleep(150 * time.Millisecond)
	for i := int32(1); i <= 8; i++ {
		move(x+px(4)+i*5, y+i*4)
	}
	mouse.Call(lift, 0, 0, 0, 0)
	time.Sleep(500 * time.Millisecond)
	if now := rect(); now[0]-was[0] < 20 || now[1]-was[1] < 15 {
		t.Errorf("dragging moved it from %v to %v", was, now)
	}
	// pull the top edge down
	was = rect()
	x, y = was[0]+px(400), was[1]+px(2)
	move(x, y)
	mouse.Call(down, 0, 0, 0, 0)
	time.Sleep(300 * time.Millisecond)
	for i := int32(1); i <= 8; i++ {
		move(x, y+i*5)
	}
	mouse.Call(lift, 0, 0, 0, 0)
	time.Sleep(500 * time.Millisecond)
	if now := rect(); now[1]-was[1] < 20 || now[3] != was[3] {
		t.Errorf("pulling the top edge changed it from %v to %v", was, now)
	}
	press(69, 18)
	if !big() {
		t.Error("the maximise button did nothing")
	}
	shot("2-maximised")
	press(69, 18)
	if big() {
		t.Error("the restore button did nothing")
	}
	press(115, 18)
	if r, _, _ := pIsIconic.Call(hwnd); r == 0 {
		t.Error("the minimise button did nothing")
	}
	if !showWindow(link) {
		t.Error("the open window wasn't found again")
	}
	time.Sleep(time.Second)
	if r, _, _ := pIsIconic.Call(hwnd); r != 0 {
		t.Error("opening LookyLook again left it minimised")
	}
	shot("3-back")
	press(23, 18)
	select {
	case <-gone:
	case <-time.After(10 * time.Second):
		t.Error("the close button left it running")
	}
	if !win.FileExists(filepath.Join(dataIn(home), "window", "place")) || !win.FileExists(filepath.Join(dataIn(home), "window", "tone")) {
		t.Error("it didn't remember its place and colour")
	}
}
