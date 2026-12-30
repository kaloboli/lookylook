//go:build windows

package mini

import (
	"log"
	"maps"
	"runtime"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"lookylook/internal/hub"
	"lookylook/internal/store"
	"lookylook/internal/win"
)

var (
	u32 = win.User32.NewProc
	g32 = win.Gdi32.NewProc

	pRegClass   = u32("RegisterClassExW")
	pCreate     = u32("CreateWindowExW")
	pDefWin     = u32("DefWindowProcW")
	pGetMsg     = u32("GetMessageW")
	pDispatch   = u32("DispatchMessageW")
	pQuit       = u32("PostQuitMessage")
	pPost       = u32("PostMessageW")
	pDestroy    = u32("DestroyWindow")
	pShow       = u32("ShowWindow")
	pSetPos     = u32("SetWindowPos")
	pRect       = u32("GetWindowRect")
	pTimer      = u32("SetTimer")
	pNoTimer    = u32("KillTimer")
	pLayer      = u32("UpdateLayeredWindow")
	pDpi        = u32("GetDpiForWindow")
	pDpiAware   = u32("SetThreadDpiAwarenessContext")
	pGetStyle   = u32("GetWindowLongPtrW")
	pSetStyle   = u32("SetWindowLongPtrW")
	pCursor     = u32("GetCursorPos")
	pCapture    = u32("SetCapture")
	pRelease    = u32("ReleaseCapture")
	pLoadCursor = u32("LoadCursorW")
	pMonitor    = u32("MonitorFromRect")
	pMonInfo    = u32("GetMonitorInfoW")
	pMkMenu     = u32("CreatePopupMenu")
	pAppend     = u32("AppendMenuW")
	pTrack      = u32("TrackPopupMenu")
	pKillMenu   = u32("DestroyMenu")
	pFront      = u32("SetForegroundWindow")

	pMemDC    = g32("CreateCompatibleDC")
	pNoDC     = g32("DeleteDC")
	pDIB      = g32("CreateDIBSection")
	pSelect   = g32("SelectObject")
	pDelete   = g32("DeleteObject")
	pFont     = g32("CreateFontW")
	pExtent   = g32("GetTextExtentPoint32W")
	pMetrics  = g32("GetTextMetricsW")
	pTextOut  = g32("TextOutW")
	pTextCol  = g32("SetTextColor")
	pBackMode = g32("SetBkMode")
	pFlush    = g32("GdiFlush")
)

// Class is what Windows knows the window by.
const Class = "LookyLookMini"

// Window is the mini window. It has a thread of its own, which exists only while
// mini mode is on.
type Window struct {
	h      *hub.Hub
	open   func()      // show the whole LookyLook
	shut   func()      // leave mini mode
	hidden func() bool // whether the whole LookyLook is on the screen, so this one isn't needed

	mu sync.Mutex
	p  Prefs
	on bool // wanted

	// Only the window's own thread touches the rest.
	hwnd    uintptr
	over    string
	press   string   // what the button went down on
	moving  bool     // held, to be dragged
	moved   bool     // and dragged for real
	hold    [2]int32 // where in the window it's held
	asking  bool     // its menu is open
	visible bool
	v       view
	l       plan
	dpi     int
	pic     *bitmap
	pen     *gdi
}

func New(h *hub.Hub, open, shut func(), hidden func() bool) *Window {
	w := &Window{h: h, open: open, shut: shut, hidden: hidden, p: Fresh()}
	h.Store().LoadJSON("mini.json", &w.p)
	w.p = w.p.tidy()
	return w
}

func (w *Window) prefs() Prefs {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.p
}

func (w *Window) change(f func(p *Prefs)) {
	w.mu.Lock()
	f(&w.p)
	p := w.p
	w.mu.Unlock()
	w.h.Store().SaveJSON("mini.json", p)
}

