//go:build windows

package mini

import (
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"
	"unsafe"

	"lookylook/internal/demo"
	"lookylook/internal/hub"
	"lookylook/internal/model"
	"lookylook/internal/win"
)

// TestMini opens the real window on a real desktop and works it with the mouse.
// It runs only when asked, like TestWindow: LOOKYLOOK_WINDOW=<folder for pictures>.
func TestMini(t *testing.T) {
	out := os.Getenv("LOOKYLOOK_WINDOW")
	if out == "" {
		t.Skip("set LOOKYLOOK_WINDOW to a folder to run this")
	}
	h, err := hub.New(t.TempDir(), true)
	if err != nil {
		t.Fatal(err)
	}
	stop, still := make(chan struct{}), make(chan struct{})
	go func() { demo.New(h).Run(.1, stop); close(still) }()
	defer h.Close()
	defer func() { close(stop); <-still }()
	for i := 0; i < 100 && len(look(h, Fresh(), time.Now().UnixMilli()).lines) == 0; i++ {
		time.Sleep(100 * time.Millisecond)
	}
	var opened, shut, hide atomic.Int32
	w := New(h, func() { opened.Add(1) }, func() { shut.Add(1) }, func() bool { return hide.Load() > 0 })
	window := func() uintptr {
		n, _, _ := u32("FindWindowW").Call(win.At(win.UTF16(Class)), 0)
		return n
	}
	until := func(what string, ok func() bool) {
		t.Helper()
		for i := 0; i < 60; i++ {
			if ok() {
				return
			}
			time.Sleep(100 * time.Millisecond)
		}
		t.Fatal("never happened: " + what)
	}
	seen := func() bool { r, _, _ := u32("IsWindowVisible").Call(window()); return r != 0 }
	if pDpiAware.Find() == nil {
		u32("SetProcessDpiAwarenessContext").Call(^uintptr(3))
	}
	w.Set(true)
	until("the window", func() bool { return window() != 0 && seen() })
	hw := window()
	rect := func() (r [4]int32) { pRect.Call(hw, uintptr(unsafe.Pointer(&r[0]))); return }
	style := func() uintptr { s, _, _ := pGetStyle.Call(hw, ^uintptr(19)); return s }
	if s := style(); s&0x8 == 0 || s&0x80 == 0 || s&0x8000000 == 0 || s&0x20 != 0 {
		t.Errorf("it isn't on top, or can take the keyboard, or lets clicks through: %#x", s)
	}
	if f, _, _ := win.ProcForeground.Call(); f == hw {
		t.Error("it took the keyboard")
	}
	setPos, mouse := u32("SetCursorPos"), u32("mouse_event")
	move := func(x, y int32) { setPos.Call(uintptr(x), uintptr(y)); time.Sleep(60 * time.Millisecond) }
	click := func() {
		mouse.Call(2, 0, 0, 0, 0)
		time.Sleep(40 * time.Millisecond)
		mouse.Call(4, 0, 0, 0, 0)
		time.Sleep(200 * time.Millisecond)
	}
	// drag it to the middle, where it doesn't snap
	was := rect()
	x, y := was[0]+40, (was[1]+was[3])/2
	move(x, y)
	mouse.Call(2, 0, 0, 0, 0)
	time.Sleep(100 * time.Millisecond)
	for i := int32(1); i <= 10; i++ {
		move(x-i*30, y+i*20)
	}
	mouse.Call(4, 0, 0, 0, 0)
	time.Sleep(400 * time.Millisecond)
	if now := rect(); was[0]-now[0] < 250 || now[1]-was[1] < 150 {
		t.Errorf("dragging moved it from %v to %v", was, now)
	} else if at := w.prefs().At; len(at) != 4 || at[0] != int(now[0]) || at[1] != int(now[1]) {
		t.Errorf("it is at %v and remembered %v", now, at)
	}
	time.Sleep(1200 * time.Millisecond)
	if a, b := rect(), w.prefs().At; len(b) == 4 && int(a[0]) != b[0] {
		t.Errorf("it moved by itself to %v", a)
	}
	r := rect()
	for i, b := range []struct {
		at rect4
		n  *atomic.Int32
	}{{rect4(w.l.open), &opened}, {rect4(w.l.shut), &shut}} {
		move(r[0]+int32(b.at[0]+b.at[2]/2), r[1]+int32(b.at[1]+b.at[3]/2))
		time.Sleep(200 * time.Millisecond)
		click()
		if b.n.Load() != 1 {
			t.Errorf("button %d was pressed %d times", i, b.n.Load())
		}
	}
	hide.Store(1)
	until("hiding while the whole LookyLook is open", func() bool { return !seen() })
	hide.Store(0)
	until("coming back", seen)
	w.SetThrough(true)
	until("letting clicks through", func() bool { return style()&0x20 != 0 })
	w.SetThrough(false)
	until("taking clicks again", func() bool { return style()&0x20 == 0 })
	w.Set(false)
	until("closing", func() bool { return window() == 0 })
	w.Set(true)
	until("opening again", func() bool { return window() != 0 && seen() })
	hw = window()
	if a := rect(); a[0] != r[0] || a[1] != r[1] {
		t.Errorf("it came back at %v instead of %v", a, r)
	}
	t0 := time.Now()
	in := newGDI()
	defer in.free()
	n := 200
	v := look(h, w.prefs(), time.Now().UnixMilli())
	for range n {
		v = look(h, w.prefs(), time.Now().UnixMilli())
		l := arrange(in, v, w.prefs(), 96)
		b := newBitmap(l.w, l.h)
		draw(&b.sheet, in, v, w.prefs(), l, 96, "")
		b.free()
	}
	t.Logf("one picture takes %v", time.Since(t0)/time.Duration(n))
	w.Set(false)
	until("closing", func() bool { return window() == 0 })
}

