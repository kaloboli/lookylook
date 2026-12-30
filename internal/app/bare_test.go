package app

import (
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"
)

// Signing in lands on the Board the person chose, on both ways in.
func TestBareSignIn(t *testing.T) {
	s := looksServer(t)
	in := func(path string, signed bool) string {
		r := httptest.NewRequest("GET", path, nil)
		r.Host = fmt.Sprintf("127.0.0.1:%d", s.port)
		if signed {
			r.Header.Set("Cookie", s.cookie()+"="+s.secret)
		}
		w := httptest.NewRecorder()
		s.ServeHTTP(w, r)
		return w.Header().Get("Refresh") + w.Header().Get("Location")
	}
	link := func() string { l := s.Link(); return l[strings.Index(l, "/in"):] }
	for _, bare := range []bool{false, true} {
		n := s.h.Settings()
		n.Bare, n.Mode = bare, "full"
		s.h.KeepSettings(n)
		want := "/"
		if bare {
			want = "/bare.html"
		}
		if got := in(link(), false); got != "0; url="+want {
			t.Errorf("bare %v: a new link leads to %q", bare, got)
		}
		if got := in("/in?k=used", true); got != want {
			t.Errorf("bare %v: an old link leads to %q", bare, got)
		}
	}
}
