//go:build windows

package app

import (
	"bytes"
	"encoding/xml"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
	"unicode/utf16"
	"unsafe"

	"lookylook"
	"lookylook/internal/decode"
	"lookylook/internal/demo"
	"lookylook/internal/hub"
	"lookylook/internal/mini"
	"lookylook/internal/model"
	"lookylook/internal/record"
	"lookylook/internal/update"
	"lookylook/internal/win"
)

var trayPNG = lookylook.TrayPNG

type app struct {
	h     *hub.Hub
	s     *Server
	r     *record.Recorder
	auto  sync.Mutex
	state int // 0 unknown, 1 on, 2 off
	quit  sync.Once
	bare  atomic.Bool // how the window was last asked to draw
	mini  *mini.Window
}

func say(text string) {
	win.ProcMessageBox.Call(0, win.At(win.UTF16(text)), win.At(win.UTF16("LookyLook")), 0x40)
}

// wake asks a copy that is already running to show its window.
func wake() bool {
	c := http.Client{Timeout: 700 * time.Millisecond, Transport: &http.Transport{Proxy: nil}}
	for _, p := range []int{47811, 47812, 47813} {
		r, err := c.Get(fmt.Sprintf("http://127.0.0.1:%d/ping", p))
		if err != nil {
			continue
		}
		b, _ := io.ReadAll(io.LimitReader(r.Body, 16))
		r.Body.Close()
		if string(b) != "lookylook" {
			continue
		}
		q, _ := http.NewRequest("POST", fmt.Sprintf("http://127.0.0.1:%d/open", p), nil)
		q.Header.Set("X-LookyLook", "1")
		if r, err := c.Do(q); err == nil {
			r.Body.Close()
			return true
		}
	}
	return false
}

// running says which version of LookyLook is already recording, or "" if none is.
func running() string {
	c := http.Client{Timeout: 700 * time.Millisecond, Transport: &http.Transport{Proxy: nil}}
	get := func(p int, path string) (string, int) {
		r, err := c.Get(fmt.Sprintf("http://127.0.0.1:%d%s", p, path))
		if err != nil {
			return "", 0
		}
		defer r.Body.Close()
		b, _ := io.ReadAll(io.LimitReader(r.Body, 32))
		return string(b), r.StatusCode
	}
	for _, p := range []int{47811, 47812, 47813} {
		b, _ := get(p, "/ping")
		if b == oldPing {
			return "0" // any version under the old name makes way for this one
		}
		if b == "lookylook" {
			if v, code := get(p, "/version"); code == 200 && len(v) < 12 {
				return renumbered(v)
			}
			return "0"
		}
	}
	return ""
}

var pFindWindow = win.User32.NewProc("FindWindowW")

// trayWindow finds the hidden window of a copy that is recording, under either name.
func trayWindow() uintptr {
	h, _, _ := pFindWindow.Call(win.At(win.UTF16("LookyLookTray")), 0)
	if h == 0 {
		h, _, _ = pFindWindow.Call(win.At(win.UTF16(oldTray)), 0)
	}
	return h
}

// takeOver asks an older copy to save and quit, the same way its own menu does.
func takeOver() bool {
	h := trayWindow()
	if h == 0 {
		return running() == ""
	}
	log.Print("asking the older version to close")
	pPostMsg.Call(h, 0x111, 3, 0)
	for i := 0; i < 60; i++ {
		time.Sleep(250 * time.Millisecond)
		if trayWindow() == 0 && running() == "" {
			time.Sleep(1500 * time.Millisecond) // let it finish writing
			return true
		}
	}
	return false
}

// elevate starts this program again with administrator rights and says whether it could.
func elevate() bool {
	self, _ := os.Executable()
	var args []string
	for _, a := range os.Args[1:] {
		args = append(args, syscall.EscapeArg(a))
	}
	args = append(args, "-elevated")
	r, _, _ := win.ProcShellExecute.Call(0, win.At(win.UTF16("runas")), win.At(win.UTF16(self)), win.At(win.UTF16(strings.Join(args, " "))), 0, 1)
	return r > 32
}

