package hub

import (
	"slices"
	"strings"
	"testing"
	"time"

	"lookylook/internal/demo"
	"lookylook/internal/detect"
	"lookylook/internal/model"
)

func TestRejudgesThePastWeek(t *testing.T) {
	h, err := New(t.TempDir(), false)
	if err != nil {
		t.Fatal(err)
	}
	ticks, lost := demo.Recording(nil)
	for i := range ticks {
		if err := h.store.Add(&ticks[i]); err != nil {
			t.Fatal(err)
		}
	}
	at := func(m, s int) int64 { return time.Date(2026, 12, 28, 12, m, s, 0, demo.CET).UnixMilli() }
	old := func(id string, a, b int64, kind string, vote int) *model.Incident {
		return &model.Incident{ID: id, Kind: "net", T0: a, T1: b, Title: "Internet dropped out", Sig: "net||" + kind + "|", Causes: []model.Cause{{Kind: kind}}, Vote: vote}
	}
	other := &model.Incident{ID: "aaaaaaaaaaaa", Kind: "stutter", T0: at(16, 0), T1: at(16, 1), Sig: "x", Causes: []model.Cause{{Kind: "cpu"}}}
	long := old("bbbbbbbbbbbb", at(0, 0)-6*86400_000, at(0, 30)-6*86400_000, "lan", 0) // its seconds are gone
	h.incs = []*model.Incident{long, old("000000000001", at(15, 28), at(17, 30), "lan", 0), other, old("000000000002", at(18, 2), at(18, 24), "isp", 1), old("000000000003", at(18, 49), at(20, 50), "lan", -1), old("000000000004", at(21, 22), at(22, 20), "isp", 0)}
	h.Rejudge(at(30, 0))
	var nets []*model.Incident
	for _, i := range h.incs {
		if i.Kind == "net" {
			nets = append(nets, i)
		}
	}
	if len(nets) != 2 || len(h.incs) != 3 {
		t.Fatalf("%d connection events, %d in all", len(nets), len(h.incs))
	}
	n := nets[1]
	if n.Causes[0].Kind != "isp" || n.Count != lost || n.Vote != 1 || n.V != detect.NetRules || slices.ContainsFunc(n.Causes, func(c model.Cause) bool { return c.Kind == "lan" }) {
		t.Fatalf("%+v", n)
	}
	if nets[0].ID != long.ID || nets[0].Sig == "net||lan|" {
		t.Fatalf("an old verdict that can't be checked still counts as the same: %+v", nets[0])
	}
	before := len(h.incs)
	h.Rejudge(at(30, 0))
	if len(h.incs) != before {
		t.Fatal("judged twice")
	}
	h.Close()
}

func TestExportShowsBothLinks(t *testing.T) {
	h, err := New(t.TempDir(), false)
	if err != nil {
		t.Fatal(err)
	}
	defer h.Close()
	ticks, _ := demo.Recording(nil)
	for i := range ticks {
		h.Push(&ticks[i])
	}
	h.Range(2000, 1000, 10) // a span that ends before it begins must not hurt
	at := func(m, s int) int64 { return time.Date(2026, 12, 28, 12, m, s, 0, demo.CET).UnixMilli() }
	b := h.Brief(Ask{From: at(17, 49), To: at(21, 41), Q: "?"})
	for _, w := range []string{"Pings lost: 97 of 233 to the internet, 0 of 233 to the router.", "Only one internet address was asked", "| Internet ping | Router ping |", "lost, up to ", "Unstable connection", "% of pings lost over 6 min 16 s", "beyond your router"} {
		if !strings.Contains(b, w) {
			t.Errorf("no %q", w)
		}
	}
	if strings.Contains(b, "link between this PC and your router") || strings.Contains(b, "within a week") {
		t.Error("still blames the wrong link, or counts one event as several")
	}
	if t.Failed() {
		t.Log(b)
	}
}

