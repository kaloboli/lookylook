package app

import (
	"slices"
	"strings"
	"testing"
	"time"

	"lookylook/internal/demo"
	"lookylook/internal/model"
)

func TestRejudgesThePastWeek(t *testing.T) {
	h, err := NewHub(t.TempDir(), false)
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
	if n.Causes[0].Kind != "isp" || n.Count != lost || n.Vote != 1 || n.V != 2 || slices.ContainsFunc(n.Causes, func(c model.Cause) bool { return c.Kind == "lan" }) {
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
	h, err := NewHub(t.TempDir(), false)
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
	b := h.Brief(ask{From: at(17, 49), To: at(21, 41), Q: "?"})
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
