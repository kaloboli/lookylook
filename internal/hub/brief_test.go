package hub

import (
	"os"
	"strings"
	"testing"
)

func TestBrief(t *testing.T) {
	h := demoHub(t)
	in := h.Incidents()[len(h.Incidents())-1]
	b := h.Brief(in.T0-60_000, in.T1+30_000)
	for _, w := range []string{"## The whole PC", "## Programs", "## Step by step", "World of Warcraft", "Websites and services are left out", "</recording>"} {
		if !strings.Contains(b, w) {
			t.Errorf("missing %q", w)
		}
	}
	for _, w := range []string{"DEMO-PC", `Users\me`, "NaN", "Inf", "%!"} {
		if strings.Contains(b, w) {
			t.Errorf("should not contain %q", w)
		}
	}
	if strings.Contains(b, "## Websites and services") {
		t.Error("websites listed")
	}
	c := h.Brief(h.ring.First()-7*86400_000, h.ring.Last.T)
	if !strings.Contains(c, "## Gaps") {
		t.Error("a week with minutes of data should mention the gap")
	}
	for n, s := range map[string]string{"minute": b, "week": c} {
		if len(s) > 48_000 || strings.Count(s, "<recording>") != 1 || strings.Count(s, "</recording>") != 1 {
			t.Errorf("%s: %d characters", n, len(s))
		}
		t.Logf("%s: %d characters", n, len(s))
	}
	if p := os.Getenv("BRIEF_OUT"); p != "" {
		os.WriteFile(p, []byte(b), 0o644)
		os.WriteFile(p+".week", []byte(c), 0o644)
	}
	if e := h.Brief(1000, 90_000); !strings.Contains(e, "Nothing was recorded") {
		t.Error("empty stretch not explained")
	}
}
