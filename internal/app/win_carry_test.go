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

	"lookylook/internal/win"
)

// TestCarryFromEdge chooses a theme in a real Edge, the way 1.5.5 did, and
// checks that LookyLook's own window opens in it. See TestWindow for how to run.
func TestCarryFromEdge(t *testing.T) {
	out := os.Getenv("LOOKYLOOK_WINDOW")
	if out == "" {
		t.Skip("set LOOKYLOOK_WINDOW to a folder to run this")
	}
	edge := appPath("msedge.exe")
	if edge == "" {
		t.Fatal("no Edge on this PC")
	}
	exe := filepath.Join(t.TempDir(), "LookyLook.exe")
	if b, err := exec.Command("go", "build", "-ldflags", "-H windowsgui", "-o", exe, "lookylook/cmd/lookylook").CombinedOutput(); err != nil {
		t.Fatal(string(b))
	}
	s := looksServer(t)
	s.before = true
	seeded := make(chan bool, 1)
	srv := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/seed":
			w.Header().Set("Content-Type", "text/html")
			w.Write([]byte(`<title>Seed</title><script>localStorage.setItem('bb.theme','"cobalt"');localStorage.setItem('bb.mode','"light"');localStorage.setItem('bb.lanes','["c"]');fetch('/seeded')</script>`))
		case "/seeded":
			select {
			case seeded <- true:
			default:
			}
		default:
			s.ServeHTTP(w, r)
		}
	})}
	home := strings.Split(s.Link(), "/in")[0]
	ln := listenOn(t, strings.TrimPrefix(home, "http://"))
	go srv.Serve(ln)
	defer srv.Close()

	profile, err := os.MkdirTemp("", "edge") // Edge lets go of it late, so it isn't the test's to clean up
	if err != nil {
		t.Fatal(err)
	}
	var started []*exec.Cmd
	open := func(link string) error {
		c := exec.Command(edge, "--user-data-dir="+profile, "--no-first-run", "--window-size=420,220", "--app="+link)
		started = append(started, c)
		return c.Start()
	}
	defer func() {
		for _, c := range started {
			c.Process.Kill()
		}
	}()
	if err := open(home + "/seed"); err != nil {
		t.Fatal(err)
	}
	select {
	case <-seeded:
	case <-time.After(60 * time.Second):
		t.Fatal("Edge never opened the first page")
	}
	time.Sleep(2 * time.Second)
	from := time.Now()
	s.carryLooks(open)
	t.Logf("handed over in %v: %v", time.Since(from), s.looks())
	if s.looks()["bb.theme"] != `"cobalt"` || s.looks()["bb.lanes"] != `["c"]` {
		t.Fatalf("not everything came over: %v", s.looks())
	}
	time.Sleep(1500 * time.Millisecond)
	if h, _, _ := pFindWindow.Call(0, win.At(win.UTF16("LookyLook"))); h != 0 {
		t.Error("Edge's window stayed open")
	}
	s.carryLooks(func(string) error { t.Error("Edge was opened a second time"); return nil })

	local, err := os.MkdirTemp("", "window") // WebView2 lets go of it late too
	if err != nil {
		t.Fatal(err)
	}
	c := exec.Command(exe, "-window", s.Link())
	c.Env = append(os.Environ(), "LOCALAPPDATA="+local)
	if err := c.Start(); err != nil {
		t.Fatal(err)
	}
	gone := make(chan struct{})
	go func() { c.Wait(); close(gone) }()
	defer func() { c.Process.Kill(); <-gone; time.Sleep(2 * time.Second) }()
	tone := ""
	for i := 0; i < 80 && tone == ""; i++ {
		time.Sleep(500 * time.Millisecond)
		b, _ := os.ReadFile(filepath.Join(dataIn(local), "window", "tone"))
		tone = string(b)
	}
	if tone != "e5edfc light" { // Cobalt became the monochrome Cobalt preset, light
		t.Errorf("the new window opened in %q", tone)
	}
}