// Dress takes the colours of the look chosen on the page.
func (w *Window) Dress(c map[string]string) {
	c = dressed(c)
	if len(c) > 0 && !maps.Equal(c, w.prefs().Colours) {
		w.change(func(p *Prefs) { p.Colours = c })
	}
}

// Through says whether clicks go to whatever is underneath. The icon beside the
// clock is the only way back from that.
func (w *Window) Through() bool { return w.prefs().Through }
func (w *Window) SetThrough(on bool) {
	w.change(func(p *Prefs) { p.Through = on })
}

// Set opens or closes it.
func (w *Window) Set(on bool) {
	w.mu.Lock()
	was := w.on
	w.on = on
	w.mu.Unlock()
	if on && !was {
		go w.run()
	}
}

func (w *Window) wanted() bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.on
}

var (
	classOnce sync.Once
	theOne    *Window // Windows can't be given a new callback each time, so there is one
	turn      sync.Mutex
)

func (w *Window) run() {
	turn.Lock() // the one before may still be closing
	defer turn.Unlock()
	if !w.wanted() {
		return
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if pDpiAware.Find() == nil {
		was, _, _ := pDpiAware.Call(^uintptr(3)) // sharp on every screen
		if was == 0 {
			pDpiAware.Call(^uintptr(2))
		}
		defer pDpiAware.Call(was)
	}
	inst, _, _ := win.ProcModuleHandle.Call(0)
	name := win.UTF16(Class)
	theOne = w
	classOnce.Do(func() {
		arrow, _, _ := pLoadCursor.Call(0, 32512)
		wc := win.Alloc(80)
		clear(wc)
		put32(wc, 80)
		put32(wc[4:], 8) // double clicks
		put64(wc[8:], syscall.NewCallback(func(h, msg, wp, lp uintptr) uintptr { return theOne.proc(h, msg, wp, lp) }))
		put64(wc[24:], inst)
		put64(wc[40:], arrow)
		put64(wc[64:], win.At(name))
		pRegClass.Call(win.Addr(wc))
		runtime.KeepAlive(wc)
	})
	x, y := 0, 0
	if at := w.prefs().At; at != nil {
		x, y = at[0], at[1]
	}
	// on top, not in Alt+Tab, never takes the keyboard from a game, and see-through
	h, _, e := pCreate.Call(0x8|0x80|0x8000000|0x80000, win.At(name), win.At(win.UTF16("LookyLook mini")), 0x80000000, uintptr(x), uintptr(y), 10, 10, 0, 0, inst, 0)
	runtime.KeepAlive(name)
	if h == 0 {
		log.Printf("mini window: %v", e)
		w.mu.Lock()
		w.on = false
		w.mu.Unlock()
		return
	}
	w.hwnd, w.v, w.over, w.press, w.moving, w.moved, w.asking, w.visible = h, view{}, "", "", false, false, false, false
	w.pen = newGDI()
	w.beat()
	pTimer.Call(h, 1, 250, 0)
	m := make([]byte, 48)
	for {
		r, _, _ := pGetMsg.Call(uintptr(unsafe.Pointer(&m[0])), 0, 0, 0)
		if int32(r) <= 0 {
			break
		}
		pDispatch.Call(uintptr(unsafe.Pointer(&m[0])))
	}
	w.pic.free()
	w.pic = nil
	w.pen.free()
	w.hwnd = 0
}

// beat runs four times a second. It draws once a second, when there is something new.
func (w *Window) beat() {
	if !w.wanted() {
		pDestroy.Call(w.hwnd)
		return
	}
	if w.moving || w.asking {
		return
	}
	if w.hidden() {
		if w.visible {
			pShow.Call(w.hwnd, 0)
			w.visible, w.over = false, ""
		}
		return
	}
	p := w.prefs()
	style, _, _ := pGetStyle.Call(w.hwnd, ^uintptr(19))
	if want := style&^0x20 | uintptr(b2i(p.Through))*0x20; want != style {
		pSetStyle.Call(w.hwnd, ^uintptr(19), want)
	}
	now, t := time.Now().UnixMilli(), int64(0)
	w.h.Recent(func(r *store.Recent) {
		if !r.Empty() {
			t = r.Last.T
		}
	})
	if w.visible && t == w.v.t && w.dpi == w.dpiNow() && (now-t <= 6000 || w.v.quiet) {
		return
	}
	v := look(w.h, p, now)
	w.v = v
	w.paint()
	if !w.visible {
		pShow.Call(w.hwnd, 8)
		w.visible = true
	}
	// A game that goes on top by itself would cover it for good.
	pSetPos.Call(w.hwnd, ^uintptr(0), 0, 0, 0, 0, 0x1|0x2|0x10|0x200)
}

func (w *Window) dpiNow() int {
	if pDpi.Find() != nil {
		return 96
	}
	d, _, _ := pDpi.Call(w.hwnd)
	return max(int(d), 96)
}

func (w *Window) rect() (r [4]int32) {
	pRect.Call(w.hwnd, uintptr(unsafe.Pointer(&r[0])))
	return r
}

// screens gives the screen nearest to a place, and that screen without its taskbar.
func screens(r [4]int32) (all, work [4]int32) {
	m, _, _ := pMonitor.Call(uintptr(unsafe.Pointer(&r[0])), 2)
	var i [10]uint32
	i[0] = 40
	pMonInfo.Call(m, uintptr(unsafe.Pointer(&i[0])))
	for n := range 4 {
		all[n], work[n] = int32(i[1+n]), int32(i[5+n])
	}
	return all, work
}

func (w *Window) paint() {
	p := w.prefs()
	w.dpi = w.dpiNow()
	w.l = arrange(w.pen, w.v, p, w.dpi)
	at := w.rect()
	x, y := int(at[0]), int(at[1])
	if !w.moving {
		near := at
		if p.At != nil {
			near = [4]int32{int32(p.At[0]), int32(p.At[1]), int32(p.At[2]), int32(p.At[3])}
		}
		all, work := screens(near)
		x, y = spot(p.At, w.l.w, w.l.h, 16*w.dpi/96, all, work)
	}
	if w.pic == nil || w.pic.w != w.l.w || w.pic.h != w.l.h {
		w.pic.free()
		if w.pic = newBitmap(w.l.w, w.l.h); w.pic == nil {
			return
		}
	}
	draw(&w.pic.sheet, w.pen, w.v, p, w.l, w.dpi, w.over)
	pFlush.Call()
	to, size, from := [2]int32{int32(x), int32(y)}, [2]int32{int32(w.l.w), int32(w.l.h)}, [2]int32{}
	blend := [4]byte{0, 0, 255, 1}
	r, _, e := pLayer.Call(w.hwnd, 0, uintptr(unsafe.Pointer(&to[0])), uintptr(unsafe.Pointer(&size[0])), w.pic.dc, uintptr(unsafe.Pointer(&from[0])), 0, uintptr(unsafe.Pointer(&blend[0])), 2)
	if r == 0 {
		log.Printf("mini window: %v", e)
	}
}

// drag follows the pointer. Windows can do this by itself, but not with a stop at
// the edges that lets go again, and it stops the clock meanwhile.
func (w *Window) drag() {
	var pt [2]int32
	pCursor.Call(uintptr(unsafe.Pointer(&pt[0])))
	r := w.rect()
	x, y := pt[0]-w.hold[0], pt[1]-w.hold[1]
	if !w.moved && max(x-r[0], r[0]-x, y-r[1], r[1]-y) < 4 {
		return // a click with an unsteady hand
	}
	w.moved = true
	to := [4]int32{x, y, x + r[2] - r[0], y + r[3] - r[1]}
	_, work := screens(to)
	to = snap(to, work, int32(14*w.dpi/96), int32(8*w.dpi/96))
	pSetPos.Call(w.hwnd, 0, uintptr(to[0]), uintptr(to[1]), 0, 0, 0x1|0x4|0x10)
}

// under says what is at a place on the screen.
func (w *Window) under(x, y int32) string {
	r := w.rect()
	if x < r[0] || y < r[1] || x >= r[2] || y >= r[3] {
		return ""
	}
	switch px, py := int(x-r[0]), int(y-r[1]); {
	case w.l.shut.has(px, py):
		return "shut"
	case w.l.open.has(px, py):
		return "open"
	}
	return "body"
}

func (w *Window) hover() {
	var pt [2]int32
	pCursor.Call(uintptr(unsafe.Pointer(&pt[0])))
	now := w.under(pt[0], pt[1])
	if now == "" {
		pNoTimer.Call(w.hwnd, 2)
	} else if w.over == "" {
		pTimer.Call(w.hwnd, 2, 80, 0) // a see-through window isn't told when the pointer leaves
	}
	if now != w.over {
		w.over = now
		w.paint()
	}
}

func (w *Window) proc(h, msg, wp, lp uintptr) uintptr {
	if w.hwnd == 0 { // still being made
		r, _, _ := pDefWin.Call(h, msg, wp, lp)
		return r
	}
	switch msg {
	case 0x113: // timers
		if wp == 1 {
			w.beat()
		} else if !w.moving && !w.asking {
			w.hover()
		}
		return 0
	case 0x21: // a click leaves the keyboard where it is
		return 3
	case 0x200: // the pointer moved
		if w.moving {
			w.drag()
		} else {
			w.hover()
		}
		return 0
	case 0x201: // pressed: on a button that's a click, anywhere else it takes hold of the window
		w.hover()
		if w.press = w.over; w.over == "body" {
			var pt [2]int32
			pCursor.Call(uintptr(unsafe.Pointer(&pt[0])))
			r := w.rect()
			w.hold, w.moving = [2]int32{pt[0] - r[0], pt[1] - r[1]}, true
		}
		pCapture.Call(h)
		return 0
	case 0x202: // let go
		was := w.moving
		w.hover()
		if !was && w.over == w.press {
			switch w.over {
			case "open":
				go w.open()
			case "shut":
				go w.shut()
			}
		}
		pRelease.Call()
		return 0
	case 0x215: // let go, or something else took the mouse
		w.press = ""
		if w.moving {
			w.moving = false
			if r := w.rect(); w.moved {
				w.change(func(p *Prefs) { p.At = []int{int(r[0]), int(r[1]), int(r[2]), int(r[3])} })
			}
			w.moved = false
			w.paint()
		}
		return 0
	case 0x203: // double click
		w.hover()
		if w.over == "body" {
			go w.open()
		}
		return 0
	case 0x205: // right click
		w.ask()
		return 0
	case 0x2E0: // another screen, another scale
		w.paint()
		return 0
	case 0x7E: // a screen came or went
		if w.visible && !w.moving {
			w.paint()
		}
	case 0x10:
		go w.shut()
		return 0
	case 2:
		pQuit.Call(0)
		return 0
	}
	r, _, _ := pDefWin.Call(h, msg, wp, lp)
	return r
}

// ask shows its menu, where everything about it is set.
func (w *Window) ask() {
	p := w.prefs()
	menu := func() uintptr { m, _, _ := pMkMenu.Call(); return m }
	item := func(m uintptr, id int, text string, on bool) {
		pAppend.Call(m, uintptr(b2i(on))*8, uintptr(id), win.At(win.UTF16(text)))
	}
	under := func(m, sub uintptr, text string) { pAppend.Call(m, 0x10, sub, win.At(win.UTF16(text))) }
	line := func(m uintptr) { pAppend.Call(m, 0x800, 0, 0) }
	m, rows, size, solid := menu(), menu(), menu(), menu()
	item(m, 1, "Open LookyLook", false)
	line(m)
	for i, r := range Rows {
		item(rows, 100+i, r.Name, p.shows(r.Key))
	}
	under(m, rows, "Readings")
	item(m, 2, "Graphs", p.Graphs)
	for i, t := range []string{"Small", "Medium", "Large"} {
		item(size, 200+i, t, p.Size == i)
	}
	under(m, size, "Size")
	for _, s := range solids {
		item(solid, 300+s.v, s.name, p.Solid == s.v)
	}
	under(m, solid, "Background")
	line(m)
	item(m, 3, "Let clicks through (undo it from the icon next to the clock)", p.Through)
	line(m)
	item(m, 4, "Close the mini window", false)
	var pt [2]int32
	pCursor.Call(uintptr(unsafe.Pointer(&pt[0])))
	w.asking = true
	pFront.Call(w.hwnd)
	r, _, _ := pTrack.Call(m, 0x100, uintptr(pt[0]), uintptr(pt[1]), 0, w.hwnd, 0)
	w.asking = false
	pKillMenu.Call(m) // takes the ones inside along
	switch id := int(r); {
	case id == 0:
	case id == 1:
		go w.open()
	case id == 2:
		w.change(func(p *Prefs) { p.Graphs = !p.Graphs })
	case id == 3:
		w.SetThrough(!p.Through)
	case id == 4:
		go w.shut()
	case id >= 300:
		w.change(func(p *Prefs) { p.Solid = id - 300 })
	case id >= 200:
		w.change(func(p *Prefs) { p.Size = id - 200 })
	case id >= 100:
		w.change(func(p *Prefs) { p.flip(Rows[id-100].Key) })
	}
	w.v = view{} // draw now, not with the next second
	w.hover()
	w.beat()
}

var solids = []struct {
	v    int
	name string
}{{100, "Solid"}, {94, "Slightly see-through"}, {75, "Half see-through"}, {45, "Mostly see-through"}}

// ---- text and pictures from Windows ----

type bitmap struct {
	sheet
	dc, bmp, old uintptr
}

func newBitmap(w, h int) *bitmap {
	b := &bitmap{}
	b.dc, _, _ = pMemDC.Call(0)
	head := make([]byte, 44)
	put32(head, 40)
	put32(head[4:], uint32(w))
	put32(head[8:], uint32(-int32(h))) // from the top down
	put32(head[12:], 1|32<<16)
	var bits uintptr
	b.bmp, _, _ = pDIB.Call(b.dc, uintptr(unsafe.Pointer(&head[0])), 0, uintptr(unsafe.Pointer(&bits)), 0, 0)
	if b.bmp == 0 || bits == 0 {
		pNoDC.Call(b.dc)
		return nil
	}
	b.old, _, _ = pSelect.Call(b.dc, b.bmp)
	b.sheet = sheet{w, h, unsafe.Slice((*byte)(win.Ptr(bits)), w*h*4)}
	return b
}

func (b *bitmap) free() {
	if b == nil {
		return
	}
	pSelect.Call(b.dc, b.old)
	pDelete.Call(b.bmp)
	pNoDC.Call(b.dc)
}

type fontKey struct {
	px   int
	bold bool
}

type gdi struct {
	pad   *bitmap // white text on black: how white a pixel is says how covered it is
	fonts map[fontKey][2]int
	first uintptr
	wide  map[inkKey]int
	done  map[inkKey]inked
}

type inkKey struct {
	s    string
	px   int
	bold bool
}

type inked struct {
	cover []byte
	w, h  int
}

func newGDI() *gdi {
	g := &gdi{pad: newBitmap(640*fine, 64*fine), fonts: map[fontKey][2]int{}, wide: map[inkKey]int{}, done: map[inkKey]inked{}}
	pTextCol.Call(g.pad.dc, 0xffffff)
	pBackMode.Call(g.pad.dc, 1)
	return g
}

func (g *gdi) free() {
	if g.first != 0 {
		pSelect.Call(g.pad.dc, g.first)
	}
	for _, f := range g.fonts {
		pDelete.Call(uintptr(f[0]))
	}
	g.pad.free()
}

// use picks a font and gives the distance from its top to the middle of a capital.
func (g *gdi) use(px int, bold bool) (mid int, height int) {
	k := fontKey{px, bold}
	f, ok := g.fonts[k]
	if !ok {
		weight := uintptr(400)
		if bold {
			weight = 600
		}
		h, _, _ := pFont.Call(uintptr(-px), 0, 0, 0, weight, 0, 0, 0, 1, 0, 0, 4, 0, win.At(win.UTF16("Segoe UI")))
		f[0] = int(h)
	}
	was, _, _ := pSelect.Call(g.pad.dc, uintptr(f[0]))
	if g.first == 0 {
		g.first = was
	}
	if !ok {
		var tm [60]byte
		pMetrics.Call(g.pad.dc, uintptr(unsafe.Pointer(&tm[0])))
		f[1] = int(*(*int32)(unsafe.Pointer(&tm[4])))<<16 | int(*(*int32)(unsafe.Pointer(&tm[0])))
		g.fonts[k] = f
	}
	return f[1]>>16 - px*36/100, f[1] & 0xffff
}

func (g *gdi) extent(s string) int {
	u, _ := syscall.UTF16FromString(s)
	var sz [2]int32
	pExtent.Call(g.pad.dc, uintptr(unsafe.Pointer(&u[0])), uintptr(len(u)-1), uintptr(unsafe.Pointer(&sz[0])))
	return int(sz[0])
}

// fine is how much larger letters are drawn than they are shown. GDI bends small
// letters to whole pixels, which makes them and the space between them uneven.
// Drawn large and scaled down they keep their shape.
const fine = 4

func (g *gdi) width(s string, px int, bold bool) int {
	k := inkKey{s, px, bold}
	if n, ok := g.wide[k]; ok {
		return n
	}
	g.use(px*fine, bold)
	n := (g.extent(s) + fine - 1) / fine
	if len(g.wide) > 400 {
		clear(g.wide)
	}
	g.wide[k] = n
	return n
}

func (g *gdi) ink(s string, px int, bold bool) ([]byte, int, int) {
	k := inkKey{s, px, bold}
	if d, ok := g.done[k]; ok { // most of it is the same every second
		return d.cover, d.w, d.h
	}
	mid, height := g.use(px*fine, bold)
	half := (max(mid, height-mid) + fine) / fine
	w, h := min(g.width(s, px, bold), g.pad.w/fine), min(half*2, g.pad.h/fine)
	g.use(px*fine, bold)
	for y := range h * fine {
		clear(g.pad.pix[y*g.pad.w*4:][:w*fine*4])
	}
	u, _ := syscall.UTF16FromString(s)
	pTextOut.Call(g.pad.dc, 0, uintptr(h*fine/2-mid), uintptr(unsafe.Pointer(&u[0])), uintptr(len(u)-1))
	pFlush.Call()
	sum := make([]int, w*h)
	for y := range h * fine {
		row := g.pad.pix[y*g.pad.w*4:]
		for x := range w * fine {
			sum[y/fine*w+x/fine] += int(row[x*4+1])
		}
	}
	out := make([]byte, w*h)
	for i, n := range sum {
		out[i] = byte(n / (fine * fine))
	}
	if len(g.done) > 200 {
		clear(g.done)
	}
	g.done[k] = inked{out, w, h}
	return out, w, h
}

func b2i(b bool) int {
	if b {
		return 1
	}
	return 0
}

func put32(b []byte, v uint32)  { *(*uint32)(unsafe.Pointer(&b[0])) = v }
func put64(b []byte, v uintptr) { *(*uintptr)(unsafe.Pointer(&b[0])) = v }
