//go:build windows

package record

import (
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"lookylook/internal/hub"
	"lookylook/internal/model"
)

// TestOwnWindow opens the real window from a file that an update has renamed, and
// checks that it and the Edge processes drawing it all count as LookyLook, with
// the same memory as Windows itself reports. It needs a screen and WebView2.
func TestOwnWindow(t *testing.T) {
	if os.Getenv("LOOKYLOOK_WINDOW") == "" {
		t.Skip("set LOOKYLOOK_WINDOW to run this")
	}
	exe := filepath.Join(t.TempDir(), "LookyLook.exe")
	if b, err := exec.Command("go", "build", "-ldflags", "-H windowsgui", "-o", exe, "lookylook/cmd/lookylook").CombinedOutput(); err != nil {
		t.Fatal(string(b))
	}
	seen := make(chan struct{}, 9)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		w.Write([]byte("<title>Own</title><p>Hello"))
		seen <- struct{}{}
	}))
	defer srv.Close()
	home, err := os.MkdirTemp("", "own") // WebView2 lets go of it late
	if err != nil {
		t.Fatal(err)
	}
	c := exec.Command(exe, "-window", srv.URL+"/in")
	c.Env = append(os.Environ(), "LOCALAPPDATA="+home)
	if err := c.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { c.Process.Kill(); c.Wait(); time.Sleep(2 * time.Second) }()
	select {
	case <-seen:
	case <-time.After(60 * time.Second):
		t.Fatal("the window never asked for its page")
	}
	time.Sleep(4 * time.Second)
	if err := os.Rename(exe, exe+".1798501215123456789.old"); err != nil {
		t.Fatal(err)
	}
	h, err := hub.New(t.TempDir(), true)
	if err != nil {
		t.Fatal(err)
	}
	defer h.Close()
	r := New(h)
	r.procs.self, r.procs.own = exe, model.HashID(exe)
	if err := r.procs.Sample(time.Now().UnixMilli()); err != nil {
		t.Fatal(err)
	}
	n, edge, sum := 0, 0, 0.0
	var pids []string
	for pid, p := range r.procs.m {
		if p.app == r.procs.own {
			n++
			sum += float64(p.ws) / 1048576
			pids = append(pids, strconv.Itoa(int(pid)))
			if strings.EqualFold(p.exe, "msedgewebview2.exe") {
				edge++
			}
		}
	}
	if n != edge+1 || edge < 3 {
		t.Fatalf("%d processes, %d of them Edge's", n, edge)
	}
	b, err := exec.Command("powershell", "-NoProfile", "-Command", `$p=@(`+strings.Join(pids, ",")+`); $s=0; Get-CimInstance Win32_PerfRawData_PerfProc_Process | ? {$p -contains $_.IDProcess} | % {$s+=$_.WorkingSetPrivate}; [int64]$s`).Output()
	if err != nil {
		t.Fatal(err)
	}
	says, _ := strconv.ParseFloat(strings.TrimSpace(string(b)), 64)
	says /= 1048576
	t.Logf("%d processes, %.1f MB here, %.1f MB according to Windows", n, sum, says)
	if says < 10 || sum < says*.85 || sum > says*1.15 {
		t.Errorf("counted %.1f MB, Windows says %.1f MB", sum, says)
	}
}
