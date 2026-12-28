package hub

import (
	"testing"
	"time"
)

func find(l []Insight, key string) *Insight {
	for n := range l {
		if l[n].Key == key {
			return &l[n]
		}
	}
	return nil
}

func TestFindingsPutAway(t *testing.T) {
	dir := t.TempDir()
	h, _ := New(dir, true)
	now := time.Now().UnixMilli()
	is := func(kind string, size float64, last int64, print string) Insight {
		return Insight{App: "a", Kind: kind, Key: "a|" + kind, Text: "x", size: size, last: last, print: print}
	}
	then := []Insight{is("blame", 100, 5, ""), is("unsigned", 0, 0, "10-1"), is("ssd", 30, 0, "")}
	put := func(v int, on bool) {
		h.touch(then, []string{"a|blame", "a|unsigned", "a|ssd", "b|none"}, now, func(m *mark) {
			if m.Mark, m.Arch = v, 0; on {
				m.Arch = now
			}
		})
	}
	for _, c := range []struct {
		name string
		mark int
		i    Insight
		at   int64
		want bool
	}{
		{"same lag", 0, is("blame", 100, 5, ""), now, true},
		{"new lag", 0, is("blame", 100, 6, ""), now, false},
		{"new lag, false alarm", -1, is("blame", 150, 6, ""), now, true},
		{"twice as bad, false alarm", -1, is("blame", 200, 6, ""), now, false},
		{"same file, much later", 0, is("unsigned", 0, 0, "10-1"), now + 90*readAgain, true},
		{"other file", 0, is("unsigned", 0, 0, "11-2"), now, false},
		{"other file, false alarm", -1, is("unsigned", 0, 0, "11-2"), now, false},
		{"reading, same day", 0, is("ssd", 90, 0, ""), now + 1000, true},
		{"reading, next day", 0, is("ssd", 30, 0, ""), now + readAgain, false},
		{"reading, next day, false alarm", -1, is("ssd", 30, 0, ""), now + readAgain, true},
	} {
		put(c.mark, true)
		if got := find(h.judged([]Insight{c.i}, c.at), c.i.Key).Arch; got != c.want {
			t.Errorf("%s: away %v", c.name, got)
		}
	}

	put(1, false) // a real problem stays on the list, first
	l := h.judged([]Insight{{Key: "z", Score: 99}, then[0]}, now)
	if len(l) != 2 || l[0].Key != "a|blame" || l[0].Mark != 1 {
		t.Fatalf("%+v", l)
	}
	put(-1, true)
	h.Close()
	h, _ = New(dir, true)
	defer h.Close()
	if x := find(h.judged(nil, now), "a|blame"); x == nil || !x.Arch || x.Mark != -1 || x.Text != "x" {
		t.Fatalf("after a restart: %+v", x)
	}
	h.Archive("finding", []string{"a|blame"}, false, now)
	if x := find(h.judged(then, now), "a|blame"); x.Arch || x.Mark != 0 {
		t.Fatalf("put back: %+v", x)
	}
	h.Mark("finding", []string{"a|ssd"}, 1, now)
	if x := find(h.judged(then, now), "a|ssd"); x.Arch || x.Mark != 1 {
		t.Fatalf("real after all: %+v", x)
	}
}

func TestLogEntryFalseAlarm(t *testing.T) {
	h, _ := New(t.TempDir(), true)
	defer h.Close()
	h.put.m["x:1"], h.put.v["x:1"] = 5, -1
	if !h.put.covers("x:1", 9) {
		t.Fatal("a false alarm came back")
	}
	h.put.v["x:1"] = 1
	if h.put.covers("x:1", 9) {
		t.Fatal("a real one stayed away")
	}
}
