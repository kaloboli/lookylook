package app

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
)

// Until 0.5.6 the page was shown in an Edge window, and Edge kept the choices
// about how it looks: theme, font, lanes, sorting. LookyLook's own window has a
// store of its own that starts empty. So the page, once more in Edge, hands them
// over here, and the new window picks them up the first time it opens.

const looksFile = "looks.json"

var lookKey = regexp.MustCompile(`^bb\.[a-zA-Z0-9.]{1,40}$`)

func (s *Server) looks() map[string]string {
	m := map[string]string{}
	s.h.Store().LoadJSON(looksFile, &m)
	return m
}

// keepLooks takes them once: whatever came first stays.
func (s *Server) keepLooks(in map[string]string) error {
	s.looksMu.Lock()
	defer s.looksMu.Unlock()
	if len(s.looks()) > 0 {
		return nil
	}
	m := map[string]string{}
	for k, v := range in {
		if lookKey.MatchString(k) && json.Valid([]byte(v)) {
			m[k] = v
		}
	}
	return s.h.Store().SaveJSON(looksFile, m)
}

func (s *Server) looksKept() bool {
	_, err := os.Stat(filepath.Join(s.h.Store().Dir, looksFile))
	return err == nil
}

// serveLooks is a script, so that it has run before anything is drawn.
func (s *Server) serveLooks(w http.ResponseWriter) {
	b, _ := json.Marshal(s.looks())
	w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
	w.Write(append(append([]byte("window.chosen="), b...), ';'))
}
