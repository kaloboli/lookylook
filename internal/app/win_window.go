//go:build windows

package app

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"lookylook/internal/decode"
	"lookylook/internal/model"
	"lookylook/internal/win"
)

// LookyLook's own window: no title bar of its own, the page runs up to the top
// edge and draws the window buttons. Windows still does the frame, the shadow,
// the round corners and the snapping. The page itself is shown by WebView2, the
// part of Edge that comes with Windows. It runs as a process of its own, without
// administrator rights, and is gone from memory once it's closed.

var (
	dwmapi  = win.Dll("dwmapi.dll")
	pComMem = ole32.NewProc("CoTaskMemFree")

	pDwmSet     = dwmapi.NewProc("DwmSetWindowAttribute")
	pShowWin    = win.User32.NewProc("ShowWindow")
	pIsIconic   = win.User32.NewProc("IsIconic")
	pIsZoomed   = win.User32.NewProc("IsZoomed")
	pClientRect = win.User32.NewProc("GetClientRect")
	pSetWinPos  = win.User32.NewProc("SetWindowPos")
	pKillWin    = win.User32.NewProc("DestroyWindow")
	pSetTitle   = win.User32.NewProc("SetWindowTextW")
	pGetPlace   = win.User32.NewProc("GetWindowPlacement")
	pSetPlace   = win.User32.NewProc("SetWindowPlacement")
	pSysMetric  = win.User32.NewProc("GetSystemMetricsForDpi")
	pWinDpi     = win.User32.NewProc("GetDpiForWindow")
	pDpiAware   = win.User32.NewProc("SetProcessDpiAwarenessContext")
	pSysParams  = win.User32.NewProc("SystemParametersInfoW")
	pLetGo      = win.User32.NewProc("ReleaseCapture")
	pTranslate  = win.User32.NewProc("TranslateMessage")
	pFillRect   = win.User32.NewProc("FillRect")
	pRedraw     = win.User32.NewProc("InvalidateRect")
	pLoadCursor = win.User32.NewProc("LoadCursorW")
	pAllowFront = win.User32.NewProc("AllowSetForegroundWindow")
	pExeIcons   = win.Shell32.NewProc("ExtractIconExW")
	pBrush      = win.Gdi32.NewProc("CreateSolidBrush")
	pDelete     = win.Gdi32.NewProc("DeleteObject")
)

func comID(s string) syscall.GUID {
	h := strings.ReplaceAll(s, "-", "")
	n := func(a, b int) uint64 { v, _ := strconv.ParseUint(h[a:b], 16, 64); return v }
	g := syscall.GUID{Data1: uint32(n(0, 8)), Data2: uint16(n(8, 12)), Data3: uint16(n(12, 16))}
	for i := range g.Data4 {
		g.Data4[i] = byte(n(16+i*2, 18+i*2))
	}
	return g
}

// answer is a COM object with one method, which is how WebView2 calls back.
type answer struct {
	vt *[4]uintptr
	id syscall.GUID
	fn func(a, b uintptr)
}

var (
	answers  []*answer // kept, because only WebView2 knows about them
	answerVt *[4]uintptr
	iUnknown = comID("00000000-0000-0000-c000-000000000046")
)

func onAnswer(id string, fn func(a, b uintptr)) uintptr {
	if answerVt == nil {
		answerVt = &[4]uintptr{
			syscall.NewCallback(func(o, id, out uintptr) uintptr {
				if g := *(*syscall.GUID)(win.Ptr(id)); g != iUnknown && g != (*answer)(win.Ptr(o)).id {
					*(*uintptr)(win.Ptr(out)) = 0
					return 0x80004002 // no such interface
				}
				*(*uintptr)(win.Ptr(out)) = o
				return 0
			}),
			syscall.NewCallback(func(uintptr) uintptr { return 1 }),
			syscall.NewCallback(func(uintptr) uintptr { return 1 }),
			syscall.NewCallback(func(o, a, b uintptr) uintptr { (*answer)(win.Ptr(o)).fn(a, b); return 0 }),
		}
	}
	h := &answer{answerVt, comID(id), fn}
	answers = append(answers, h)
	return uintptr(unsafe.Pointer(h))
}

