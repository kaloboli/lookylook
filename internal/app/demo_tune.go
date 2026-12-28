package app

import (
	"errors"
	"time"

	"lookylook/internal/model"
)

// demoTune pretends to be the settings of a PC that could do with some tuning.
type demoTune struct{ f TuneFacts }

func (d *demoTune) Facts() (*TuneFacts, error) { f := d.f; return &f, nil }

func (d *demoTune) Listen(bool) {}

func (d *demoTune) spot(id string) *int {
	return map[string]*int{"sched": &d.f.Sched, "replay": &d.f.Replay, "windowed": &d.f.Windowed, "mode": &d.f.GameMode, "saver": &d.f.Saver, "trim": &d.f.Trim, "ssdawake": &d.f.Aspm, "wsave": &d.f.WifiSave}[id]
}

func (d *demoTune) Switch(id string) (Prev, error) {
	p := d.spot(id)
	if p == nil {
		return Prev{}, errors.New("LookyLook can't change this one for you")
	}
	was := *p
	*p = model.B2i(id != "replay" && id != "saver" && id != "ssdawake" && id != "wsave")
	return Prev{true, string(rune('0' + max(was, 0)))}, nil
}

func (d *demoTune) Restore(id string, was Prev) error {
	if p := d.spot(id); p != nil {
		*p = model.B2i(was.V == "1")
	}
	return nil
}

// The memory profile went on this long ago in the demo, and made the game faster.
const demoTuned = 50 * time.Minute

func demoTuner(h *Hub) *Tuner {
	now := time.Now().UnixMilli()
	io := &demoTune{TuneFacts{Boot: now - 5*3600_000, Eleven: true, Screens: []ScreenFact{{"DEMO4K", 3840, 2160, 120, 240}, {"DEMO1440", 2560, 1440, 144, 144}}, GPU: "Demo RTX 4070 SUPER", VRAM: 12282, Bar: 256, Lanes: 16, LanesMax: 16,
		RAMType: "DDR5", RAMNow: 6000, RAMRated: 6000, Board: "Demo", Sched: 1, Guard: 1, GameMode: 1, Replay: 1, Windowed: 0, Saver: 0, Plan: "Balanced", Trim: 1, Doze: 1,
		Link: 25e8, LinkMax: 25e8, Adapter: "Realtek Gaming 2.5GbE Family Controller", MyIP: "192.168.1.5", Disks: []DiskFact{{"C:", 312e9, 2e12, true}, {"D:", 71e9, 1e12, false}},
		CPU: "Demo Ryzen 5 7600", WattNow: 220, WattStd: 220, WattMax: 242, OffsetOK: true, Aspm: 1, WifiSave: -1, SSDs: []SSDFact{{"Demo NVMe SSD 2TB", 4, 4, 4, 4}}}}
	t := NewTuner(h, io)
	if !t.st.Router.Told {
		t.st.Router = RouterInfo{Maker: "TP-Link", Model: "Demo AX1500", Told: true}
	}
	if len(t.st.Trials) == 0 {
		at := now - demoTuned.Milliseconds()
		t.st.Trials = []*Trial{{ID: "demoexpo", Item: "expo", Title: "Run the memory at the speed you paid for", Area: "play", Icon: "mem", Metric: "slow", Made: at, At: at, From: at - 14*86400_000, By: "seen"},
			{ID: "demoqueue", Item: "queue", Title: "Give this PC the right of way in the router", Area: "net", Icon: "router", Metric: "busy", Made: now - 9*60_000, At: now - 9*60_000, From: at - 14*86400_000, By: "you"}}
	}
	return t
}
