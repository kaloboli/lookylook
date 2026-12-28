package store

import (
	"math"
	"math/rand"
	"reflect"
	"testing"

	"lookylook/internal/model"
)

func TestPackKeepsEverything(t *testing.T) {
	r := rand.New(rand.NewSource(3))
	val := func() float32 {
		switch r.Intn(6) {
		case 0:
			return 0
		case 1:
			return float32(r.Intn(100000))
		case 2:
			return model.R1(r.Float32() * 100)
		case 3:
			return r.Float32() * 1e9
		case 4:
			return -r.Float32()
		}
		return math.MaxFloat32 * r.Float32()
	}
	ids := make([]string, 300)
	for i := range ids {
		ids[i] = model.HashID(string(rune(i)))
	}
	var m Recent
	var want []model.Tick
	for s := 0; s < 1100; s++ {
		k := model.Tick{T: int64(s) * 1000, CPU: val(), Cores: []uint8{1, 2}, PG: -1}
		for i := r.Intn(120); i > 0; i-- {
			a := model.AppS{K: ids[r.Intn(300)], N: r.Intn(40), S: r.Intn(9) == 0}
			for _, f := range fieldsOf(&a) {
				*f = val()
			}
			k.Apps = append(k.Apps, a)
		}
		for i := r.Intn(80); i > 0; i-- {
			k.Conns = append(k.Conns, model.ConnS{K: ids[r.Intn(300)], H: ids[r.Intn(9)], A: ids[r.Intn(300)], P: uint16(r.Intn(65536)), U: r.Intn(2) == 0, I: val(), O: val(), RT: val(), S: ids[r.Intn(5)]})
		}
		m.Push(&k)
		want = append(want, k)
	}
	var got []model.Tick
	m.Each(0, 1<<60, func(t *model.Tick) { got = append(got, t.Full()) })
	if len(got) < 900 || len(got) > 960 {
		t.Fatalf("%d seconds kept", len(got))
	}
	want = want[len(want)-len(got):]
	for i := range got {
		if !reflect.DeepEqual(got[i], want[i]) {
			t.Fatalf("second %d came back different", i)
		}
	}
	if !m.Covers(want[0].T) || m.Covers(want[0].T-1) || m.Last.T != want[len(want)-1].T {
		t.Fatal("lost track of what it holds")
	}
	n := 0
	m.Each(want[70].T, want[200].T, func(t *model.Tick) { n++ })
	if n != 131 {
		t.Fatalf("%d seconds in a span of 131", n)
	}
}

func TestTooMuch(t *testing.T) {
	const mb = 1 << 20
	need := uint64(0)
	for i, c := range []struct {
		held, live uint64
		want       bool
	}{
		{4 * mb, 0, false},        // nothing known yet
		{12 * mb, 9 * mb, false},  // at rest
		{70 * mb, 60 * mb, true},  // the last cleanup ran in the middle of a question
		{70 * mb, 9 * mb, true},   // and after it
		{14 * mb, 10 * mb, false}, // tidied
	} {
		if got := tooMuch(c.held, c.live, &need); got != c.want {
			t.Errorf("%d: held %d live %d need %d: %v", i, c.held/mb, c.live/mb, need/mb, got)
		}
	}
}
