package detect

import (
	"strings"
	"testing"

	"lookylook/internal/model"
)

var cast = map[string]model.AppInfo{
	"wow": {Name: "World of Warcraft", Tag: "game", Kind: "app"}, "indie": {Name: "Indie", Tag: "other", Kind: "app"},
	"c1": {Name: "CaptureOne", Tag: "other", Kind: "app"}, "fox": {Name: "Firefox", Tag: "browser", Kind: "app"},
	"claude": {Name: "Claude", Tag: "other", Kind: "app"}, "bth": {Name: "Background Task Host", Tag: "windows", Kind: "windows"},
	"sys": {Name: "Windows kernel and drivers", Exe: "System", Kind: "windows"}, "od": {Name: "OneDrive", Exe: "onedrive.exe", Kind: "app", Tag: "other"},
}

// play runs two quiet minutes and then what change makes of the seconds after.
func play(front string, secs int, change func(i int, t *model.Tick)) (out []*model.Incident) {
	d := New()
	d.Name = func(id string) string { return cast[id].Name }
	d.Info = func(id string) *model.AppInfo {
		if a, ok := cast[id]; ok {
			return &a
		}
		return nil
	}
	d.Carried(12e6)
	d.Emit = func(in *model.Incident) {
		if !in.Open {
			out = append(out, in)
		}
	}
	d.Remove = func(string) {}
	for i := -120; i < secs+90; i++ {
		t := &model.Tick{T: 1_800_000_000_000 + int64(i)*1000, CPU: 20, CPUp: 30, Cores: make([]uint8, 12), GPU: 50, DLat: 1, PG: 2, PN: 20, Fg: front, Game: front, FPS: 60, FMed: 16}
		for _, k := range []string{"wow", "indie", "c1", "fox", "claude", "bth", "sys", "od"} {
			t.Apps = append(t.Apps, model.AppS{K: k, C: 1, P: 1, G: 1})
		}
		if i >= 0 && i < secs {
			change(i, t)
		}
		d.Push(t)
	}
	d.Close()
	return
}

func use(t *model.Tick, id string) *model.AppS {
	for i := range t.Apps {
		if t.Apps[i].K == id {
			return &t.Apps[i]
		}
	}
	return nil
}

func TestOrdinaryUseIsNoLag(t *testing.T) {
	gap := func(who string, ms float32) func(int, *model.Tick) {
		return func(i int, k *model.Tick) {
			k.Hit = []float32{100, ms}
			use(k, who).C, use(k, who).P = 25, 31
			k.CPUp = 60
		}
	}
	slow := func(who string) func(int, *model.Tick) {
		return func(i int, k *model.Tick) { k.PN, k.NI = 190, 9.1e6; use(k, who).I = 9.1e6 }
	}
	for _, c := range []struct {
		name, front string
		secs        int
		do          func(int, *model.Tick)
		counts      bool
		top         string
	}{
		{"an editor pauses while WoW works", "c1", 1, gap("wow", 70_000), false, "CaptureOne"},
		{"a browser pauses while Claude works", "fox", 1, gap("claude", 400), false, "Firefox"},
		{"a game hitches with processor to spare", "wow", 1, gap("bth", 200), true, "inside World of Warcraft"},
		{"an unknown game hitches", "indie", 1, gap("claude", 200), true, "inside Indie"},
		{"a game loads", "wow", 1, func(i int, k *model.Tick) { k.Hit = []float32{1, 200}; use(k, "wow").R = 300e6 }, false, "was loading"},
		{"a program really takes the processor", "wow", 2, func(i int, k *model.Tick) {
			k.Hit = []float32{100, 200}
			k.CPU, k.CPUp = 97, 100
			use(k, "od").C, use(k, "od").P = 70, 80
		}, true, "OneDrive jumped"},
		{"the processor is full and all is smooth", "wow", 8, func(i int, k *model.Tick) { k.CPU, k.CPUp = 97, 100; use(k, "claude").C = 80 }, false, "Claude used"},
		{"the disk is full and all is smooth", "wow", 8, func(i int, k *model.Tick) { k.DAct, k.DLat = 100, 500; use(k, "fox").W = 60e6 }, false, "Firefox kept"},
		{"Firefox downloads, no game", "fox", 20, slow("fox"), false, "Firefox was downloading"},
		{"Firefox downloads while you play", "wow", 20, slow("fox"), true, "Firefox was downloading"},
		{"slow pings, no game", "c1", 20, func(i int, k *model.Tick) { k.PN = 190 }, false, "beyond your router"},
		{"slow pings in a game", "wow", 20, func(i int, k *model.Tick) { k.PN = 190 }, true, "beyond your router"},
		{"slow pings in an unknown game", "indie", 20, func(i int, k *model.Tick) { k.PN = 190; use(k, "indie").G = 80 }, true, "beyond your router"},
		{"an outage, no game", "fox", 20, func(i int, k *model.Tick) { k.PN, k.P2 = -1, -1 }, true, "beyond your router"},
		{"the PC freezes while Windows writes", "c1", 1, func(i int, k *model.Tick) { k.Stall, k.DLat = 900, 300; k.DW = 20e6; use(k, "sys").W = 20e6 }, true, "slow to answer Windows"},
		{"the same, but OneDrive wrote", "c1", 1, func(i int, k *model.Tick) {
			k.Stall, k.DLat = 900, 300
			use(k, "sys").W, use(k, "od").W = 20e6, 15e6
		}, true, "OneDrive kept"},
		{"a window hangs", "c1", 3, func(i int, k *model.Tick) { k.Hung = true }, true, "got stuck on its own"},
	} {
		l := play(c.front, c.secs, c.do)
		if len(l) != 1 {
			t.Errorf("%s: %d moments", c.name, len(l))
			continue
		}
		in := l[0]
		if in.Counts() != c.counts || !strings.Contains(in.Causes[0].Text+in.Aside, c.top) {
			t.Errorf("%s: counts %v, aside %q, cause %q %.2f", c.name, in.Counts(), in.Aside, in.Causes[0].Text, in.Causes[0].Score)
		}
		if in.Vote = 1; !in.Counts() {
			t.Errorf("%s: a yes from the person is ignored", c.name)
		}
	}
}