// comText reads a text that a COM object hands over.
func comText(o uintptr, n int) string {
	var p uintptr
	if comCall(o, n, uintptr(unsafe.Pointer(&p))) != nil || p == 0 {
		return ""
	}
	defer pComMem.Call(p)
	return win.Wstr(p, 4096)
}

// webViewDLL finds the WebView2 that Windows keeps up to date.
func webViewDLL() string {
	const id = `Microsoft\EdgeUpdate\ClientState\{F3017226-FE2A-4295-8BDF-00C3A9A7E4C5}`
	for _, k := range []struct {
		root syscall.Handle
		path string
	}{{syscall.HKEY_LOCAL_MACHINE, `SOFTWARE\WOW6432Node\` + id}, {syscall.HKEY_LOCAL_MACHINE, `SOFTWARE\` + id}, {syscall.HKEY_CURRENT_USER, `SOFTWARE\` + id}} {
		if d := win.RegGet(k.root, k.path, "EBWebView"); d != "" {
			if f := filepath.Join(d, `EBWebView\x64\EmbeddedBrowserWebView.dll`); win.FileExists(f) {
				return f
			}
		}
	}
	return ""
}

func windowClass(link string) string { // one window for each recorder
	_, rest, _ := strings.Cut(link, "127.0.0.1:")
	port, _, _ := strings.Cut(rest, "/")
	return "LookyLookWindow" + port
}

// showWindow brings up a window that is already open.
func showWindow(link string) bool {
	h, _, _ := pFindWindow.Call(win.At(win.UTF16(windowClass(link))), 0)
	if h == 0 {
		return false
	}
	if r, _, _ := win.ProcIsHung.Call(h); r != 0 {
		return false
	}
	if r, _, _ := pIsIconic.Call(h); r != 0 {
		pShowWin.Call(h, 9)
	}
	pSetFg.Call(h)
	return true
}

// browse opens the page in an Edge window, for a PC without WebView2.
func browse(link string) error {
	for _, e := range []string{"msedge.exe", "chrome.exe"} {
		if p := appPath(e); p != "" {
			return exec.Command(p, "--app="+link).Start()
		}
	}
	return exec.Command(filepath.Join(win.WindowsDir(), "explorer.exe"), link).Start()
}

type window struct {
	hwnd, ctl, view uintptr
	link, home      string // home: the address of our own page, the only one that may give orders
	dir             string
	tone            uint32 // the page's colour, as Windows wants it
	light           bool
	brush           uintptr
	err             error
	up              bool
}

// runWindow shows the page until its window is closed.
func runWindow(link, dir string, bare bool) error {
	if !strings.HasPrefix(link, "http://127.0.0.1:") {
		return errors.New("that isn't LookyLook's own page")
	}
	if showWindow(link) {
		return nil
	}
	lib := webViewDLL()
	if lib == "" {
		return errors.New("WebView2 isn't installed")
	}
	make1 := syscall.NewLazyDLL(lib).NewProc("CreateWebViewEnvironmentWithOptionsInternal")
	if err := make1.Find(); err != nil {
		return err
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if pDpiAware.Find() == nil {
		pDpiAware.Call(^uintptr(3)) // sharp on every screen
	}
	pCoInit.Call(0, 2)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	waitForEdge(dir)
	opts := uintptr(0)
	if bare {
		opts = startOptions("--disable-gpu")
	}
	home := link[:strings.Index(link[7:], "/")+8]
	w := &window{link: link, home: home, dir: dir, tone: 0x1c120d}
	w.recall()
	if err := w.open(windowClass(link)); err != nil {
		return err
	}
	env := onAnswer("4e8a3389-c9d8-4bd2-b6b5-124fee6cc14d", func(hr, env uintptr) {
		if int32(hr) < 0 || env == 0 {
			w.fail(fmt.Errorf("WebView2 didn't start (%#x)", uint32(hr)))
			return
		}
		ctl := onAnswer("6c4819f3-c9b7-4260-8127-c9f5bde7f68c", func(hr, ctl uintptr) {
			if int32(hr) < 0 || ctl == 0 {
				w.fail(fmt.Errorf("WebView2 has no window (%#x)", uint32(hr)))
				return
			}
			w.fail(w.fill(ctl))
		})
		w.fail(comCall(env, 3, w.hwnd, ctl))
	})
	if r, _, _ := make1.Call(1, 0, win.At(win.UTF16(dir)), opts, env); int32(r) < 0 {
		w.fail(fmt.Errorf("WebView2 refused (%#x)", uint32(r)))
	}
	m := make([]byte, 48)
	for {
		r, _, _ := pGetMsg.Call(uintptr(unsafe.Pointer(&m[0])), 0, 0, 0)
		if int32(r) <= 0 {
			break
		}
		pTranslate.Call(uintptr(unsafe.Pointer(&m[0])))
		pDispatch.Call(uintptr(unsafe.Pointer(&m[0])))
	}
	if w.up {
		return nil // it was open, so closing it is no failure
	}
	return w.err
}

func (w *window) fail(err error) {
	if err != nil && w.err == nil {
		w.err = err
		pKillWin.Call(w.hwnd)
	}
}

// open makes the frame and shows it at once in the page's colour, so that
// nothing flashes white while the page loads.
func (w *window) open(class string) error {
	inst, _, _ := win.ProcModuleHandle.Call(0)
	self, _ := os.Executable()
	var big, small uintptr
	pExeIcons.Call(win.At(win.UTF16(self)), 0, uintptr(unsafe.Pointer(&big)), uintptr(unsafe.Pointer(&small)), 1)
	arrow, _, _ := pLoadCursor.Call(0, 32512)
	name := win.UTF16(class)
	wc := win.Alloc(80)
	clear(wc)
	decode.Le.PutUint32(wc, 80)
	decode.Le.PutUint64(wc[8:], uint64(syscall.NewCallback(w.proc)))
	decode.Le.PutUint64(wc[24:], uint64(inst))
	decode.Le.PutUint64(wc[32:], uint64(big))
	decode.Le.PutUint64(wc[40:], uint64(arrow))
	decode.Le.PutUint64(wc[64:], uint64(win.At(name)))
	decode.Le.PutUint64(wc[72:], uint64(small))
	pRegClass.Call(win.Addr(wc))
	var work [4]int32 // the screen without the taskbar
	pSysParams.Call(0x30, 0, uintptr(unsafe.Pointer(&work[0])), 0)
	sw, sh := work[2]-work[0], work[3]-work[1]
	wd, ht := sw*88/100, sh*90/100
	h, _, e := pCreateWin.Call(0, win.At(name), win.At(win.UTF16("LookyLook")), 0xCF0000, uintptr(work[0]+(sw-wd)/2), uintptr(work[1]+(sh-ht)/2), uintptr(wd), uintptr(ht), 0, 0, inst, 0)
	runtime.KeepAlive(name)
	runtime.KeepAlive(wc)
	if h == 0 {
		return fmt.Errorf("no window: %w", e)
	}
	w.hwnd = h
	w.paint()
	pSetWinPos.Call(h, 0, 0, 0, 0, 0, 0x37) // asks for the frame again, now without a title bar
	if b, err := os.ReadFile(filepath.Join(w.dir, "place")); err == nil && len(b) == 44 && decode.Le.Uint32(b) == 44 {
		if s := decode.Le.Uint32(b[8:]); s != 3 { // maximised, or not
			decode.Le.PutUint32(b[8:], 1)
		}
		pSetPlace.Call(h, uintptr(unsafe.Pointer(&b[0])))
	} else {
		pShowWin.Call(h, 1)
	}
	pSetFg.Call(h)
	return nil
}

func (w *window) proc(h, msg, wp, lp uintptr) uintptr {
	switch msg {
	case 0x83: // how much of the window is frame
		if wp == 0 {
			break
		}
		top := (*int32)(win.Ptr(lp + 4))
		was := *top
		pDefWin.Call(h, msg, wp, lp)
		*top = was
		if z, _, _ := pIsZoomed.Call(h); z != 0 { // a maximised window hangs over the edge by its frame
			d, _, _ := pWinDpi.Call(h)
			a, _, _ := pSysMetric.Call(33, d)
			b, _, _ := pSysMetric.Call(92, d)
			*top += int32(a + b)
		}
		return 0
	case 0x14: // the bare window, before the page is there
		var r [4]int32
		pClientRect.Call(h, uintptr(unsafe.Pointer(&r[0])))
		pFillRect.Call(wp, uintptr(unsafe.Pointer(&r[0])), w.brush)
		return 1
	case 5: // size
		w.fit()
		if w.view != 0 {
			s := "restored"
			if wp == 2 {
				s = "maximised"
			}
			comCall(w.view, 33, win.At(win.UTF16(s)))
		}
		if w.ctl != 0 {
			comCall(w.ctl, 4, uintptr(model.B2i(wp != 1))) // a minimised page rests
		}
		return 0
	case 3: // moved
		if w.ctl != 0 {
			comCall(w.ctl, 23)
		}
	case 7: // got the keyboard
		if w.ctl != 0 {
			comCall(w.ctl, 12, 0)
		}
	case 0x24: // smallest size
		d, _, _ := pWinDpi.Call(h)
		if d == 0 {
			d = 96
		}
		*(*int32)(win.Ptr(lp + 24)), *(*int32)(win.Ptr(lp + 28)) = int32(720*d/96), int32(480*d/96)
		return 0
	case 0x2E0: // another screen, another scale
		r := *(*[4]int32)(win.Ptr(lp))
		pSetWinPos.Call(h, 0, uintptr(r[0]), uintptr(r[1]), uintptr(r[2]-r[0]), uintptr(r[3]-r[1]), 0x14)
		return 0
	case 0x112: // Alt by itself would move the keys to a menu this window doesn't have
		if wp&0xFFF0 == 0xF100 && lp == 0 {
			return 0
		}
	case 0x10: // close
		w.remember()
		if w.ctl != 0 {
			c := w.ctl
			w.ctl, w.view = 0, 0
			comCall(c, 24)
		}
		pKillWin.Call(h)
		return 0
	case 2:
		pPostQuit.Call(0)
		return 0
	}
	r, _, _ := pDefWin.Call(h, msg, wp, lp)
	return r
}

func (w *window) fit() {
	if w.ctl == 0 {
		return
	}
	var r [4]int32
	pClientRect.Call(w.hwnd, uintptr(unsafe.Pointer(&r[0])))
	if r[2] > 0 && r[3] > 0 {
		comCall(w.ctl, 6, uintptr(unsafe.Pointer(&r[0])))
	}
}

// fill puts the page into the window.
func (w *window) fill(ctl uintptr) error {
	comCall(ctl, 1) // keep it
	var view, set, set9, ctl2 uintptr
	if err := comCall(ctl, 25, uintptr(unsafe.Pointer(&view))); err != nil {
		return err
	}
	if err := comCall(view, 3, uintptr(unsafe.Pointer(&set))); err != nil {
		return err
	}
	id := comID("0528a73b-e92d-49f4-927a-e547dddaa37d")
	if err := comCall(set, 0, uintptr(unsafe.Pointer(&id)), uintptr(unsafe.Pointer(&set9))); err != nil {
		return errors.New("WebView2 is too old for a window without a title bar")
	}
	if err := comCall(set9, 38, 1); err != nil { // the page says where the window can be dragged
		return err
	}
	comCall(set, 10, 0)  // no address in the corner when pointing at a link
	comCall(set9, 28, 0) // no autofill
	id = comID("c979903e-d4ca-4228-92eb-47ee3fa96eab")
	if comCall(ctl, 0, uintptr(unsafe.Pointer(&id)), uintptr(unsafe.Pointer(&ctl2))) == nil {
		t := w.tone
		comCall(ctl2, 27, uintptr(0xff|t&0xff<<8|t>>8&0xff<<16|t>>16&0xff<<24))
	}
	var token int64
	tk := uintptr(unsafe.Pointer(&token))
	comCall(view, 34, onAnswer("57213f19-00e6-49fa-8e07-898ea01ecbd2", func(_, e uintptr) {
		if strings.HasPrefix(comText(e, 3), w.home) {
			w.order(comText(e, 5))
		}
	}), tk)
	comCall(view, 44, onAnswer("d4c185fe-c81c-4989-97af-2d3fa7ab5651", func(_, e uintptr) {
		u := comText(e, 3)
		comCall(e, 6, 1)
		if strings.HasPrefix(u, "https://") || strings.HasPrefix(u, "http://") { // links open in the person's own browser
			win.ProcShellExecute.Call(0, win.At(win.UTF16("open")), win.At(win.UTF16(u)), 0, 0, 1)
		}
	}), tk)
	comCall(view, 46, onAnswer("f5f2b923-953e-4042-9f95-f3a118e1afd4", func(v, _ uintptr) {
		if t := comText(v, 48); t != "" && !strings.HasPrefix(t, "127.0.0.1") {
			pSetTitle.Call(w.hwnd, win.At(win.UTF16(t)))
		}
	}), tk)
	comCall(view, 25, onAnswer("79e0aea4-990b-42d9-aa1d-0fcc2e5bc7f1", func(v, e uintptr) {
		var kind int32
		comCall(e, 3, uintptr(unsafe.Pointer(&kind)))
		switch kind {
		case 0: // everything is gone
			pPostMsg.Call(w.hwnd, 0x10, 0, 0)
		case 1: // only the page
			comCall(v, 31)
		}
	}), tk)
	w.ctl, w.view = ctl, view
	w.fit()
	if err := comCall(view, 5, win.At(win.UTF16(w.link))); err != nil {
		return err
	}
	w.up = true
	comCall(ctl, 12, 0)
	return nil
}

// order does what the page's own window buttons ask for.
func (w *window) order(s string) {
	z, _, _ := pIsZoomed.Call(w.hwnd)
	switch what, rest, _ := strings.Cut(s, " "); what {
	case "minimise":
		pShowWin.Call(w.hwnd, 6)
	case "maximise":
		pShowWin.Call(w.hwnd, uintptr(3+6*model.B2i(z != 0)))
	case "close":
		pPostMsg.Call(w.hwnd, 0x10, 0, 0)
	case "stretch": // the top edge, which the page covers
		if z == 0 {
			pLetGo.Call()
			pPostMsg.Call(w.hwnd, 0xA1, 12, 0)
		}
	case "hello":
		s := "restored"
		if z != 0 {
			s = "maximised"
		}
		comCall(w.view, 33, win.At(win.UTF16(s)))
	case "tone": // "tone 1b2229 dark"
		hex, mode, _ := strings.Cut(rest, " ")
		v, err := strconv.ParseUint(hex, 16, 24)
		if err != nil || len(hex) != 6 {
			return
		}
		w.tone, w.light = uint32(v>>16|v&0xff00|v&0xff<<16), mode == "light"
		w.paint()
		os.WriteFile(filepath.Join(w.dir, "tone"), []byte(rest), 0o644)
	}
}

func (w *window) recall() {
	b, _ := os.ReadFile(filepath.Join(w.dir, "tone"))
	hex, mode, _ := strings.Cut(string(b), " ")
	if v, err := strconv.ParseUint(hex, 16, 24); err == nil && len(hex) == 6 {
		w.tone, w.light = uint32(v>>16|v&0xff00|v&0xff<<16), mode == "light"
	}
}

// paint gives the frame the theme's colour.
func (w *window) paint() {
	old := w.brush
	w.brush, _, _ = pBrush.Call(uintptr(w.tone))
	if old != 0 {
		pDelete.Call(old)
	}
	dark := uint32(model.B2i(!w.light))
	pDwmSet.Call(w.hwnd, 20, uintptr(unsafe.Pointer(&dark)), 4)
	pDwmSet.Call(w.hwnd, 34, uintptr(unsafe.Pointer(&w.tone)), 4) // the thin line around it, on Windows 11
	pRedraw.Call(w.hwnd, 0, 1)
}

func (w *window) remember() {
	b := make([]byte, 44)
	decode.Le.PutUint32(b, 44)
	if r, _, _ := pGetPlace.Call(w.hwnd, uintptr(unsafe.Pointer(&b[0]))); r != 0 {
		os.WriteFile(filepath.Join(w.dir, "place"), b, 0o644)
	}
}

// closeWindows closes every window that is open, so that nothing holds on to
// the program or its folder.
func closeWindows() {
	for i := 0; i < 20; i++ {
		any := false
		for _, p := range []string{"47811", "47812", "47813"} {
			if h, _, _ := pFindWindow.Call(win.At(win.UTF16("LookyLookWindow"+p)), 0); h != 0 {
				pPostMsg.Call(h, 0x10, 0, 0)
				any = true
			}
		}
		if !any {
			return
		}
		time.Sleep(150 * time.Millisecond)
	}
}
