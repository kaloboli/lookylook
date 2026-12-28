package main

import (
	"strings"
	"testing"
)

func TestLicencesAreComplete(t *testing.T) {
	for _, l := range licences() {
		if !strings.Contains(l.Text, "Copyright") || len(l.Text) < 900 {
			t.Errorf("%s: %d letters, not a whole licence", l.Name, len(l.Text))
		}
	}
}
