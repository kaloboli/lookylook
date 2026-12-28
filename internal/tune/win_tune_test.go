//go:build windows

package tune

import (
	"testing"

	"lookylook/internal/devices"
	"lookylook/internal/home"
	"lookylook/internal/win"
)

// The power plan must come back exactly as it was.
func TestPlanThereAndBack(t *testing.T) {
	plan := activePlan()
	if plan == "" || spotAspm.read(plan) < 0 {
		t.Skip("no power plans here")
	}
	old := spotAspm.read(plan)
	defer func() { spotAspm.write(plan, old); setPlan(plan) }()
	if err := spotAspm.write(plan, 2); err != nil {
		t.Skip(err)
	}
	nv := spotNvme.read(plan)
	p, err := planTo(planSpots["ssdawake"])
	if err != nil || spotAspm.read(plan) != 0 || spotNvme.read(plan) > 0 {
		t.Fatal(err, p, spotAspm.read(plan), spotNvme.read(plan))
	}
	if err := planBack(planSpots["ssdawake"], p.V); err != nil || spotAspm.read(plan) != 2 || spotNvme.read(plan) != nv {
		t.Error(err, p, spotAspm.read(plan), spotNvme.read(plan))
	}
	if planBack(planSpots["ssdawake"], "nonsense") == nil {
		t.Error("took nonsense")
	}
}

// Whatever a PC lacks, reading its settings must not fail over it.
func TestFactsAnywhere(t *testing.T) {
	f, err := (&winTune{hw: devices.ReadHardware, link: (&home.WinNet{}).Link}).Facts()
	if err != nil || f == nil {
		t.Fatal(err)
	}
	t.Logf("%+v", *f)
	t.Logf("%+v", listen())
	if _, ok := ssdLink(`SCSI\DISK&VEN_ATA&PROD_NONE\1`, "x"); ok {
		t.Error("found an SSD that isn't there")
	}
	nicSettings(adapterClass + `\0000`)
}

// Every switch must do what it says, and undo must leave no trace.
func TestSwitches(t *testing.T) {
	w := System(func() (*devices.Hardware, error) { return nil, nil })
	for id, s := range tuneSpots {
		s.Drop()
		for _, before := range []string{"", s.Want, "1"} {
			if id == "windowed" && before != "" {
				before = "VRROptimizeEnable=1;" + windowedKey + "=0;"
			}
			if before != "" {
				if err := s.Write(before); err != nil {
					t.Fatal(id, err)
				}
			}
			p, err := w.Switch(id)
			if err != nil || p.Had != (before != "") {
				t.Fatalf("%s: %+v %v", id, p, err)
			}
			if id == "windowed" {
				if getPref(s.Read(), windowedKey) != "1" || before != "" && getPref(s.Read(), "VRROptimizeEnable") != "1" {
					t.Errorf("windowed: %q", s.Read())
				}
			} else if s.Read() != s.Want {
				t.Errorf("%s: %q, want %q", id, s.Read(), s.Want)
			}
			if err := w.Restore(id, p); err != nil {
				t.Fatal(id, err)
			}
			if s.Read() != before || s.Has() != (before != "") {
				t.Errorf("%s: undo left %q, it was %q", id, s.Read(), before)
			}
			s.Drop()
		}
	}
	if _, err := w.Switch("guard"); err == nil {
		t.Error("switched off a protection")
	}
	g, ok := planGUID(planBalanced)
	if !ok || g[0] != 0x22 || g[3] != 0x38 || g[8] != 0x96 || g[15] != 0x2e {
		t.Errorf("%x", g)
	}
}

func TestFacts(t *testing.T) {
	f, err := System(func() (*devices.Hardware, error) {
		return &devices.Hardware{Board: devices.Board{Maker: "X"}, RAM: devices.RAM{Type: "DDR5", Sticks: []devices.Stick{{GB: 32, Rated: 6000, Speed: 4800}, {GB: 32, Rated: 5600, Speed: 4800}}}}, nil
	}).Facts()
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("%+v", *f)
	if f.RAMNow != 4800 || f.RAMRated != 5600 || len(f.Disks) == 0 || f.Boot == 0 {
		t.Errorf("%+v", *f)
	}
	if len(f.Screens) == 0 || f.Screens[0].W == 0 || f.Screens[0].Max < f.Screens[0].Hz {
		t.Errorf("screens: %+v", f.Screens)
	}
	if win.StandIn("nvml.dll") != "" && (f.Bar != 256 || f.Lanes != 8 || f.LanesMax != 16 || f.VRAM == 0) {
		t.Errorf("card: %+v", *f)
	}
}
