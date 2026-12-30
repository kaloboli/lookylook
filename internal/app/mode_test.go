package app

import (
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"
)

// The welcome screen comes until something was chosen, and then only when it was
// asked for at every start. A page with old settings can't undo the choice.
func TestGreeting(t *testing.T) {
	s := looksServer(t)
	do := func(method, path, body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		r.Host = fmt.Sprintf("127.0.0.1:%d", s.port)
		r.Header.Set("Cookie", s.cookie()+"="+s.secret)
		r.Header.Set("X-LookyLook", "1")
		w := httptest.NewRecorder()
		s.ServeHTTP(w, r)
		return w
	}
	due := func(want bool) {
		t.Helper()
		if got := do("GET", "/in?k=used", "").Header().Get("Location"); (got == "/?start") != want {
			t.Errorf("a new window goes to %q", got)
		}
		var b struct{ Greet bool }
		json.Unmarshal(do("GET", "/api/boot", "").Body.Bytes(), &b)
		if b.Greet != want {
			t.Errorf("the page is told %v", b.Greet)
		}
	}
	due(true)
	old, _ := json.Marshal(map[string]any{"settings": s.h.Settings()})
	if c := do("POST", "/api/mode", `{"what":"both"}`).Code; c != 400 {
		t.Errorf("took a mode that doesn't exist: %d", c)
	}
	if c := do("POST", "/api/mode", `{"what":"mini"}`).Code; c != 400 {
		t.Errorf("there is no mini window here, yet: %d", c)
	}
	due(true)
	if c := do("POST", "/api/mode", `{"what":"full","on":true}`).Code; c != 204 {
		t.Fatal(c)
	}
	due(false)
	if c := do("POST", "/api/settings", string(old)).Code; c != 204 {
		t.Fatal(c)
	}
	if n := s.h.Settings(); n.Mode != "full" || !n.Ask {
		t.Errorf("an old page undid the choice: %+v", n)
	}
	s.greeting(false) // the next start
	due(true)
	do("POST", "/api/mode", `{"what":"full"}`)
	s.greeting(false)
	due(false)
}
