package app

import (
	"fmt"
	"testing"
	"time"

	"lookylook/internal/demo"
	"lookylook/internal/model"
)

// A real PC has around 200 programs. The recorder must stay cheap with that many.
func TestCost(t *testing.T) {
	h, _ := NewHub(t.TempDir(), true)
	s := demo.New(h)
	st := simStart()
	var extra []model.AppS
	for i := 0; i < 200; i++ {
		id := model.HashID(fmt.Sprint("app", i))
		h.PutApp(model.AppInfo{ID: id, Name: fmt.Sprint("App ", i), Kind: []string{"app", "windows"}[i%2]})
		extra = append(extra, model.AppS{K: id, N: 1, C: float32(i%7) / 10, M: float32(20 + i)})
	}
	t0 := time.Now()
	const n = 7200
	for i := 0; i < n; i++ {
		k := s.Tick(st + int64(i)*1000)
		k.Apps = append(k.Apps, extra...)
		h.Push(k)
	}
	per := time.Since(t0) / n
	for _, f := range []struct {
		name string
		fn   func() any
	}{{"who 5 min", func() any { return h.Who(model.ResN, st+(n-300)*1000, st+n*1000, 300) }}, {"who 2 h", func() any { return h.Who(model.ResC, st, st+n*1000, 300) }}, {"score 2 h", func() any { return h.Score(st, st+n*1000, 300, 14) }},
		{"score 30 min", func() any { return h.Score(st+(n-1800)*1000, st+n*1000, 300, 14) }}, {"program", func() any { return h.Program(s.ID["steam.exe"], st, st+n*1000, 600) }}, {"hours", func() any { return h.Hours(s.ID["steam.exe"], st+n*1000) }}} {
		t1 := time.Now()
		f.fn()
		fmt.Printf("%-13s %v\n", f.name, time.Since(t1).Round(time.Millisecond))
	}
	fmt.Printf("one recorded second costs %v\n", per)
	if per > 8*time.Millisecond {
		t.Errorf("too slow: %v", per)
	}
	h.Close()
	fmt.Printf("disk: %.1f MB for 2 h\n", float64(h.store.Size())/1e6)
}
