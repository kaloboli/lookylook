//go:build windows

package app

import (
	"log"
	"path/filepath"
	"time"

	"lookylook/internal/win"
)

// carryLooks opens Edge once more, briefly, to fetch the choices it kept for a
// version from before 0.5.6. open starts Edge with a link.
func (s *Server) carryLooks(open func(link string) error) {
	s.carrying.Lock() // a second click waits, or its window would open without them
	defer s.carrying.Unlock()
	if !s.before || s.looksKept() || win.FileExists(filepath.Join(s.h.Store().Dir, "window", "tone")) {
		return
	}
	if err := open(s.Link() + "&carry=1"); err != nil {
		log.Printf("choices from Edge: %v", err)
		return
	}
	for end := time.Now().Add(8 * time.Second); time.Now().Before(end); time.Sleep(100 * time.Millisecond) {
		if s.looksKept() {
			log.Printf("brought %d choices over from Edge", len(s.looks()))
			return
		}
	}
	log.Print("Edge didn't hand over its choices")
	s.keepLooks(nil) // don't try again at every start; an Edge window left open can still bring them
}
