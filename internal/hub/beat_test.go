package hub

import (
	"slices"
	"strings"
	"testing"
	"time"

	"lookylook/internal/model"
)

// beatHub plays secs seconds of a game, changed by f, and gives what was found.
func beatHub(t *testing.T, secs int, f func(sec int, k *model.Tick)) (*Hub, []*Beat) {
	t.Helper()
	h, err := New(t.TempDir(), false)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(h.Close)
	h.PutApp(model.AppInfo{ID: "aaaaaaaaaaaa", Name: "Game", Exe: "game.exe", Tag: "game"})
	h.PutApp(model.AppInfo{ID: "bbbbbbbbbbbb", Name: "Sync", Exe: "sync.exe"})
	h.PutApp(model.AppInfo{ID: "cccccccccccc", Name: "Radio", Exe: "radio.exe"})
	start := time.Now().UnixMilli()/60_000*60_000 - int64(secs)*1000
	for i := 0; i < secs; i++ {
		k := &model.Tick{T: start + int64(i)*1000, PN: 20, PG: 1, DpcMs: .2, Fg: "aaaaaaaaaaaa", Game: "aaaaaaaaaaaa", FPS: 100, FMed: 10,
			Apps: []model.AppS{{K: "aaaaaaaaaaaa", C: 20, G: 80}, {K: "bbbbbbbbbbbb", C: .3}, {K: "cccccccccccc", C: .4}}}
		if i%7 < 3 { // busy, but on a beat of its own
			k.Apps[2].C = 6
		}
		f(i, k)
		h.Push(k)
	}
	return h, h.Beats()
}

func TestBeatNamesWhatSharesIt(t *testing.T) {
	h, l := beatHub(t, 1500, func(i int, k *model.Tick) {
		if i > 300 && i%20 == 3 {
			k.DpcMs, k.DpcDrv = 6, "sync.sys"
		}
		if i%20 == 2 {
			k.Apps[1].C = 5
		}
	})
	if len(l) != 1 {
		t.Fatalf("%d beats, want 1", len(l))
	}
	b := l[0]
	if b.Kind != "driver" || b.Every != 20 || b.N < 55 || b.Drv != "sync.sys" || !slices.Equal(b.With, []string{"bbbbbbbbbbbb"}) {
		t.Fatalf("%+v", b)
	}
	if b.Text != "A driver delay every 20 seconds" || !strings.HasPrefix(b.Fix, "Sync was busy") {
		t.Fatalf("%q, %q", b.Text, b.Fix)
	}
	if got := h.Archive("beat", []string{b.ID}, true, 0); len(got) != 1 || !h.Beats()[0].Arch {
		t.Fatal("not archived")
	}
	again, err := New(h.store.Dir, false)
	if err != nil {
		t.Fatal(err)
	}
	defer again.Close()
	if l := again.Beats(); len(l) != 1 || !l[0].Arch {
		t.Fatal("not on record after a restart")
	}
}

func TestBeatFromDisk(t *testing.T) { // five minutes apart is more than memory holds
	_, l := beatHub(t, 5400, func(i int, k *model.Tick) {
		if i%300 == 100 {
			k.Hit = []float32{100, 90}
			k.Apps[1].W = 40e6
		}
	})
	if len(l) != 1 || l[0].Text != "A stutter every 5 minutes" || !slices.Equal(l[0].With, []string{"bbbbbbbbbbbb"}) {
		t.Fatalf("%+v", l)
	}
}

func TestBeatIsNot(t *testing.T) {
	for name, f := range map[string]func(i int, k *model.Tick){
		"constant trouble with a pause": func(i int, k *model.Tick) {
			if i%20 != 0 {
				k.PN, k.P2 = -1, -1
			}
		},
		"LookyLook asking every five seconds": func(i int, k *model.Tick) {
			if k.PN = -2; i%5 == 0 {
				k.PN, k.P2 = -1, -1
			}
		},
		"nobody playing": func(i int, k *model.Tick) {
			k.Fg, k.Game = "bbbbbbbbbbbb", ""
			if i%20 == 0 {
				k.DpcMs = 9
			}
		},
		"nothing wrong": func(i int, k *model.Tick) {},
	} {
		if _, l := beatHub(t, 900, f); len(l) > 0 {
			t.Errorf("%s: %+v", name, l[0])
		}
	}
}

func TestBeatOfPings(t *testing.T) {
	_, l := beatHub(t, 900, func(i int, k *model.Tick) {
		if i%60 == 30 || i%60 == 31 {
			k.PN = 180
		}
	})
	if len(l) != 1 || l[0].Kind != "ping" || l[0].Every != 60 || len(l[0].With) > 0 || !strings.Contains(l[0].Fix, "Wi-Fi") {
		t.Fatalf("%+v", l)
	}
}

func TestDemoHasOneBeat(t *testing.T) {
	l := demoHubFor(t, 1.4).Beats()
	for _, b := range l {
		if b.Kind != "driver" || b.Every != 20 || len(b.With) != 1 {
			t.Errorf("%+v", b)
		}
	}
	if len(l) == 0 {
		t.Error("none found")
	}
}