func TestReviewKeepsWhatItCorrects(t *testing.T) {
	h, err := New(t.TempDir(), false)
	if err != nil {
		t.Fatal(err)
	}
	h.PutApp(model.AppInfo{ID: "wow", Name: "World of Warcraft", Tag: "game", First: 1})
	at := time.Date(2026, 12, 28, 12, 0, 0, 0, demo.CET).UnixMilli()
	for i := int64(0); i < 1200; i++ {
		k := model.Tick{T: at + i*1000, PG: 2, PN: 20}
		if i >= 100 && i < 700 && i%20 != 0 { // unanswered, with a game online
			k.PN, k.P2 = -1, -1
		}
		if i < 800 && i%2 == 0 {
			k.Conns = []model.ConnS{{K: "wow", A: "37.244.28.10", P: 3724, I: 300}}
		}
		if i >= 900 && i < 960 { // a real one
			k.PN, k.P2 = -1, -1
		}
		if i == 120 || i == 905 {
			k.NI = 3e6
			k.Apps = []model.AppS{{K: "fox", I: 3e6}}
		}
		if err := h.store.Add(&k); err != nil {
			t.Fatal(err)
		}
	}
	causes := func() []model.Cause {
		return []model.Cause{{Kind: "traffic", App: "fox", Score: .9, Text: "filled"}, {Kind: "isp", Score: .62}}
	}
	h.incs = []*model.Incident{
		{ID: "000000000001", Kind: "net", V: 2, T0: at + 100_000, T1: at + 700_999, Lost: 570_000, Sig: "net||traffic|fox", Causes: causes()},
		{ID: "000000000002", Kind: "net", V: 2, T0: at + 900_000, T1: at + 959_999, Lost: 60_000, Sig: "net||traffic|fox", Causes: causes()},
		{ID: "000000000003", Kind: "stutter", App: "wow", T0: at - 7200_000, T1: at - 7199_999, Causes: []model.Cause{{Kind: "cpu", App: "wow", Fix: detect.PlayFix}}},
	}
	// A photo editor that paused, blamed on the game by the rules before, and one the person said yes to.
	h.PutApp(model.AppInfo{ID: "c1", Name: "CaptureOne", Kind: "app", First: 1})
	for i := int64(0); i < 200; i++ {
		k := model.Tick{T: at + 7200_000 + i*1000, PG: 2, PN: 20, CPU: 30, CPUp: 50, Fg: "c1", Game: "c1", FPS: 3, Cores: make([]uint8, 12), Apps: []model.AppS{{K: "wow", C: 25, P: 31}}}
		if err := h.store.Add(&k); err != nil {
			t.Fatal(err)
		}
	}
	for _, id := range []string{"000000000004", "000000000005"} {
		h.incs = append(h.incs, &model.Incident{ID: id, Kind: "stutter", App: "c1", T0: at + 7350_000, T1: at + 7351_000, Worst: 900, Lost: 900, What: "One hitch of 900 ms", Causes: []model.Cause{{Kind: "cpu", App: "wow", Text: "World of Warcraft jumped to 31% of the processor", Score: .6, Fix: detect.GameFix}}})
	}
	h.incs[4].Vote = 1
	defer func() {
		e, f := h.incs[3], h.incs[4]
		if e.Counts() || e.Aside == "" || e.Causes[0].App == "wow" || e.Lost != 900 || e.What != "One hitch of 900 ms" {
			t.Errorf("%+v", e)
		}
		if !f.Counts() || f.Causes[0].App != "wow" {
			t.Errorf("a verdict the person agreed with has changed: %+v", f)
		}
	}()
	h.Rejudge(at + 3600_000)
	if len(h.incs) != 5 {
		t.Fatalf("%d left of 3", len(h.incs))
	}
	a, b, c := h.incs[0], h.incs[1], h.incs[2]
	if a.Causes[0].Kind != detect.Unanswered || !a.Arch || a.Lost != 0 || a.Causes[0].Score >= .5 {
		t.Fatalf("%+v", a)
	}
	if b.Causes[0].Kind != "isp" || b.Arch || b.Lost != 60_000 || b.Sig != "net||isp|" {
		t.Fatalf("%+v", b)
	}
	if c.Causes[0].Fix != detect.GameFix {
		t.Fatalf("%+v", c)
	}
	h.Close()
}
