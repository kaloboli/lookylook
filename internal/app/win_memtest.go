//go:build windows

package app

// A test build only: opens the real Board several times, each time with another
// way of drawing it, and writes down what each way takes.

import (
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	"unsafe"

	"lookylook/internal/decode"
	"lookylook/internal/demo"
	"lookylook/internal/hub"
	"lookylook/internal/model"
	"lookylook/internal/win"
)

var pQueryProc = win.Ntdll.NewProc("NtQueryInformationProcess")

type part struct {
	pid, parent uint32
	name, kind  string
	args        string
	mem         uint64
	cpu         int64 // 100 ns units
}

func commandLine(pid uint32) string {
	h, _, _ := win.ProcOpenProcess.Call(0x1000, 0, uintptr(pid))
	if h == 0 {
		return ""
	}
	defer win.CloseHandle(h)
	b := win.Alloc(65536)
	var n uint32
	if r, _, _ := pQueryProc.Call(h, 60, win.Addr(b), uintptr(len(b)), uintptr(unsafe.Pointer(&n))); r != 0 {
		return ""
	}
	return win.Wstr(uintptr(decode.Le.Uint64(b[8:])), 32000)
}

var typeOf = regexp.MustCompile(`--type=([\w-]+)`)
var subOf = regexp.MustCompile(`--utility-sub-type=(\w+)`)

// family lists a process and everything it started. Memory is counted the way Task Manager does.
func family(root uint32) []part {
	b := win.Alloc(4 << 20)
	var n uint32
	if r, _, _ := win.ProcNtQuery.Call(5, win.Addr(b), uintptr(len(b)), uintptr(unsafe.Pointer(&n))); r != 0 {
		return nil
	}
	all := map[uint32]part{}
	for o := 0; ; {
		p := b[o:]
		pid := uint32(decode.Le.Uint64(p[80:]))
		q := part{pid: pid, parent: uint32(decode.Le.Uint64(p[88:])), mem: decode.Le.Uint64(p[8:]), cpu: int64(decode.Le.Uint64(p[40:]) + decode.Le.Uint64(p[48:]))}
		if a := decode.Le.Uint64(p[64:]); a != 0 {
			q.name = win.Wstr(uintptr(a), 260)
		}
		all[pid] = q
		next := decode.Le.Uint32(p)
		if next == 0 {
			break
		}
		o += int(next)
	}
	in := map[uint32]bool{root: true}
	for grew := true; grew; {
		grew = false
		for id, p := range all {
			if !in[id] && in[p.parent] && strings.EqualFold(p.name, "msedgewebview2.exe") {
				in[id], grew = true, true
			}
		}
	}
	var out []part
	for id := range in {
		p, ok := all[id]
		if !ok {
			continue
		}
		p.args = commandLine(id)
		switch m := subOf.FindStringSubmatch(p.args); {
		case id == root:
			p.kind = "host"
		case m != nil:
			p.kind = m[1]
		default:
			p.kind = "manager"
			if m := typeOf.FindStringSubmatch(p.args); m != nil {
				p.kind = m[1]
			}
		}
		out = append(out, p)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].mem > out[j].mem })
	return out
}

