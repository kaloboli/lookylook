//go:build windows

package main

import "testing"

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
	f, err := (&winTune{hw: readHardware, link: (&winNet{}).Link}).Facts()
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
