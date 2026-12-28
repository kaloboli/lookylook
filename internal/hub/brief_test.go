package hub

import (
	"os"
	"strings"
	"testing"
	"time"
)

func TestBrief(t *testing.T) {
	h := demoHub(t)
	in := h.Incidents()[len(h.Incidents())-1]
	a := Ask{From: in.T0 - 60_000, To: in.T1 + 30_000, About: in.ID, Q: "Why?"}
	if !a.OK(time.Now().UnixMilli()) {
		t.Fatal("not a valid question")
	}
	b := h.Brief(a)
	for _, w := range []string{"THE QUESTION IS ABOUT THIS ONE", "## The whole PC", "## Programs", "## Step by step", "World of Warcraft", "Websites and services were left out", "</recording>"} {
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
		t.Error("websites listed without permission")
	}
	a.Sites = true
	if b2 := h.Brief(a); !strings.Contains(b2, "## Websites and services") {
		t.Error("websites asked for but missing")
	}
	all := Ask{From: h.ring.First() - 7*86400_000, To: h.ring.Last.T, Q: "?"}
	c := h.Brief(all)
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
	if e := h.Brief(Ask{From: 1000, To: 90_000}); !strings.Contains(e, "Nothing was recorded") {
		t.Error("empty stretch not explained")
	}
}
