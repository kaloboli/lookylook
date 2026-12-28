package demo

import (
	"strings"
	"time"

	"lookylook/internal/model"
)

// Three stretches of the real recording of 28 December 2026, second by second,
// as exported: what the ping to 1.1.1.1 said. x is a lost one.
var realPings = map[string]string{
	"12:15:22": "40 40 82 x 40 40 x x 40 40 84 x 44 54 62 x x 59 74 x x x 61 45 x x 60",
	"12:18:43": "68 86 x 41 42 49 x x 50 80 98 x x 68 x x x 61 85 x x 55 76 x x x x",
	"12:21:16": "49 73 73 53 78 67 x x x 58 83 x 55 41 76 x x x 44 40 x x 40 x x 41 41",
}

var CET = time.FixedZone("CET", 3600)

// Recording rebuilds 12:12 to 12:24. The stretches above are as measured. The
// seconds between them weren't exported, only their totals: no router ping
// lost, one of 29 ms at 12:17:58, and 97 internet pings lost from 12:17:49 to
// 12:21:41. They're filled in to match.
func Recording(p2 func(i int, lost bool) float32) (ticks []model.Tick, lost int) {
	day := time.Date(2026, 12, 28, 0, 0, 0, 0, CET)
	at := func(s string) int64 {
		c, _ := time.Parse("15:04:05", s)
		return day.Add(time.Duration(c.Hour())*time.Hour + time.Duration(c.Minute())*time.Minute + time.Duration(c.Second())*time.Second).UnixMilli()
	}
	pn := map[int64]float32{}
	for from, l := range realPings {
		for i, v := range strings.Fields(l) {
			ms := float32(-1)
			if v != "x" {
				ms = 0
				for _, c := range v {
					ms = ms*10 + float32(c-'0')
				}
			}
			pn[at(from)+int64(i)*1000] = ms
		}
	}
	a, b := at("12:17:49"), at("12:21:41")
	known := 0
	for t, v := range pn {
		if v == -1 && t >= a && t <= b {
			known++
		}
	}
	var open []int64
	for t := a; t <= b; t += 1000 {
		if _, ok := pn[t]; !ok && t != at("12:17:49") {
			open = append(open, t)
		}
	}
	need := 97 - known
	for i, t := range open { // spread evenly, two at a time, as in the measured stretches
		pn[t] = 52
		if (i/2*2+2)*need/len(open) > (i/2*2)*need/len(open) && i%2 < (i/2*2+2)*need/len(open)-(i/2*2)*need/len(open) {
			pn[t] = -1
		}
	}
	for t := at("12:15:49"); t < a; t += 1000 {
		pn[t] = 47
		if s := t / 1000 % 5; s == 1 || s == 2 {
			pn[t] = -1
		}
	}
	for i, t := 0, at("12:12:00"); t <= at("12:24:00"); i, t = i+1, t+1000 {
		k := model.Tick{T: t, PN: 41, PG: 4.3 + float32(i%7)*.4}
		if v, ok := pn[t]; ok {
			k.PN = v
		}
		if t == at("12:17:58") {
			k.PG = 29
		}
		if t == at("12:19:20") {
			k.PG = 27
		}
		if p2 != nil {
			k.P2 = p2(i, k.PN == -1)
		}
		if k.PN == -1 {
			lost++
		}
		ticks = append(ticks, k)
	}
	return
}
