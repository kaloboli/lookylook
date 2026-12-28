package tune

import (
	"fmt"
	"slices"
	"strings"

	"lookylook/internal/model"
)

// ---- the suggestions ----

const biosUndo = "Go back into the BIOS and switch it off again. If the PC won't start, it usually returns to safe settings by itself after a few tries. If not, clear the BIOS with the jumper or button described in the board's manual. Have the recovery key at hand for this too."

// A BIOS change can make an encrypted Windows ask for its recovery key, and
// without that key the PC stays shut. So getting the key is always the first step.
const keyDanger = " If Windows encrypts the drive, it can ask for the recovery key at the next start, and without that key you can't get in."

func keyFirst(locked int) string {
	const where = "Get its recovery key at aka.ms/myrecoverykey and keep it somewhere other than this PC. Then open Control Panel, BitLocker Drive Encryption, and choose Suspend protection if it's offered. Check afterwards that it's on again."
	if locked == 1 {
		return "Do this first: Windows encrypts this drive. " + where
	}
	return "Do this first: Windows may encrypt this drive, often without having asked. If it does: " + strings.ToLower(where[:1]) + where[1:]
}

var keySource = Source{"Microsoft: find your recovery key", "https://aka.ms/myrecoverykey"}

func biosWhere(board, what string) string {
	b := strings.ToLower(board)
	pick := func(asus, msi, giga, asrock, other string) string {
		switch {
		case strings.Contains(b, "asus"):
			return asus
		case strings.Contains(b, "micro-star"), strings.Contains(b, "msi"):
			return msi
		case strings.Contains(b, "gigabyte"):
			return giga
		case strings.Contains(b, "asrock"):
			return asrock
		}
		return other
	}
	if what == "expo" {
		return pick("On ASUS boards: Ai Tweaker or Extreme Tweaker, Ai Overclock Tuner, then EXPO I.", "On MSI boards: the EXPO or XMP button at the top of the first page, profile 1.", "On Gigabyte boards: Tweaker, XMP/EXPO Profile, then the first profile.", "On ASRock boards: OC Tweaker, DRAM Profile Setting, then the EXPO profile.",
			"Find the setting called EXPO (AMD) or XMP (Intel). It's usually on the first page or under Overclocking or Tweaker. Choose the first profile.")
	}
	return pick("On ASUS boards: the ReSize BAR button at the top, or Advanced, PCI Subsystem Settings.", "On MSI boards: Settings, Advanced, PCIe Sub-system Settings, Re-Size BAR Support.", "On Gigabyte boards: the ReSize BAR button at the top, or Settings, IO Ports.", "On ASRock boards: Advanced, PCI Configuration, Re-Size BAR Support.",
		"Find Re-Size BAR (sometimes Smart Access Memory) and turn it on, along with Above 4G Decoding.")
}