func memTest(out string, port string) error {
	ways := []struct{ name, args, path string }{
		{"today's style", "", ""},
		{"flat, no icons, every 2 s, no graphics card", "--disable-gpu --in-process-gpu", "?lean=2"},
		{"bare text page", "", "lite.html"},
		{"bare text page, no graphics card", "--disable-gpu --in-process-gpu", "lite.html"},
		{"empty page, no graphics card", "--disable-gpu --in-process-gpu", "ping"},
		{"today's style, no graphics card", "--disable-gpu", ""},
	}
	if n, err := strconv.Atoi(os.Getenv("LOOKYLOOK_WAY")); err == nil {
		ways = ways[n : n+1]
	}
	self, _ := os.Executable()
	var sb strings.Builder
	w, _, _ := win.User32.NewProc("GetSystemMetrics").Call(0)
	h, _, _ := win.User32.NewProc("GetSystemMetrics").Call(1)
	fmt.Fprintf(&sb, "LookyLook memory test, %s, screen %d x %d\r\n", model.Version, w, h)
	line := func(when string, ps []part, before map[uint32]int64, secs float64) {
		var sum uint64
		var cpu int64
		var s []string
		for _, p := range ps {
			sum += p.mem
			if c, ok := before[p.pid]; ok {
				cpu += p.cpu - c
			}
			s = append(s, fmt.Sprintf("%s %.1f", p.kind, float64(p.mem)/1048576))
		}
		fmt.Fprintf(&sb, "  %s: %.1f MB, %.1f%% of one core (%s)\r\n", when, float64(sum)/1048576, float64(cpu)/1e5/secs, strings.Join(s, ", "))
	}
	closeOnly(port)
	time.Sleep(4 * time.Second)
	for i, y := range ways {
		link := "http://127.0.0.1:" + port + "/" + y.path
		c := exec.Command(self, "-window", link)
		c.Env = append(os.Environ(), "LOOKYLOOK_BROWSER="+y.args)
		if err := c.Start(); err != nil {
			return err
		}
		root := uint32(c.Process.Pid)
		gone := make(chan struct{})
		go func() { c.Wait(); close(gone) }()
		time.Sleep(18 * time.Second)
		was, t0 := map[uint32]int64{}, time.Now()
		for _, p := range family(root) {
			was[p.pid] = p.cpu
		}
		time.Sleep(14 * time.Second)
		ps := family(root)
		took := y.args == ""
		for _, p := range ps {
			took = took || p.kind == "manager" && strings.Contains(p.args, strings.Fields(y.args)[0])
		}
		fmt.Fprintf(&sb, "\r\n%s [%s] taken up: %v\r\n", y.name, y.args, took)
		line("open", ps, was, time.Since(t0).Seconds())
		if os.Getenv("LOOKYLOOK_WAY") != "" {
			time.Sleep(25 * time.Second)
			line("half a minute later", family(root), was, time.Since(t0).Seconds())
		} else if i == 0 {
			hw, _, _ := pFindWindow.Call(win.At(win.UTF16(windowClass(link))), 0)
			pShowWin.Call(hw, 6)
			time.Sleep(15 * time.Second)
			line("minimised", family(root), nil, 1)
		}
		closeOnly(port)
		select {
		case <-gone:
		case <-time.After(8 * time.Second):
			c.Process.Kill()
		}
		for j := 0; j < 20; j++ { // Edge has to be gone, or the next one joins it
			left := false
			for _, p := range ps {
				if h, _, _ := win.ProcOpenProcess.Call(0x100000, 0, uintptr(p.pid)); h != 0 {
					r, _, _ := win.Kernel32.NewProc("WaitForSingleObject").Call(h, 0)
					left = left || r != 0
					win.CloseHandle(h)
				}
			}
			if !left {
				break
			}
			time.Sleep(500 * time.Millisecond)
		}
		if err := os.WriteFile(out, []byte(sb.String()), 0o644); err != nil {
			return err
		}
	}
	return nil
}

// memTestMain brings its own demo recorder and a folder of its own, so the
// installed LookyLook, its settings and its recordings stay out of it.
func memTestMain(ask bool) {
	self, _ := os.Executable()
	out := filepath.Join(filepath.Dir(self), "LookyLook-memory.txt")
	if ask {
		if os.Getenv("LOOKYLOOK_QUIET") == "" {
			if r, _, _ := win.ProcMessageBox.Call(0, win.At(win.UTF16("This opens and closes a LookyLook window with demo data six times, to measure what each style takes with your graphics card. It needs about four minutes. Your own LookyLook isn't touched.\n\nLeave the windows alone until the result opens.")), win.At(win.UTF16("LookyLook memory test")), 0x41); r != 1 {
				return
			}
		}
		tmp, err := os.MkdirTemp("", "lookylook-memtest")
		if err != nil {
			say(err.Error())
			return
		}
		defer os.RemoveAll(tmp)
		os.Setenv("LOCALAPPDATA", tmp)
		h, err := hub.New(filepath.Join(tmp, "demo"), true)
		if err != nil {
			say(err.Error())
			return
		}
		defer h.Close()
		s, ln, err := NewServer(h)
		if err != nil {
			say(err.Error())
			return
		}
		stop := make(chan struct{})
		defer close(stop)
		go demo.New(h).Run(1.5, stop)
		go http.Serve(ln, s)
		link := s.Link()
		_, rest, _ := strings.Cut(link, "127.0.0.1:")
		port, _, _ := strings.Cut(rest, "/")
		c := exec.Command(self, "-window", link) // signs in once
		if err := c.Start(); err != nil {
			say(err.Error())
			return
		}
		go c.Wait()
		time.Sleep(12 * time.Second)
		closeOnly(port)
		time.Sleep(4 * time.Second)
		if err := memTest(out, port); err != nil {
			say("The test stopped: " + err.Error())
			return
		}
		if os.Getenv("LOOKYLOOK_QUIET") == "" {
			exec.Command("notepad.exe", out).Start()
		}
		return
	}
	if err := memTest(out, "47811"); err != nil {
		say("The test stopped: " + err.Error())
	}
}

func closeOnly(port string) {
	for i := 0; i < 20; i++ {
		h, _, _ := pFindWindow.Call(win.At(win.UTF16("LookyLookWindow"+port)), 0)
		if h == 0 {
			return
		}
		pPostMsg.Call(h, 0x10, 0, 0)
		time.Sleep(150 * time.Millisecond)
	}
}
