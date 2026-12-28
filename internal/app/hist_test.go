package app

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"testing"

	"lookylook/internal/demo"
	"lookylook/internal/model"
)

func simStart() int64 {
	s := int64(1_760_004_000_000)
	return s - (s/1000%demo.Cycle)*1000
}

func grab(t *testing.T, v any, into any) {
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(b, into); err != nil {
		t.Fatal(err)
	}
}

type progOut struct {
	Grid  grid
	S     map[string][]float32
	Mins  float64
	Usual map[string][3]float64
	Peak  map[string]float64
	Ran   float64
	Links map[string][]Link
	Sites []siteSum
}

func TestProgramHistory(t *testing.T) {
	dir := t.TempDir()
	h, _ := NewHub(dir, true)
	s := demo.New(h)
	st := simStart()
	end := st + 4*demo.Cycle*1000
	half := st + 5000_000 // restart in the middle of an hour
	for x := st; x < half; x += 1000 {
		h.Push(s.Tick(x))
	}
	h.Close()
	h, _ = NewHub(dir, true)
	s = demo.New(h)
	for x := half; x < end; x += 1000 {
		h.Push(s.Tick(x))
	}
	steam, av, wow, spot := s.ID["steam.exe"], s.ID["MsMpEng.exe"], s.ID["wow.exe"], s.ID["Spotify.exe"]

	var p progOut
	grab(t, h.Program(steam, st, end, 600), &p)
	if p.Grid.Step != 60_000 || p.Grid.N != 120 {
		t.Errorf("grid %+v", p.Grid)
	}
	if p.Peak["n"] < 15e6 || len(p.Sites) != 1 || p.Sites[0].S != "Steam" || p.Sites[0].I < 4e9 {
		t.Errorf("steam peak %v sites %+v", p.Peak["n"], p.Sites)
	}
	if math.Abs(p.Ran-7200) > 1 {
		t.Errorf("ran %v seconds, want 7200 across the restart", p.Ran)
	}
	find := func(l []Link, k, r string) *Link {
		for i := range l {
			if l[i].K == k && l[i].Res == r {
				return &l[i]
			}
		}
		return nil
	}
	fmt.Printf("when Steam downloads: %+v\n", p.Links["n"])
	if l := find(p.Links["n"], av, "c"); l == nil || l.Hits != 4 || l.Lag < 1.5 || l.Lag > 3 {
		t.Errorf("antivirus follows downloads: %+v", l)
	}
	if find(p.Links["n"], steam, "d") == nil {
		t.Error("its own disk should follow its network")
	}
	for _, l := range p.Links["n"] {
		if l.K == wow || l.K == spot {
			t.Errorf("made-up relationship: %+v", l)
		}
	}
	var q progOut
	grab(t, h.Program(spot, st, end, 600), &q)
	for r, l := range q.Links {
		for _, x := range l {
			if x.K != spot {
				t.Errorf("Spotify %s linked to %+v", r, x)
			}
		}
	}
	grab(t, h.Program(wow, st, end, 600), &q)
	if u := q.Usual["g"]; u[1] < 70 || u[1] > 100 || q.Usual["p"][1] < 100 {
		t.Errorf("usual graphics %v power %v", u, q.Usual["p"])
	}

	// hours: joined across the restart, right averages
	rows := h.hist.read("hour", st-3600_000, end)
	for _, r := range rows {
		if r.S < 3500 && r.T != st/3600_000*3600_000 {
			t.Errorf("hour %d covers only %d s", r.T, r.S)
		}
	}
	var w struct {
		Apps   []whoApp
		Joules [2]float64
		Secs   float64
	}
	grab(t, h.Who(model.ResP, st, end, 300), &w)
	if w.Secs != 7200 || w.Apps[0].K != wow || w.Joules[1]/w.Secs < 150 {
		t.Errorf("power: secs %v top %v watts %v", w.Secs, w.Apps[0].K == wow, w.Joules[1]/w.Secs)
	}
	sum := 0.0
	for _, a := range w.Apps {
		sum += a.Tot
	}
	if tot := w.Joules[0] + w.Joules[1]; sum > tot || sum < tot*.6 {
		t.Errorf("programs' share of power %.0f of %.0f", sum, tot)
	}

	h.Close()
	before := map[string]float32{}
	for k, v := range h.hist.habits {
		before[k] = v.Mins
	}

	// the same recordings, but from before program history existed
	for _, f := range []string{"min", "hour", "habits.json", "links.json"} {
		os.RemoveAll(filepath.Join(dir, f))
	}
	h, _ = NewHub(dir, true)
	h.hist.LookBack(h.store, end)
	h.hist.Heal(end + 3600_000)
	grab(t, h.Program(steam, st, end, 600), &p)
	if l := find(p.Links["n"], av, "c"); l == nil || l.Hits != 4 {
		t.Errorf("look back lost the relationship: %+v", l)
	}
	if m := h.hist.habits[wow].Mins; math.Abs(float64(m-before[wow])) > 2 {
		t.Errorf("look back %v minutes, live %v", m, before[wow])
	}
	if p.Ran < 7100 {
		t.Errorf("look back covers %v s", p.Ran)
	}
	n := 0
	for _, r := range h.hist.read("hour", st-3600_000, end) {
		n += r.S
	}
	if n < 7190 || n > 7210 {
		t.Errorf("hours cover %d s after look back", n)
	}
}