func (t *Tuner) items(now int64) (l []Item, fine []Fine, right map[string]bool) {
	f, w := t.facts, t.readWeek(now)
	if f == nil {
		return
	}
	right = map[string]bool{} // seen to be as it should be, which is more than not being seen to be wrong
	add := func(i Item) {
		i.Part, i.Where = t.place(i.ID)
		l = append(l, i)
	}
	ok := func(id, title, say string, args ...any) {
		right[id] = true
		part, _ := t.place(id)
		fine = append(fine, Fine{part, title, fmt.Sprintf(say, args...)})
	}
	r := t.routerInfo()
	g := guideFor(r.Maker, r.Model)
	bios := "Restart and press Del or F2 as soon as the screen lights up, to get into the BIOS."

	// the screen
	for _, s := range f.Screens {
		id := "hz-" + model.HashID(s.Name)[:6]
		name := model.FirstOf(s.Name, "Your screen")
		if s.Max > s.Hz+3 && s.Hz > 0 {
			add(Item{ID: id, Area: "play", Icon: "screen", Title: "Run " + name + " at its full speed", Now: fmt.Sprintf("%d Hz", s.Hz), To: fmt.Sprintf("%d Hz", s.Max), Metric: "fps", Risk: 1, Open: "screen", Sight: true,
				Why:    []string{fmt.Sprintf("Windows is sending it %d pictures a second, and it says it can show %d at %d × %d.", s.Hz, s.Max, s.W, s.H)},
				Gain:   Gain{Text: fmt.Sprintf("A new picture every %s instead of %s", model.FmtMs(1000/float64(s.Max)), model.FmtMs(1000/float64(s.Hz))), Kind: "sure", Lo: float64(s.Max)/float64(s.Hz)*100 - 100, Hi: float64(s.Max)/float64(s.Hz)*100 - 100},
				Danger: "None to the hardware. With a long or old cable the picture can flicker or go black, and Windows then goes back by itself after 15 seconds.", Undo: "Choose the old speed on the same page.",
				Steps: []string{"Open Settings, System, Display, Advanced display.", fmt.Sprintf("Pick %s at the top, then choose %d Hz.", name, s.Max), "Press Keep changes if the picture looks right.", "If a game has its own refresh rate setting, set it there too."}})
		} else if s.Hz > 0 {
			ok(id, name, "Runs at %d Hz, the most it can do at this size", s.Hz)
		}
	}

	// memory
	switch {
	case f.RAMRated > f.RAMNow+100 && f.RAMNow > 0:
		why := []string{fmt.Sprintf("The sticks are made for %d, but the board runs them at %d. That's the safe default until someone switches their profile on.", f.RAMRated, f.RAMNow)}
		if s := t.limit(w); s != "" {
			why = append(why, s)
		}
		add(Item{ID: "expo", Area: "play", Icon: "mem", Title: "Run the memory at the speed you paid for", Now: fmt.Sprintf("%d MT/s", f.RAMNow), To: fmt.Sprintf("%d MT/s", f.RAMRated), Metric: "slow", Risk: 2, Restart: true, Sight: true, Why: why,
			Gain:   Gain{Text: "2 to 13% more frames a second", Kind: "tests", Lo: 2, Hi: 13},
			Danger: "The profile is officially a mild memory overclock. AMD's warranty doesn't cover damage from it, though ASUS, for one, says its AM5 boards stay covered. The usual trouble is a PC that won't start or crashes now and then. The first start can take several minutes with a black screen: leave it alone." + keyDanger, Undo: biosUndo,
			Steps: []string{keyFirst(f.Locked), "Look up your board's newest BIOS. Hardware has the link.", bios, biosWhere(f.Board, "expo"), "Save and leave (usually F10). Wait: the first start can take several minutes.", "Use the PC for a few days. Crashes or odd errors that weren't there before mean the memory doesn't like it: switch it off again."},
			Src:   []Source{{"TechPowerUp's tests on a 9800X3D, through TweakTown: about 2%", "https://www.tweaktown.com/news/113687/tests-show-ryzen-7-9800x3d-gains-only-2-more-performance-in-games-jumping-from-ddr5-4800-to-ddr5-8000/index.html"}, {"AMD's own claim for its fastest profiles, through Notebookcheck: up to 13%", "https://notebookcheck.net/AMD-claims-up-to-13-higher-FPS-and-15-improvement-in-1-lows-with-new-EXPO-ULL-DDR5-memory-profiles.1313120.0.html"}, {"AMD on EXPO and the warranty", "https://www.amd.com/en/products/processors/technologies/expo.html"}, {"ASUS on EXPO and the warranty, through HotHardware", "https://hothardware.com/news/asus-backtracks-on-voided-warranty-policy"}, keySource}})
	case f.RAMNow > 0 && f.RAMRated > 0:
		ok("expo", "Memory", "Runs at %d MT/s, its rated speed", f.RAMNow)
	}

	t.cardItems(f, w, add, ok)
	t.cpuItems(f, w, add)
	t.driveItems(f, add, ok)

	// graphics card
	if f.Bar > 0 && f.VRAM > 0 {
		if f.Bar <= 256 && barCards(f.GPU) {
			add(Item{ID: "rebar", Area: "play", Icon: "gpu", Title: "Let the processor reach all graphics memory at once", Now: fmt.Sprintf("%d MB at a time", f.Bar), To: fmt.Sprintf("All %d GB", (f.VRAM+512)/1024), Metric: "fps", Risk: 2, Restart: true, Sight: true,
				Why:  []string{"Your card supports Resizable BAR, but the board hasn't switched it on.", "NVIDIA only uses it in games it has tested, so some gain and others don't change at all."},
				Gain: Gain{Text: "2 to 4% on average in games that use it", Kind: "tests", Lo: 2, Hi: 4}, Danger: "It needs the modern start-up mode (UEFI, with CSM off). A very old Windows installation may not start until you undo it." + keyDanger, Undo: biosUndo,
				Steps: []string{keyFirst(f.Locked), bios, biosWhere(f.Board, "rebar"), "If it's greyed out, turn CSM off first, usually under Boot.", "Save and leave (usually F10)."},
				Src:   []Source{{"TechPowerUp: 22 games, on and off", "https://techpowerup.com/review/nvidia-pci-express-resizable-bar-performance-test/27.html"}, keySource}})
		} else if f.Bar > 256 {
			ok("rebar", "Resizable BAR", "On. The processor reaches all of the card's memory")
		}
	}
	if f.LanesMax > 0 && f.Lanes > 0 {
		if f.Lanes < f.LanesMax {
			add(Item{ID: "lanes", Area: "play", Icon: "gpu", Title: "Give the graphics card's slot all its lanes", Now: fmt.Sprintf("%d lanes", f.Lanes), To: fmt.Sprintf("%d lanes", f.LanesMax), Metric: "fps", Risk: 2, Restart: true, Sight: true,
				Why:  []string{fmt.Sprintf("The card can use %d lanes to the processor and has %d. Many boards split the slot when an M.2 SSD sits in a certain place, or when the slot is set to share.", f.LanesMax, f.Lanes)},
				Gain: Gain{Text: "Usually small. LookyLook measures it", Kind: "none"}, Danger: "Low, but an SSD that shares these lanes can disappear until you set it back. If Windows is on that SSD, it won't start until then." + keyDanger, Undo: "Go back into the BIOS and set the slot as it was. Have the recovery key at hand for this too.",
				Steps: []string{keyFirst(f.Locked), "Look in the board's manual which M.2 slot shares lanes with the graphics card's slot.", bios, "Find the setting for the first PCIe x16 slot. It's called bandwidth, bifurcation or lane configuration, usually under Advanced, Onboard Devices or PCI Subsystem. Set it to x16 or Auto.", "Save and leave (usually F10)."}, Src: []Source{keySource}})
		} else {
			ok("lanes", "Graphics card slot", "All %d lanes in use", f.Lanes)
		}
	}
	switch f.Sched {
	case 0:
		add(Item{ID: "sched", Area: "play", Icon: "gpu", Title: "Let the graphics card schedule its own work", Now: "Off", To: "On", Metric: "slow", Risk: 1, Restart: true, Can: true, Open: "graphics", Sight: true,
			Why:  []string{"Frame Generation in games (DLSS 3 and later) only works with it on.", "By itself it barely changes the frame rate. Turn it on for the feature, not for speed."},
			Gain: Gain{Text: "Next to nothing by itself: −0.7 to +0.1%", Kind: "tests", Lo: -.7, Hi: .1}, Danger: "A few people see more stutter with it. If you do, turn it off.", Undo: "Turn it off on the same page and restart.",
			Steps: []string{"Open Settings, System, Display, Graphics, and its advanced or default settings.", "Turn on Hardware-accelerated GPU scheduling.", "Restart."},
			Src:   []Source{{"Tom's Hardware: with and without, through Engadget", "https://www.engadget.com/2300281/hardware-accelerated-gpu-scheduling-not-best-fit-cheap-gpu-reason/"}}})
	case 1:
		ok("sched", "Graphics scheduling", "On, so Frame Generation can work")
	}

	// Windows
	switch f.Replay {
	case 1:
		add(Item{ID: "replay", Area: "play", Icon: "gpu", Title: "Stop recording every minute you play", Now: "Always recording", To: "Only when you ask", Metric: "slow", Risk: 1, Can: true, Open: "captures", Sight: true,
			Why:  []string{"Windows keeps the last minutes of each game on video, in case you want to save them. If you never do, it's work for nothing."},
			Gain: Gain{Text: "About 1 frame a second", Kind: "tests", Lo: .5, Hi: 2}, Danger: "None. You can no longer save something after it happened. Recording with Win, Alt and R still works.", Undo: "Turn Record what happened on again on the same page.",
			Steps: []string{"Open Settings, Gaming, Captures.", "Turn off Record what happened."}, Src: []Source{{"LTT Labs: Game Bar recording, through Gigazine", "https://gigazine.net/gsc_news/en/20260826-pc-screen-recorder/"}}})
	case 0:
		ok("replay", "Background recording", "Off")
	}
	switch f.Windowed {
	case 0, -1:
		if f.Windowed < 0 && !f.Eleven {
			break
		}
		now := "Off"
		if f.Windowed < 0 {
			now = "Never set"
		}
		add(Item{ID: "windowed", Area: "play", Icon: "screen", Title: "Show windowed games the quick way", Now: now, To: "On", Metric: "slow", Risk: 1, Can: true, Open: "graphics", Sight: true,
			Why:  []string{"Games in a window or borderless window take a detour through Windows before each picture shows. This removes it for DirectX 10 and 11 games. DirectX 12 games already work this way."},
			Gain: Gain{Text: "Less delay. Microsoft gives no number", Kind: "none"}, Danger: "An old game can show a wrong picture with it. Windows lets you switch it off for that game alone.", Undo: "Turn it off on the same page.",
			Steps: []string{"Open Settings, System, Display, Graphics.", "Turn on Optimizations for windowed games.", "Restart the game."}, Src: []Source{{"Microsoft: optimizations for windowed games", "https://support.microsoft.com/en-us/topic/3f006843-2c7e-4ed0-9a5e-f9389e535952"}}})
	case 1:
		ok("windowed", "Windowed games", "Shown the quick way")
	}
	switch f.GameMode {
	case 0:
		add(Item{ID: "mode", Area: "play", Icon: "console", Title: "Turn Game Mode back on", Now: "Off", To: "On", Metric: "slow", Risk: 1, Can: true, Open: "gamemode", Sight: true,
			Why:  []string{"Windows then holds back updates and other work of its own while you play. It's on unless someone turns it off."},
			Gain: Gain{Text: "Depends on what else is running", Kind: "none"}, Danger: "None.", Undo: "Turn it off on the same page.", Steps: []string{"Open Settings, Gaming, Game Mode.", "Turn it on."}})
	case 1:
		ok("mode", "Game Mode", "On")
	}
	switch f.Saver {
	case 1:
		add(Item{ID: "saver", Area: "all", Icon: "power", Title: "Leave the Power saver plan", Now: model.FirstOf(f.Plan, "Power saver"), To: "Balanced", Metric: "slow", Risk: 1, Can: true, Open: "plans", Sight: true,
			Why:  []string{"This plan holds the processor's speed down all the time. Balanced still slows it down when there's nothing to do."},
			Gain: Gain{Text: "Depends on the processor. Measure it", Kind: "none"}, Danger: "None. It uses a little more power when the PC is busy.", Undo: "Choose Power saver again on the same page.", Steps: []string{"Open Control Panel, Power Options.", "Choose Balanced."}})
	case 0:
		ok("saver", "Power plan", "%s, which doesn't hold the processor back", model.FirstOf(f.Plan, "Balanced"))
	}
	if f.Trim == 0 {
		add(Item{ID: "trim", Area: "disk", Icon: "disk", Title: "Let Windows tell your SSD what's empty", Now: "Off", To: "On", Metric: "disk", Risk: 1, Can: true, Restart: true, Sight: true,
			Why:  []string{"Without TRIM an SSD doesn't know which parts are free, and writing gets slower as it fills up."},
			Gain: Gain{Text: "Depends on how full the drive is", Kind: "none"}, Danger: "None on an SSD.", Undo: "Run fsutil behavior set DisableDeleteNotify 1 as administrator.", Steps: []string{"Open Terminal as administrator.", "Run: fsutil behavior set DisableDeleteNotify 0", "Restart."}})
	} else if f.Trim == 1 {
		ok("trim", "SSD clean-up (TRIM)", "On")
	}
	// the network
	pcName := t.PCName()
	t.nicItems(f, w, r, g, add, ok)
	if w.busyMins >= 5 && w.quiet > 0 {
		if w.busy > w.quiet+25 && w.busy > w.quiet*1.8 {
			down, up := mbit(w.top*.9), "90% of your upload speed"
			best, src := (1-w.quiet/w.busy)*100, slices.Clone(g.src)
			why := []string{fmt.Sprintf("When something fills your line, ping goes from %s to %s, measured over %s this week. Packets are waiting in a queue.", model.FmtMs(w.quiet), model.FmtMs(w.busy), model.Plural(w.busyMins, "busy minute", "busy minutes"))}
			if g.limit != "" {
				why = append(why, g.limit)
			}
			if f.Wifi && f.Band != "2.4" && strings.Contains(strings.ToUpper(r.Model), "AX12") {
				why = append(why, "Good to know: owners of the Archer AX12 reported in July 2026 that its limit isn't applied to devices on 5 GHz Wi-Fi, only to those on a cable. TP-Link logged it as a bug, and its update notes don't say that it's fixed. If the comparison shows no difference, that's why: set a download limit in Steam and the like instead.")
				src = append(src, Source{"TP-Link community: QoS on the AX12 over Wi-Fi", "https://community.tp-link.com/en/home/threads/topic/868104"})
			}
			gain := Gain{Text: fmt.Sprintf("At best %.0f%% less ping while the line is busy", best), Kind: "yours", Lo: 0, Hi: best}
			add(Item{ID: "queue", Area: "net", Icon: "router", Title: "Give this PC the right of way in " + r.Name(), Now: "First come, first served", To: "This PC goes first", Metric: "busy", Risk: 1, Why: why, Gain: gain,
				Danger: "Low, but it lowers the top speed a little, on purpose. On a fast line some routers can't keep up with it on: if a speed test drops a lot, turn it off.", Undo: "Turn it off on the same page.",
				Steps: append(g.steps(r, g.queue, down, up, pcName), "Come back here and press It's done. LookyLook compares the next downloads with the ones before."), Src: src})
		} else {
			ok("queue", "Ping while the line is busy", "%s, against %s when it's quiet. No queue worth fixing", model.FmtMs(w.busy), model.FmtMs(w.quiet))
		}
	}
	// a protection that costs speed. It's named, and left to the person.
	if f.Guard == 1 {
		why := []string{"Memory integrity checks everything that wants to run at the heart of Windows, which costs the processor some time. According to PCWorld, Windows switched it on by itself on many PCs in October 2026.", "It keeps out programs that hide below your virus scanner. Some games' anti-cheat also asks for it."}
		if s := t.limit(w); s != "" {
			why = append(why, s)
		}
		add(Item{ID: "guard", Area: "play", Icon: "chip", Title: "Memory integrity costs some speed", Now: "On, protecting you", To: "Leave it on", Metric: "fps", Risk: 2, Restart: true, Open: "guard", Call: true, Sight: true, Why: why,
			Gain:   Gain{Text: "From nothing to 10% more frames a second without it", Kind: "tests", Lo: 0, Hi: 10},
			Danger: "Turning it off lets a malicious driver take over the whole PC. That's why LookyLook doesn't recommend it and won't do it for you.", Undo: "Turn it on again on the same page and restart.",
			Steps: []string{"If you still want to know what it costs: open Windows Security, Device security, Core isolation details.", "Turn Memory integrity off and restart. LookyLook notices and starts measuring.", "Turn it back on when you know."},
			Src:   []Source{{"Tom's Hardware: up to 10% on an RTX 4090", "https://www.tomshardware.com/news/windows-vbs-harms-performance-rtx-4090"}, {"PCWorld: hardly any difference in ten games", "https://www.pcworld.com/article/541137/tested-does-windows-11-nuke-gaming-performance.html"}, {"PCWorld: on by default from October 2026", "https://www.pcworld.com/article/3227631/windows-11-will-be-more-secure-from-october-but-gamers-could-suffer-as-a-result.html"}}})
	}
	// what this PC itself has shown comes first, then what is certain, then what others found; the easy ones first
	kind := map[string]int{"yours": 0, "sure": 1, "tests": 2, "none": 3}
	slices.SortStableFunc(l, func(a, b Item) int {
		if kind[a.Gain.Kind] != kind[b.Gain.Kind] {
			return kind[a.Gain.Kind] - kind[b.Gain.Kind]
		}
		if a.Risk != b.Risk {
			return a.Risk - b.Risk
		}
		return model.B2i(b.Gain.Hi > a.Gain.Hi) - model.B2i(b.Gain.Hi < a.Gain.Hi)
	})
	for i := range l {
		if tr := t.trialFor(l[i].ID); tr != nil {
			l[i].Trial = tr.ID
		}
		l[i].Hidden = t.st.Hide[l[i].ID] != 0
	}
	return
}