func Main() {
	pretend := flag.Bool("demo", false, "show scripted demo data instead of this PC")
	dir := flag.String("dir", "", "where to keep recordings")
	background := flag.Bool("background", false, "started by Windows")
	elevated := flag.Bool("elevated", false, "")
	noui := flag.Bool("noui", false, "")
	portable := flag.Bool("portable", false, "run from where it is, without installing")
	remove := flag.Bool("uninstall", false, "take LookyLook off this PC")
	guard := flag.String("guard", "", "")
	updated := flag.Bool("updated", false, "")
	quietly := flag.Bool("quiet", false, "with -uninstall: ask nothing and keep the recordings")
	page := flag.String("window", "", "")
	bare := flag.Bool("bare", false, "")
	flag.Parse()

	if *page != "" {
		if err := runWindow(*page, filepath.Join(dataDir(), "window"), *bare); err != nil {
			if f, e := os.OpenFile(filepath.Join(dataDir(), "window.log"), os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o644); e == nil {
				fmt.Fprintln(f, time.Now().Format(time.DateTime), err)
				f.Close()
			}
			browse(*page)
		}
		return
	}

	if *remove {
		if !*elevated && !win.IsAdmin() {
			if !elevate() {
				os.Exit(1)
			}
			return
		}
		if err := uninstall(*quietly); err != nil {
			if !*quietly {
				say(err.Error())
			}
			os.Exit(1)
		}
		return
	}
	if *guard != "" {
		if f, err := os.OpenFile(filepath.Join(dataDir(), "lookylook.log"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644); err == nil {
			log.SetOutput(f)
		}
		if why := guardUpdate(*guard); why != "" {
			log.Printf("update to %s failed: %s", *guard, why)
		} else {
			log.Printf("update to %s worked", *guard)
		}
		return
	}
	old := ""
	if !*pretend {
		if old = running(); old != "" && !update.Newer(model.Version, old) {
			if !*noui {
				wake()
			}
			return
		}
	}
	if !*pretend && !*elevated && !win.IsAdmin() {
		if elevate() {
			return
		}
		// Declined. Carry on with what Windows allows without it.
	}
	if old != "" && !takeOver() {
		if *updated {
			os.Exit(1) // the guard deals with it
		}
		say("An older version is still recording.\n\nRight-click its icon next to the clock, choose Stop recording and quit, then open this file again.")
		return
	}
	if !*pretend && *dir == "" && win.IsAdmin() { // without those rights the old program can't be cleared away either
		moveData(filepath.Dir(dataDir()))
	}
	if *dir != "" {
		*portable = true // a folder of its own means a copy for trying things
	} else {
		*dir = dataDir()
		if *pretend {
			*dir = filepath.Join(os.TempDir(), "LookyLook demo")
			os.RemoveAll(*dir)
		}
	}
	if !*pretend {
		win.ProcCreateMutex.Call(0, 0, win.At(win.UTF16(oldLock))) // so the old program doesn't start beside this one
		m, _, e := win.ProcCreateMutex.Call(0, 0, win.At(win.UTF16(`Local\LookyLookRecorder`)))
		if m != 0 && e == syscall.Errno(183) {
			wake()
			return
		}
	}
	if err := os.MkdirAll(*dir, 0o755); err != nil {
		say("Can't create the recording folder.\n\n" + err.Error())
		return
	}
	lp := filepath.Join(*dir, "lookylook.log")
	if st, err := os.Stat(lp); err == nil && st.Size() > 1<<20 {
		os.Rename(lp, lp+".old")
	}
	if f, err := os.OpenFile(lp, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644); err == nil {
		log.SetOutput(f)
		debug.SetCrashOutput(f, debug.CrashOptions{})
	}
	log.Printf("LookyLook %s starting, admin %v, args %v", model.Version, win.IsAdmin(), os.Args[1:])
	debug.SetGCPercent(50)
	debug.SetMemoryLimit(300 << 20)

	h, err := hub.New(*dir, *pretend)
	if err != nil {
		say("Can't open the recording folder.\n\n" + err.Error())
		return
	}
	s, ln, err := NewServer(h)
	if err != nil {
		say("Can't start the local page.\n\n" + err.Error())
		return
	}
	a := &app{h: h, s: s}
	a.bare.Store(h.Settings().Bare)
	a.mini = mini.New(h, a.OpenUI, func() { a.setMode("full") }, a.showing)
	// Nobody is asked when Windows or an update started it: it comes back as it was.
	s.greeting(*background || *noui)
	h.SetControl(a)
	inMini := a.showMini()
	stop := make(chan struct{})
	if *pretend {
		go demo.New(h).Run(1.5, stop)
	} else {
		a.r = record.New(h)
		a.r.Start()
		if !*portable {
			s.up.Dir, s.up.Apply, s.up.Failed = cleanUpdateDir, a.switchTo, func() string { return updateFailed(*dir) }
			if why := s.up.Failed(); why != "" {
				s.up.Set(func(u *update.State) { u.Err = why })
			}
			go a.settle()
		}
	}
	go http.Serve(ln, s)
	if !*noui && !inMini && (!*background || h.Settings().OpenUI) {
		if *background {
			time.AfterFunc(8*time.Second, a.OpenUI) // let the desktop settle first
		} else {
			time.AfterFunc(300*time.Millisecond, a.OpenUI)
		}
	}
	a.tray()
	close(stop)
	a.close()
}

func (a *app) close() {
	a.quit.Do(func() {
		a.mini.Set(false)
		if a.r != nil {
			a.r.Stop()
		}
		a.h.Close()
		ms, _ := filepath.Glob(filepath.Join(a.h.Store().Dir, "trying-*"))
		for _, m := range ms {
			os.Remove(m)
		}
		log.Print("closed")
	})
}

func (a *app) Apply(s hub.Settings) {
	if a.bare.Swap(s.Bare) != s.Bare {
		go a.reopen()
	}
	a.showMini()
	if a.r != nil {
		a.r.Apply(s)
	}
}

// showMini opens or closes the mini window, whichever the settings say. While the
// welcome screen is still asking, there is none.
func (a *app) showMini() bool {
	on := a.h.Settings().Mode == "mini" && !a.s.greet()
	a.mini.Set(on)
	return on
}

func (a *app) setMode(m string) {
	n := a.h.Settings()
	n.Mode = m
	a.h.KeepSettings(n)
}

// showing says whether the whole LookyLook is on the screen. The mini window
// waits while it is, and comes back when it's closed or minimised.
func (a *app) showing() bool {
	h, _, _ := pFindWindow.Call(win.At(win.UTF16(windowClass(a.s.address()))), 0)
	if h == 0 {
		return false
	}
	r, _, _ := pIsIconic.Call(h)
	return r == 0
}

func (a *app) closeWindow() {
	if h, _, _ := pFindWindow.Call(win.At(win.UTF16(windowClass(a.s.address()))), 0); h != 0 {
		pPostMsg.Call(h, 0x10, 0, 0)
	}
}

func (a *app) Dress(c map[string]string) { a.mini.Dress(c) }

func (a *app) Icon(i *model.AppInfo) []byte {
	if i.Path == "" || a.r == nil {
		return nil
	}
	return record.FileIcon(i.Path)
}

// ---- opening the page, without passing administrator rights to the browser ----

func appPath(exe string) string {
	for _, r := range []syscall.Handle{syscall.HKEY_LOCAL_MACHINE, syscall.HKEY_CURRENT_USER} {
		if p := strings.Trim(win.RegGet(r, `SOFTWARE\Microsoft\Windows\CurrentVersion\App Paths\`+exe, ""), `"`); p != "" && win.FileExists(p) {
			return p
		}
	}
	return ""
}

func (a *app) OpenUI() {
	link := a.s.Link()
	if showWindow(link) {
		return
	}
	if edge := appPath("msedge.exe"); edge != "" {
		a.s.carryLooks(func(link string) error { return runAsDesktopUser(edge, "--window-size=420,220 --app="+link) })
	}
	exe, err := os.Executable()
	args := "-window " + link
	if a.h.Settings().Bare {
		args = "-bare " + args
	}
	if err != nil {
		exe, args = filepath.Join(win.WindowsDir(), "explorer.exe"), `"`+link+`"`
	}
	if err := runAsDesktopUser(exe, args); err != nil {
		log.Printf("open: %v", err)
		if !win.IsAdmin() {
			exec.Command(exe, strings.Fields(args)...).Start()
			return
		}
		if err := runAsDesktopUser(filepath.Join(win.WindowsDir(), "explorer.exe"), `"`+link+`"`); err != nil {
			say("Open this address in your browser within two minutes:\n\n" + a.s.Link())
		}
	}
}

// reopen closes the window and opens it again, because Edge only reads how it
// should draw when it starts. Without a window there is nothing to do.
func (a *app) reopen() {
	time.Sleep(300 * time.Millisecond) // the page's request gets its answer first
	class := win.UTF16(windowClass(a.s.Link()))
	for i := 0; i < 60; i++ {
		h, _, _ := pFindWindow.Call(win.At(class), 0)
		if h == 0 {
			if i > 0 {
				a.OpenUI()
			}
			return
		}
		if i%20 == 0 {
			pPostMsg.Call(h, 0x10, 0, 0)
		}
		time.Sleep(100 * time.Millisecond)
	}
	log.Print("the window didn't close, so it keeps drawing as before")
}

func runAsDesktopUser(exe, args string) error {
	hw, _, _ := win.ProcShellWindow.Call()
	if hw == 0 {
		return errors.New("the desktop is not ready")
	}
	var pid uint32
	win.ProcWindowPid.Call(hw, uintptr(unsafe.Pointer(&pid)))
	p, _, e := win.ProcOpenProcess.Call(0x400, 0, uintptr(pid))
	if p == 0 {
		return e
	}
	defer win.CloseHandle(p)
	var t, d uintptr
	if r, _, e := win.ProcOpenToken.Call(p, 2, uintptr(unsafe.Pointer(&t))); r == 0 {
		return e
	}
	defer win.CloseHandle(t)
	if r, _, e := win.ProcDupToken.Call(t, 0x18B, 0, 2, 1, uintptr(unsafe.Pointer(&d))); r == 0 {
		return e
	}
	defer win.CloseHandle(d)
	si := make([]byte, 104)
	decode.Le.PutUint32(si, 104)
	pi := make([]byte, 24)
	r, _, e := win.ProcCreateWithToken.Call(d, 0, win.At(win.UTF16(exe)), win.At(win.UTF16(`"`+exe+`" `+args)), 0, 0, 0, uintptr(unsafe.Pointer(&si[0])), uintptr(unsafe.Pointer(&pi[0])))
	if r == 0 {
		return e
	}
	win.CloseHandle(uintptr(decode.Le.Uint64(pi)))
	win.CloseHandle(uintptr(decode.Le.Uint64(pi[8:])))
	return nil
}

// ---- starting with Windows ----

const taskName = "LookyLook"

func quiet(name string, args ...string) *exec.Cmd {
	c := exec.Command(name, args...)
	c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
	return c
}

func installDir() string {
	p := os.Getenv("ProgramW6432")
	if p == "" {
		p = os.Getenv("ProgramFiles")
	}
	return filepath.Join(p, "LookyLook")
}

func (a *app) Autostart() (bool, string) {
	a.auto.Lock()
	defer a.auto.Unlock()
	if a.r == nil {
		return false, "Not in the demo"
	}
	if a.state == 0 {
		a.state = 2
		if quiet(filepath.Join(win.Sysdir, "schtasks.exe"), "/Query", "/TN", taskName).Run() == nil {
			a.state = 1
		}
	}
	if !win.IsAdmin() {
		return a.state == 1, "Needs administrator rights"
	}
	return a.state == 1, ""
}

func esc(s string) string {
	var b bytes.Buffer
	xml.EscapeText(&b, []byte(s))
	return b.String()
}

// SetAutostart asks Windows to start the installed copy at sign-in.
func (a *app) SetAutostart(on bool) error {
	if a.r == nil {
		return errors.New("this is the demo, so there is nothing to start")
	}
	if !win.IsAdmin() {
		return errors.New("LookyLook needs administrator rights for this. Close it, open it again and choose Yes")
	}
	a.auto.Lock()
	defer a.auto.Unlock()
	st := filepath.Join(win.Sysdir, "schtasks.exe")
	if !on {
		if out, err := quiet(st, "/Delete", "/TN", taskName, "/F").CombinedOutput(); err != nil {
			return fmt.Errorf("Windows refused: %s", strings.TrimSpace(string(out)))
		}
		a.state = 2
		return nil
	}
	exe, err := a.install()
	if err != nil {
		return err
	}
	user := os.Getenv("USERDOMAIN") + `\` + os.Getenv("USERNAME")
	x := `<?xml version="1.0" encoding="UTF-16"?>
<Task version="1.2" xmlns="http://schemas.microsoft.com/windows/2004/02/mit/task">
  <RegistrationInfo><Description>Records what this PC is doing so lag can be explained later.</Description></RegistrationInfo>
  <Triggers><LogonTrigger><Enabled>true</Enabled><UserId>` + esc(user) + `</UserId></LogonTrigger></Triggers>
  <Principals><Principal id="Author"><UserId>` + esc(user) + `</UserId><LogonType>InteractiveToken</LogonType><RunLevel>HighestAvailable</RunLevel></Principal></Principals>
  <Settings>
    <MultipleInstancesPolicy>IgnoreNew</MultipleInstancesPolicy>
    <DisallowStartIfOnBatteries>false</DisallowStartIfOnBatteries>
    <StopIfGoingOnBatteries>false</StopIfGoingOnBatteries>
    <AllowHardTerminate>true</AllowHardTerminate>
    <StartWhenAvailable>false</StartWhenAvailable>
    <Enabled>true</Enabled>
    <ExecutionTimeLimit>PT0S</ExecutionTimeLimit>
    <Priority>4</Priority>
  </Settings>
  <Actions Context="Author"><Exec><Command>` + esc(exe) + `</Command><Arguments>-background</Arguments></Exec></Actions>
</Task>`
	u := utf16.Encode([]rune(x))
	b := []byte{0xff, 0xfe}
	for _, c := range u {
		b = append(b, byte(c), byte(c>>8))
	}
	tf := filepath.Join(installDir(), "task.xml")
	if err := os.WriteFile(tf, b, 0o644); err != nil {
		return err
	}
	defer os.Remove(tf)
	if out, err := quiet(st, "/Create", "/TN", taskName, "/XML", tf, "/F").CombinedOutput(); err != nil {
		return fmt.Errorf("Windows refused: %s", strings.TrimSpace(string(out)))
	}
	a.state = 1
	return nil
}

// ---- the icon next to the clock ----

var (
	pRegClass   = win.User32.NewProc("RegisterClassExW")
	pCreateWin  = win.User32.NewProc("CreateWindowExW")
	pDefWin     = win.User32.NewProc("DefWindowProcW")
	pGetMsg     = win.User32.NewProc("GetMessageW")
	pDispatch   = win.User32.NewProc("DispatchMessageW")
	pPostQuit   = win.User32.NewProc("PostQuitMessage")
	pRegMsg     = win.User32.NewProc("RegisterWindowMessageW")
	pMkIcon     = win.User32.NewProc("CreateIconFromResourceEx")
	pMkMenu     = win.User32.NewProc("CreatePopupMenu")
	pAppendMenu = win.User32.NewProc("AppendMenuW")
	pTrack      = win.User32.NewProc("TrackPopupMenu")
	pKillMenu   = win.User32.NewProc("DestroyMenu")
	pCursorPos  = win.User32.NewProc("GetCursorPos")
	pSetFg      = win.User32.NewProc("SetForegroundWindow")
	pPostMsg    = win.User32.NewProc("PostMessageW")
	pNotify     = win.Shell32.NewProc("Shell_NotifyIconW")
)

func (a *app) tray() {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	inst, _, _ := win.ProcModuleHandle.Call(0)
	icon, _, _ := pMkIcon.Call(uintptr(unsafe.Pointer(&trayPNG[0])), uintptr(len(trayPNG)), 1, 0x30000, 32, 32, 0)
	again, _, _ := pRegMsg.Call(win.At(win.UTF16("TaskbarCreated")))
	nid := win.Alloc(976)
	show := func(hwnd uintptr) {
		clear(nid)
		decode.Le.PutUint32(nid, 976)
		decode.Le.PutUint64(nid[8:], uint64(hwnd))
		decode.Le.PutUint32(nid[16:], 1)
		decode.Le.PutUint32(nid[20:], 7)
		decode.Le.PutUint32(nid[24:], 0x8001)
		decode.Le.PutUint64(nid[32:], uint64(icon))
		tip := "LookyLook is recording"
		if a.h.Demo() {
			tip = "LookyLook demo"
		}
		for i, c := range utf16.Encode([]rune(tip)) {
			decode.Le.PutUint16(nid[40+i*2:], c)
		}
		pNotify.Call(0, win.Addr(nid))
	}
	cb := syscall.NewCallback(func(hwnd, msg, wp, lp uintptr) uintptr {
		switch {
		case msg == 0x8001:
			switch lp & 0xffff {
			case 0x202, 0x203:
				go a.OpenUI()
			case 0x205:
				a.menu(hwnd)
			}
			return 0
		case msg == 0x111: // menu choice
			switch wp & 0xffff {
			case 1:
				go a.OpenUI()
			case 2:
				go func() {
					on, _ := a.Autostart()
					if err := a.SetAutostart(!on); err != nil {
						say(model.UpFirst(err.Error()))
					}
				}()
			case 4:
				a.s.greeting(true)
				if a.h.Settings().Mode == "mini" {
					a.setMode("full")
				} else {
					a.setMode("mini")
					a.closeWindow()
				}
			case 5:
				a.mini.SetThrough(false)
			case 3:
				pNotify.Call(2, win.Addr(nid))
				pPostQuit.Call(0)
			}
			return 0
		case msg == 0x16 && wp != 0: // Windows is signing out or shutting down
			a.close()
			return 0
		case msg == again && again != 0:
			show(hwnd)
			return 0
		}
		r, _, _ := pDefWin.Call(hwnd, msg, wp, lp)
		return r
	})
	name := win.UTF16("LookyLookTray")
	wc := win.Alloc(80)
	clear(wc)
	decode.Le.PutUint32(wc, 80)
	decode.Le.PutUint64(wc[8:], uint64(cb))
	decode.Le.PutUint64(wc[24:], uint64(inst))
	decode.Le.PutUint64(wc[64:], uint64(win.At(name)))
	pRegClass.Call(win.Addr(wc))
	hwnd, _, e := pCreateWin.Call(0, win.At(name), win.At(name), 0, 0, 0, 0, 0, 0, 0, inst, 0)
	if hwnd == 0 {
		log.Printf("tray: %v", e)
		select {}
	}
	show(hwnd)
	m := make([]byte, 48)
	for {
		r, _, _ := pGetMsg.Call(uintptr(unsafe.Pointer(&m[0])), 0, 0, 0)
		if int32(r) <= 0 {
			break
		}
		pDispatch.Call(uintptr(unsafe.Pointer(&m[0])))
	}
	runtime.KeepAlive(name)
	runtime.KeepAlive(wc)
	runtime.KeepAlive(nid)
}

func (a *app) menu(hwnd uintptr) {
	mn, _, _ := pMkMenu.Call()
	pAppendMenu.Call(mn, 0, 1, win.At(win.UTF16("Open LookyLook")))
	inMini := a.h.Settings().Mode == "mini"
	pAppendMenu.Call(mn, uintptr(model.B2i(inMini))*8, 4, win.At(win.UTF16("Mini window")))
	if inMini && a.mini.Through() {
		pAppendMenu.Call(mn, 0, 5, win.At(win.UTF16("Let the mini window take clicks again")))
	}
	pAppendMenu.Call(mn, 0x800, 0, 0)
	if a.r != nil {
		fl := uintptr(0)
		if a.state == 1 {
			fl = 8
		}
		pAppendMenu.Call(mn, fl, 2, win.At(win.UTF16("Start with Windows")))
	}
	pAppendMenu.Call(mn, 0x800, 0, 0)
	pAppendMenu.Call(mn, 0, 3, win.At(win.UTF16("Stop recording and quit")))
	var pt [2]int32
	pCursorPos.Call(uintptr(unsafe.Pointer(&pt[0])))
	pSetFg.Call(hwnd)
	pTrack.Call(mn, 0, uintptr(pt[0]), uintptr(pt[1]), 0, hwnd, 0)
	pPostMsg.Call(hwnd, 0, 0, 0)
	pKillMenu.Call(mn)
}
