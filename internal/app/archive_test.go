package app

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"lookylook/internal/model"
)

func lag(n int) *model.Incident {
	return &model.Incident{ID: fmt.Sprintf("%012x", n), Kind: "stutter", T0: int64(n) * 1000, T1: int64(n)*1000 + 500, Title: "A stutter", What: "one hitch of 50 ms", Causes: []model.Cause{{Kind: "none", Text: "Nothing stood out", Score: .4}}}
}

func TestArchiveKeepsEverything(t *testing.T) {
	dir := t.TempDir()
	h, _ := NewHub(dir, true)
	h.addIncident(lag(1))
	h.addIncident(lag(2))
	if got := h.Archive("lag", []string{lag(1).ID, "ffffffffffff"}, true, 1); len(got) != 1 {
		t.Fatal("archived", got)
	}
	h.addIncident(lag(1)) // the detector says something more about it
	h.Close()
	h, _ = NewHub(dir, true)
	if len(h.incs) != 2 || !h.incs[0].Arch || h.incs[1].Arch || h.incs[0].Title == "" {
		t.Fatalf("after a restart: %+v %+v", h.incs[0], h.incs[1])
	}
	h.Archive("lag", []string{lag(1).ID}, false, 1)
	if h.incs[0].Arch {
		t.Fatal("it didn't come back")
	}
	h.Close()
}

func TestArchivedFlagReturnsWhenItHappensAgain(t *testing.T) {
	f := NewFlagger()
	raised := 0
	f.emit = func(*model.Flag) { raised++ }
	one := model.Flag{T: 1000, Sev: 2, Rule: "loose", Title: "x.exe ran", Detail: "x"}
	f.add(one)
	id := f.List()[0].ID
	f.archive([]string{id}, true, 5000)
	f.add(one) // the same launch, read again at start
	if f.List()[0].Arch == 0 || raised != 1 {
		t.Fatal("an old one brought it back")
	}
	one.T = 9000
	f.add(one)
	if x := f.List()[0]; x.Arch != 0 || x.T != 9000 || raised != 2 {
		t.Fatalf("it happened again and stayed away: %+v", x)
	}
	f.archive([]string{id}, true, 9500)
	f.SetKnown(id, true)
	one.T = 12000
	if f.add(one); f.List()[0].Arch == 0 || raised != 2 {
		t.Fatal("a known one must not be raised again")
	}
}

func TestArchivedLogEntry(t *testing.T) {
	dir := t.TempDir()
	h, _ := NewHub(dir, true)
	now := time.Now().UnixMilli()
	ev := func(ago int64) *model.RawEvent {
		return &model.RawEvent{Chan: "System", Prov: "stornvme", ID: 129, Level: 3, T: now - ago}
	}
	h.AddEvent(ev(9000))
	h.Archive("event", []string{"stornvme:129"}, true, now)
	h.Close()
	h, _ = NewHub(dir, true)
	h.AddEvent(ev(9000)) // Windows' log is read again at every start
	g, _ := h.ev.Groups()
	if !h.put.covers(g[0].Key, g[0].Last) {
		t.Fatal("forgotten at a restart")
	}
	h.AddEvent(ev(100))
	g, _ = h.ev.Groups()
	if h.put.covers(g[0].Key, g[0].Last) {
		t.Fatal("a new entry stayed archived")
	}
	h.Close()
}

func TestOldLagIsNeverLost(t *testing.T) {
	dir := t.TempDir()
	h, _ := NewHub(dir, true)
	n := incsMost + 1
	for i := 1; i <= n; i++ {
		h.addIncident(lag(i))
	}
	for i := n + 1; i <= n+incsMove+1; i++ {
		h.trimmed = time.Time{}
		h.addIncident(lag(i))
	}
	if len(h.incs) > incsMost {
		t.Fatal("in memory:", len(h.incs))
	}
	all := h.Lags()
	if len(all) != n+incsMove+1 || all[0].ID != lag(1).ID || !all[0].Old || !all[0].Arch || all[len(all)-1].Old {
		t.Fatalf("%d of %d, first %+v", len(all), n+incsMove+1, all[0])
	}
	h.Close()
}

func TestOldLagSurvivesADamagedFile(t *testing.T) {
	dir := t.TempDir()
	retire(dir, []*model.Incident{lag(1), lag(2)})
	retire(dir, []*model.Incident{lag(3), lag(4)})
	retire(dir, []*model.Incident{lag(5), lag(6)})
	retire(dir, []*model.Incident{lag(5), lag(6)}) // twice, as after a crash
	l, _ := filepath.Glob(filepath.Join(dir, oldDir, "*.gz"))
	if len(l) != 3 {
		t.Fatal(l)
	}
	os.WriteFile(l[1], []byte("nonsense"), 0o644)
	if got := retired(dir, 10); len(got) != 4 || got[0].ID != lag(1).ID || got[3].ID != lag(6).ID {
		t.Fatal(len(got))
	}
}
