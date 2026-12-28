package app

import (
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"lookylook/internal/hub"
)

func looksServer(t *testing.T) *Server {
	dir, err := os.MkdirTemp("", "looks") // not t.TempDir: the server's own jobs may still be saving when the test ends
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { time.Sleep(100 * time.Millisecond); os.RemoveAll(dir) })
	h, err := hub.New(dir, true)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(h.Close)
	s, ln, err := NewServer(h)
	if err != nil {
		t.Fatal(err)
	}
	ln.Close()
	return s
}

func listenOn(t *testing.T, addr string) net.Listener {
	ln, err := net.Listen("tcp4", addr)
	if err != nil {
		t.Fatal(err)
	}
	return ln
}

func TestLooksAreCarriedOnce(t *testing.T) {
	s := looksServer(t)
	call := func(method, path, body string, signedIn bool) (int, string) {
		r := httptest.NewRequest(method, "http://"+strings.TrimPrefix(strings.Split(s.Link(), "/in")[0], "http://")+path, strings.NewReader(body))
		r.Header.Set("X-LookyLook", "1")
		if signedIn {
			r.AddCookie(&http.Cookie{Name: s.cookie(), Value: s.secret})
		}
		w := httptest.NewRecorder()
		s.ServeHTTP(w, r)
		b, _ := io.ReadAll(w.Result().Body)
		return w.Code, string(b)
	}
	const mine = `{"looks":{"bb.theme":"\"ember\"","bb.lanes":"[1,2]","bb.bad":"alert(1)","other":"1"}}`
	if c, _ := call("POST", "/api/looks", mine, false); c != 401 || s.looksKept() {
		t.Fatalf("a stranger could set the looks: %d", c)
	}
	s.keepLooks(nil) // Edge took too long: a late answer still counts
	if c, b := call("POST", "/api/looks", mine, true); c != 204 {
		t.Fatal(c, b)
	}
	call("POST", "/api/looks", `{"looks":{"bb.theme":"\"slate\""}}`, true)
	if _, b := call("GET", "/chosen.js", "", true); b != `window.chosen={"bb.lanes":"[1,2]","bb.theme":"\"ember\""};` {
		t.Fatal(b)
	}
}