type rect4 = [4]int

// TestPictures draws it in several states over something colourful, side by side.
func TestPictures(t *testing.T) {
	out := os.Getenv("LOOKYLOOK_WINDOW")
	if out == "" {
		t.Skip("set LOOKYLOOK_WINDOW to a folder to run this")
	}
	in := newGDI()
	defer in.free()
	l := past(60, func(i int, t *model.Tick) {
		s := float32((i*7919)%23) / 23
		t.CPU, t.GPU, t.CpuT, t.GpuT, t.CpuW, t.GpuW, t.CpuE, t.FPS = 18+20*s, 84+10*s, 58, 66, 74, 188, true, 118+20*s
		t.NI, t.PN = 9e4*s*s*30, 13+6*s*s
	})
	light := map[string]string{"panel": "#ffffff", "ink": "#0e1626", "ink2": "#49556f", "lag": "#cb4700", "ok": "#007a3a", "r-c": "#0075d2", "r-g": "#028844", "r-m": "#6e4fc1", "r-n": "#0893a8", "r-x": "#0e9580"}
	pic := image.NewNRGBA(image.Rect(0, 0, 1160, 660))
	for y := range 660 {
		for x := range 1160 {
			c := color.NRGBA{uint8(60 + x*120/1160), uint8(50 + (x/40+y/40)%2*30), uint8(150 - y*90/660), 255}
			pic.SetNRGBA(x, y, c)
		}
	}
	x, y, tall := 20, 20, 0
	for _, c := range []struct {
		p         Prefs
		say, over string
		lag       bool
		dpi       int
	}{
		{Prefs{Graphs: true, Size: 1, Solid: 85, Hide: []string{"disk"}}, "Smooth for 2 h", "", false, 96},
		{Prefs{Graphs: true, Size: 1, Solid: 85, Hide: []string{"disk"}}, "Smooth for 2 h", "open", false, 96},
		{Prefs{Graphs: true, Size: 1, Solid: 85, Hide: []string{"disk"}}, "Steam kept the disk busy", "", true, 96},
		{Prefs{Size: 0, Solid: 40, Hide: []string{"disk", "mem"}}, "Smooth for 2 h", "", false, 96},
		{Prefs{Graphs: true, Size: 1, Solid: 100, Colours: light, Hide: []string{"disk"}}, "Smooth for 2 h", "", false, 144},
		{Prefs{Graphs: true, Size: 2, Solid: 65}, "Smooth for 2 h", "", false, 144},
	} {
		v := show(l, c.p)
		v.say, v.lag = c.say, c.lag
		pl := arrange(in, v, c.p, c.dpi)
		if x+pl.w > 1150 {
			x, y, tall = 20, y+tall+20, 0
		}
		b := newBitmap(pl.w, pl.h)
		draw(&b.sheet, in, v, c.p, pl, c.dpi, c.over)
		for j := range pl.h {
			for i := range pl.w {
				q, u := b.pix[(j*pl.w+i)*4:], pic.NRGBAAt(x+i, y+j)
				k := 255 - int(q[3])
				mix := func(a byte, d uint8) uint8 { return uint8(min(255, int(a)+int(d)*k/255)) }
				pic.SetNRGBA(x+i, y+j, color.NRGBA{mix(q[2], u.R), mix(q[1], u.G), mix(q[0], u.B), 255})
			}
		}
		b.free()
		x, tall = x+pl.w+20, max(tall, pl.h)
	}
	f, err := os.Create(filepath.Join(out, "mini.png"))
	if err != nil {
		t.Fatal(err)
	}
	png.Encode(f, pic)
	f.Close()
}
