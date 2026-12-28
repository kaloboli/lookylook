package app

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"lookylook/internal/home"
	"lookylook/internal/model"
)

// The settings of each part, and the program or page they're in.

type Part struct {
	K    string `json:"k"`
	Name string `json:"name"`
	Icon string `json:"icon"`
	Say  string `json:"say"` // how it's set now
	Air  string `json:"air,omitempty"`
}

var places = map[string][2]string{
	"gpuauto": {"gpu", ""}, "gpupower": {"gpu", "NVIDIA app"}, "gpuvolt": {"gpu", "MSI Afterburner"}, "cap": {"gpu", "NVIDIA app"},
	"expo": {"board", "BIOS"}, "pbo": {"board", "BIOS"}, "rebar": {"board", "BIOS"}, "lanes": {"board", "BIOS"},
	"ssdlink": {"disk", "BIOS"}, "ssdawake": {"disk", "Windows power plan"}, "ssdmode": {"disk", ""}, "trim": {"disk", "Windows"},
	"wsave": {"nic", "Windows power plan"}, "wscan": {"nic", "Wi-Fi driver"}, "wroam": {"nic", "Wi-Fi driver"}, "eee": {"nic", "Network driver"}, "duplex": {"nic", "Network driver"},
	"band": {"router", "Router page"}, "wchan": {"router", "Router page"}, "wwidth": {"router", "Router page"}, "ofdma": {"router", "Router page"}, "fair": {"router", "Router page"}, "queue": {"router", "Router page"},
}

func (t *Tuner) place(id string) (part, where string) {
	p, ok := places[id]
	if !ok {
		return "win", "Windows"
	}
	switch id {
	case "gpuauto":
		p[1] = "NVIDIA app"
		if t.facts != nil && radeon(t.facts.GPU) {
			p[1] = "AMD Adrenalin"
		}
	case "ssdmode":
		p[1] = "The SSD's own app"
		if t.facts != nil {
			if _, a := ssdApp(t.facts.SSDs); a != nil {
				p[1] = a.app
			}
		}
	}
	return p[0], p[1]
}

const measureIt = "No figure worth trusting. LookyLook measures it"

func radeon(s string) bool { return strings.Contains(strings.ToLower(s), "radeon") }
func rtx(s string) bool    { return strings.Contains(strings.ToUpper(s), "RTX") }

type addItem = func(Item)
type sayFine = func(id, title, say string, args ...any)

// ---- graphics card, through its maker's app ----

func (t *Tuner) cardItems(f *TuneFacts, w *weekStat, add addItem, ok sayFine) {
	if f.Laptop { // the maker of the laptop sets these
		return
	}
	slow := ""
	if w.play >= 30 && w.cardFull < .35 {
		slow = fmt.Sprintf("In %s the card was flat out only %.0f%% of the time this week, so more speed from the card changes little there.", t.h.AppName(w.game), w.cardFull*100)
	}
	with := func(l ...string) []string {
		if slow != "" {
			l = append(l, slow)
		}
		return l
	}
	const one = "Automatic tuning, the power limit and an undervolt all pull on the same thing. Try one, measure it, then decide about the next."
	switch {
	case rtx(f.GPU):
		if f.OffsetOK && f.Offset > 0 {
			ok("gpuauto", "Clock of the graphics card", "Raised by %d MHz", f.Offset)
		} else {
			now := "No tuning seen"
			if f.OffsetOK {
				now = "Clocks as shipped"
			}
			add(Item{ID: "gpuauto", Area: "play", Icon: "gpu", Title: "Let NVIDIA's app find your card's own best clocks", Now: now, To: "Automatic tuning on", Metric: "fps", Risk: 1, Blind: !f.OffsetOK,
				Why:  with("No two chips are equal, and the factory clock is set for the weakest. The app raises yours step by step while it checks for errors.", one),
				Gain: Gain{Text: "5 to 9% more frames, on an RTX 4070 Ti", Kind: "tests", Lo: 5, Hi: 9}, Danger: "Low. NVIDIA says it doesn't harm the card or its warranty. A game can still crash if the result is a little too eager: turn it off if that starts.", Undo: "Turn Automatic Tuning off on the same page. The card is back to its factory clocks at once.",
				Steps: []string{"Open the NVIDIA app, then System, Performance.", "Turn on Automatic Tuning and accept the note.", "Leave the PC alone while it tests, 10 to 20 minutes. Close games and videos first.", "Come back here and press It's done."},
				Src:   []Source{{"XDA's test: three games on an RTX 4070 Ti", "https://www.xda-developers.com/i-let-the-nvidia-app-overclock-my-gpu-heres-how-it-went/"}, {"Tom's Hardware on the warranty", "https://www.tomshardware.com/pc-components/gpu-drivers/nvidia-app-beta-offers-warranty-safe-gpu-tuning-and-improved-stream-recording"}}})
		}
		if f.WattNow > 0 && f.WattStd > 0 {
			if f.WattNow >= f.WattStd*97/100 {
				to := (f.WattStd*8/10 + 2) / 5 * 5
				add(Item{ID: "gpupower", Area: "play", Icon: "gpu", Title: "Lower the card's power limit", Now: fmt.Sprintf("%d W", f.WattNow), To: fmt.Sprintf("%d W (80%%)", to), Metric: "fpw", Risk: 1, Sight: true,
					Why:  with("The last watts bring the least speed. With less heat the fans turn slower, and in summer the room stays cooler. It costs a few frames, so this is for quiet and heat, not for speed.", one),
					Gain: Gain{Text: "12% less power for 2% fewer frames, on an RTX 4090", Kind: "tests", Lo: 7, Hi: 14}, Danger: "None to the card. You lose a few frames a second when it's flat out.", Undo: "Set it back to 100% on the same page.",
					Steps: []string{"Open the NVIDIA app, then System, Performance.", "Set the power target to 80%. MSI Afterburner has the same slider, called Power Limit.", "Play as usual. LookyLook sees the new limit by itself and starts measuring."},
					Src:   []Source{{"Tom's Hardware: an RTX 4090 at each power limit", "https://www.tomshardware.com/uk/news/improving-nvidia-rtx-4090-efficiency-through-power-limiting"}}})
			} else {
				ok("gpupower", "Power limit of the graphics card", "%d W, below the factory's %d W", f.WattNow, f.WattStd)
			}
		}
		if strings.Contains(strings.ToUpper(f.GPU), "4070 SUPER") {
			add(Item{ID: "gpuvolt", Area: "play", Icon: "gpu", Title: "Undervolt the card: same clocks, fewer watts", Now: "Can't be seen from here", To: "2700 MHz at 950 mV", Metric: "fpw", Risk: 2, Blind: true,
				Why:  with("Your card gives each clock speed more voltage than most chips need. With less voltage at the same clock it draws less and runs cooler.", one),
				Gain: Gain{Text: "About 50 W less for 1 frame a second, on an RTX 4070 SUPER", Kind: "tests", Lo: 20, Hi: 28}, Danger: "Too little voltage makes a game crash or the driver restart. It doesn't harm the card. Keep Afterburner from applying it at startup until it has run well for a week.", Undo: "Press Reset in MSI Afterburner.",
				Steps: []string{"Install MSI Afterburner and press Ctrl and F to open the curve.", "Hold Alt and drag the point at 950 mV up until it reads 2700 MHz.", "Hold Shift, select everything to the right of that point, and drag it below 2700 MHz. Press Apply: the line right of it goes flat.", "Play your heaviest game for an hour. If it crashes, choose 2650 MHz at the same voltage.", "Save it to a profile, then come back here and press It's done."},
				Src:   []Source{{"TutKit's test on an RTX 4070 SUPER: 212 W down to 162 W", "https://www.tutkit.com/en/magazine/389-undervolting-the-graphics-card-rtx-4070-super"}}})
		}
	case radeon(f.GPU):
		add(Item{ID: "gpuauto", Area: "play", Icon: "gpu", Title: "Let AMD's app undervolt your card", Now: "Can't be seen from here", To: "Undervolt GPU", Metric: "fpw", Risk: 2, Blind: true,
			Why:  with("AMD's app can lower the card's voltage while it keeps the clock speed. The card then draws less, or uses the room to run faster."),
			Gain: Gain{Text: measureIt, Kind: "none"}, Danger: "A game can crash if your chip needs more voltage: go back if it does. AMD's warranty doesn't cover damage from running outside factory settings.", Undo: "Choose Default on the same page.",
			Steps: []string{"Open AMD Software, then Performance, Tuning.", "Under Automatic Tuning, choose Undervolt GPU. Not every card has it.", "Come back here and press It's done."}, Src: []Source{{"AMD: tuning a card in its app", "https://amd.com/en/resources/support-articles/faqs/DH3-020.html"}}})
	}
	// frames beyond what the screen can show
	if len(f.Screens) > 0 && w.play >= 30 && !radeon(f.GPU) && f.GPU != "" {
		if hz := f.Screens[0].Hz; hz >= 100 && w.fps > float64(hz)*.98 {
			add(Item{ID: "cap", Area: "play", Icon: "frames", Title: "Cap the frames just under your screen's speed", Now: fmt.Sprintf("About %.0f fps on a %d Hz screen", w.fps, hz), To: fmt.Sprintf("%d fps", hz-3), Metric: "slow", Risk: 1,
				Why:  []string{fmt.Sprintf("In %s the card makes more frames than the screen can show. With G-SYNC the screen follows the card only below its top speed, so a cap 3 frames under it keeps the picture whole and the wait short.", t.h.AppName(w.game))},
				Gain: Gain{Text: "Steadier frames. The highest number goes down", Kind: "none"}, Danger: "None. It only helps on a screen with G-SYNC or FreeSync turned on.", Undo: "Turn Max Frame Rate off again.",
				Steps: []string{"Open the NVIDIA app, then Graphics, Global Settings.", fmt.Sprintf("Set Max Frame Rate to %d.", hz-3), "Set Vertical Sync to On there, and off inside the game.", "Come back here and press It's done."}, Src: []Source{{"Blur Busters: the best G-SYNC settings, measured", "https://static.blurbusters.com/gsync/gsync101-input-lag-tests-and-settings/14"}}})
		}
	}
}

// ---- processor ----

func (t *Tuner) cpuItems(f *TuneFacts, w *weekStat, add addItem) {
	// the desktop ones that have both settings: Ryzen 5000, 7000 and 9000
	n := ""
	if _, s, ok := strings.Cut(f.CPU, "Ryzen "); ok && !f.Laptop {
		for _, p := range strings.Fields(s) {
			if len(p) >= 4 && strings.Trim(p[:4], "0123456789") == "" {
				n = p
				break
			}
		}
	}
	if n == "" || !strings.Contains("579", n[:1]) || strings.ContainsAny(n[4:], "HU") || n == "5800X3D" || n == "5700X3D" || n == "5600X3D" {
		return
	}
	why := []string{"Your processor speeds itself up until it reaches a limit of heat or power. With a little less voltage it reaches that limit later, so it runs faster or cooler by itself.", "In one test Precision Boost alone gave a Ryzen 5 7600 1% at best. The lower voltage is the part that does the work."}
	if s := t.limit(w); s != "" {
		why = append(why, s)
	}
	add(Item{ID: "pbo", Area: "play", Icon: "cpu", Title: "Give the processor a little less voltage", Now: "Can't be seen from here", To: "Curve Optimizer, all cores, −10", Metric: "slow", Risk: 2, Blind: true, Why: why,
		Gain:   Gain{Text: "3 to 5% in processor tests, less in games", Kind: "tests", Lo: 0, Hi: 5},
		Danger: "Too little voltage makes the PC freeze or restart, sometimes only days later and when it's doing nothing. It counts as overclocking, so AMD's warranty doesn't cover damage from it." + keyDanger, Undo: biosUndo,
		Steps: []string{keyFirst(f.Locked), "To try it without the BIOS first: AMD's Ryzen Master has the same Curve Optimizer.", "Restart and press Del or F2 as soon as the screen lights up, to get into the BIOS.", pboWhere(f.Board), "Set Precision Boost Overdrive to Advanced. Open Curve Optimizer and choose All Cores, Negative, 10.", "Save and leave (usually F10).", "Run Cinebench for half an hour, then use the PC for a few days. If all is well you can go to 15, then 20. After any freeze, go back 5.", "Come back here and press It's done."},
		Src:   []Source{{"A Ryzen 5 7600X at −15: 5% on all cores, 3% on one", "https://windowsforum.com/news/ryzen-5-7600x-curve-optimizer-gains-also-include-pbo.444975/"}, {"The FPS Review: a Ryzen 5 7600 with Precision Boost only", "https://www.thefpsreview.com/2023/07/31/amd-ryzen-5-7600-vs-ryzen-5-7600x-cpu-review/8"}, {"Tom's Hardware: how to, and the warranty", "https://www.tomshardware.com/pc-components/cpus/how-to-use-precision-boost-overdrive-and-curve-optimizer-to-improve-ryzen-cpu-performance"}, keySource}})
}

func pboWhere(board string) string {
	b := strings.ToLower(board)
	if strings.Contains(b, "micro-star") || strings.Contains(b, "msi") {
		return "On MSI boards: Overclocking, Advanced CPU Configuration, AMD Overclocking. Accept the warning."
	}
	return "Look for AMD Overclocking, usually under Advanced, and accept the warning. Some boards also show Precision Boost Overdrive under Tweaker."
}

// ---- SSD ----

type ssdTool struct{ match, app, mode string }

var ssdTools = []*ssdTool{
	{"samsung", "Samsung Magician", "Full Performance"},
	{"wd_black", "WD Dashboard", "Gaming Mode"}, {"wd black", "WD Dashboard", "Gaming Mode"}, {"wds", "WD Dashboard", "Gaming Mode"},
}

func ssdApp(l []SSDFact) (string, *ssdTool) {
	for _, d := range l {
		for _, a := range ssdTools {
			if strings.HasPrefix(strings.ToLower(d.Name), a.match) {
				return d.Name, a
			}
		}
	}
	return "", nil
}

func (t *Tuner) driveItems(f *TuneFacts, add addItem, ok sayFine) {
	full := len(f.SSDs) > 0
	for _, d := range f.SSDs {
		if d.Gen == 0 || d.GenMax == 0 || d.Lanes == 0 {
			full = false
			continue
		}
		if d.Gen < d.GenMax || d.Lanes < d.LanMax {
			full = false
			add(Item{ID: "ssdlink", Area: "disk", Icon: "disk", Title: "Run " + d.Name + " at its full link speed", Now: pcie(d.Gen, d.Lanes), To: pcie(d.GenMax, d.LanMax), Metric: "disk", Risk: 2, Restart: true, Sight: true,
				Why:  []string{"Both the SSD and its slot say they can go faster than they do now. That's usually a BIOS setting for the slot, or a slot that shares its lanes."},
				Gain: Gain{Text: "Games load up to 15% quicker, often no difference", Kind: "tests", Lo: 0, Hi: 15}, Danger: "If the SSD becomes unreliable at the higher speed, Windows may not start until you set it back." + keyDanger, Undo: "Go back into the BIOS and set the slot as it was. Have the recovery key at hand for this too.",
				Steps: []string{keyFirst(f.Locked), "Restart and press Del or F2 as soon as the screen lights up, to get into the BIOS.", fmt.Sprintf("Find the link speed of the M.2 slot, usually under Advanced, PCI Subsystem or Onboard Devices. Set it to Auto, or to Gen%d.", d.GenMax), "Save and leave (usually F10)."},
				Src:   []Source{{"TechSpot: loading times on each PCI Express generation", "https://www.techspot.com/review/3023-pcie-5-vs-pcie-4-ssd-gaming/"}, keySource}})
			break // one at a time
		}
	}
	if full {
		ok("ssdlink", "SSD link", "Full speed on every SSD")
	}
	if len(f.SSDs) > 0 && !f.Laptop && f.Aspm >= 0 {
		if f.Aspm > 0 || f.NvTol > 0 {
			now := []string{}
			if f.Aspm > 0 {
				now = append(now, "Link may sleep")
			}
			if f.NvTol > 0 {
				now = append(now, fmt.Sprintf("%d ms to wake up", f.NvTol))
			}
			add(Item{ID: "ssdawake", Area: "disk", Icon: "disk", Title: "Keep the SSD awake between requests", Now: strings.Join(now, ", "), To: "Always ready", Metric: "disk", Risk: 1, Can: true, Open: "plans", Sight: true,
				Why:  []string{"Your power plan lets the SSD and its link nap when there's nothing to do, and the next request waits until they're up again. Microsoft's own High performance plan allows the SSD no such wait."},
				Gain: Gain{Text: measureIt, Kind: "none"}, Danger: "None. The PC draws a little more when it's doing nothing, and the SSD runs slightly warmer.", Undo: "Press Undo here, or set Link State Power Management back in the plan's advanced settings.",
				Steps: []string{"Open Control Panel, Power Options, Change plan settings, Change advanced power settings.", "Set PCI Express, Link State Power Management to Off.", "The wait allowed to the SSD itself is hidden there. Do it for me sets both."},
				Src:   []Source{{"Microsoft: what each power plan allows an SSD", "https://learn.microsoft.com/en-us/windows-hardware/design/component-guidelines/power-management-for-storage-hardware-devices-nvme"}}})
		} else {
			ok("ssdawake", "SSD power saving", "Off, so it's always ready")
		}
	}
	if n, a := ssdApp(f.SSDs); a != nil && !f.Laptop {
		steps := []string{"Install " + a.app + " and choose " + n + ".", "Turn on " + a.mode + "."}
		src := Source{"KitGuru: what the mode does", "https://kitguru.net/components/ssd-drives/simon-crisp/wd-black-sn850x-with-heatsink-2tb-ssd-review/2"}
		if a.match == "samsung" {
			steps[1] = "Open Performance Optimization and choose Full Performance. Don't switch the PC off while it changes."
			src = Source{"Samsung's modes explained", "https://datacenterdisk.com/samsung-990-pro-performance-mode-guide"}
		}
		add(Item{ID: "ssdmode", Area: "disk", Icon: "disk", Title: "Turn off power saving inside the SSD", Now: "Can't be seen from here", To: a.mode, Metric: "disk", Risk: 1, Blind: true,
			Why:  []string{"The drive also saves power on its own, whatever Windows asks. Its maker's app can switch that off. Not every model has it."},
			Gain: Gain{Text: measureIt, Kind: "none"}, Danger: "Low. The SSD draws more when idle and runs warmer.", Undo: "Choose the standard mode in the same app.", Steps: append(steps, "Come back here and press It's done."), Src: []Source{src}})
	}
}

func pcie(gen, lanes int) string { return fmt.Sprintf("PCIe %d.0 x%d", gen, lanes) }

// ---- the network card of this PC, and the Wi-Fi settings of the router ----

func (f *TuneFacts) nic(match ...string) *NicSet {
	for i := range f.Nic {
		s := strings.ToLower(f.Nic[i].Key + " " + f.Nic[i].Name)
		all := true
		for _, m := range match {
			all = all && strings.Contains(s, m)
		}
		if all {
			return &f.Nic[i]
		}
	}
	return nil
}

func (t *Tuner) nicItems(f *TuneFacts, w *weekStat, r home.RouterInfo, g *routerGuide, add addItem, ok sayFine) {
	if f.Link <= 0 {
		return
	}
	spiky := w.spikes >= 5
	spikes := fmt.Sprintf("Your router took over %d ms to answer in %s this week. Normally it takes %s.", spikeMs, model.Plural(w.spikes, "minute", "minutes"), model.FmtMs(w.routerMid))
	card := model.FirstOf(f.Adapter, "your network card")
	driver := func(name, to string) []string {
		return []string{"Open Device Manager, Network adapters, and double-click " + card + ".", "On the Advanced tab, choose " + name + " and set it to " + to + ".", "Press OK. The connection drops for a second."}
	}
	if !f.Wifi {
		if d := f.nic("*speedduplex"); d != nil && d.Raw != "" && d.Raw != "0" {
			add(Item{ID: "duplex", Area: "net", Icon: "jack", Title: "Let the network card choose its own speed", Now: model.FirstOf(d.Now, fmtLink(f.Link)), To: "Auto Negotiation", Metric: "busy", Risk: 1, Open: "devmgr", Sight: true,
				Why:  []string{"The speed of the cable connection is fixed by hand. If the router's side doesn't match exactly, the link gets slow or loses packets."},
				Gain: Gain{Text: measureIt, Kind: "none"}, Danger: "None.", Undo: "Choose the old value again.", Steps: driver(d.Name, "Auto Negotiation")})
		} else if d != nil && d.Raw == "0" {
			ok("duplex", "Network cable", "Chooses its own speed, now %s", fmtLink(f.Link))
		}
		switch {
		case f.Doze == 0:
			ok("eee", "Network card", "Doesn't doze off between packets")
		case f.Doze > 0 && (w.routerLoss >= 5 || spiky):
			why := spikes
			if w.routerLoss >= 5 {
				why = fmt.Sprintf("Pings to your own router got lost in %s this week, over a cable. That shouldn't happen.", model.Plural(w.routerLoss, "minute", "minutes"))
			}
			add(Item{ID: "eee", Area: "net", Icon: "jack", Title: "Stop the network card from dozing off", Now: "Energy Efficient Ethernet on", To: "Off", Metric: map[bool]string{true: "rloss", false: "rspike"}[w.routerLoss >= 5], Risk: 1, Open: "devmgr", Sight: true,
				Why:  []string{why, "One known cause is Energy Efficient Ethernet, which lets the card sleep between packets."},
				Gain: Gain{Text: "All of it or nothing. Measure it", Kind: "none"}, Danger: "None. It uses a fraction of a watt more, and the connection drops for a second when you change it.", Undo: "Set it back to Enabled.", Steps: driver("Energy Efficient Ethernet", "Disabled"),
				Src: []Source{{"Intel's advice for its own 2.5 Gbit cards", "https://community.intel.com/t5/Ethernet-Products/Intel-Communication-Intel-Ethernet-Controller-I226-Series-Random/m-p/1583692"}}})
		}
		return
	}

	// this PC's side of the Wi-Fi
	if f.WifiSave > 0 {
		add(Item{ID: "wsave", Area: "net", Icon: "wifi", Title: "Stop the Wi-Fi card from saving power", Now: [4]string{"", "Low", "Medium", "Maximum"}[min(f.WifiSave, 3)] + " power saving", To: "Maximum performance", Metric: "rspike", Risk: 1, Can: true, Open: "plans", Sight: true,
			Why:  []string{"Your power plan lets the Wi-Fi card nap between packets, and what arrives meanwhile has to wait in the router."},
			Gain: Gain{Text: measureIt, Kind: "none"}, Danger: "None. It uses slightly more power.", Undo: "Press Undo here, or choose the old value on the same page.", Steps: []string{"Open Control Panel, Power Options, Change plan settings, Change advanced power settings.", "Under Wireless Adapter Settings, set Power Saving Mode to Maximum Performance."}})
	} else if f.WifiSave == 0 {
		ok("wsave", "Wi-Fi power saving", "Off in the power plan")
	}
	if d := f.nic("scan", "block"); d != nil && d.Raw == "0" && spiky {
		add(Item{ID: "wscan", Area: "net", Icon: "wifi", Title: "Stop the Wi-Fi card from looking for other networks", Now: d.Now, To: "Always (or On Good RSSI)", Metric: "rspike", Risk: 1, Open: "devmgr", Sight: true,
			Why:  []string{spikes, "While connected, the card leaves the channel now and then to look for other networks, and everything waits until it's back. This setting blocks that."},
			Gain: Gain{Text: "Fewer spikes for one owner, no figure", Kind: "none"}, Danger: "Low. With several access points at home, the PC changes to a nearer one later.", Undo: "Set it back to " + model.FirstOf(d.Now, "Never") + ".", Steps: driver(d.Name, "Always"),
			Src: []Source{{"An Intel AX201 owner's tests", "https://community.intel.com/t5/Wireless/AX201-ping-spikes/m-p/1573530"}, {"Intel: what each setting does", "https://www.intel.com/content/www/us/en/support/articles/000005585/network-and-i-o/wireless-networking.html"}}})
	} else if d != nil && d.Raw != "" && d.Raw != "0" {
		ok("wscan", "Looking for other networks", "Held back while connected")
	}
	if d := f.nic("roam", "aggress"); d != nil && spiky && (strings.Contains(strings.ToLower(d.Now), "high") || strings.EqualFold(d.Now, "3. Medium") || strings.EqualFold(d.Now, "Medium")) {
		add(Item{ID: "wroam", Area: "net", Icon: "wifi", Title: "Make the Wi-Fi card less eager to switch", Now: d.Now, To: "Lowest", Metric: "rspike", Risk: 1, Open: "devmgr",
			Why:  []string{spikes, "This decides how soon the card starts to look for a better access point. With one router at home there's nothing better to find."},
			Gain: Gain{Text: "It didn't help everyone. Measure it", Kind: "none"}, Danger: "None on a PC that stays in one place. Intel recommends Medium for a laptop you carry around.", Undo: "Set it back to " + d.Now + ".", Steps: append(driver(d.Name, "Lowest"), "Come back here and press It's done."),
			Src: []Source{{"Intel on roaming aggressiveness", "https://intel.com/content/www/us/en/support/articles/000005546.html"}}})
	}

	// the router's side
	open := slices.Clip(append(g.steps(r, nil, "", "", ""), "Go to "+model.FirstOf(g.wifi, "the Wi-Fi settings")+"."))
	split := "If both bands share one name (Smart Connect), turn that off first. Channel and width can't be chosen with it on."
	back := "Choose the old value again on the same page. Write it down before you change it."
	air := f.Air
	mine := (*Net5)(nil)
	if air != nil {
		mine = air.Mine
	}
	if f.Band == "2.4" {
		add(Item{ID: "band", Area: "net", Icon: "radio", Title: "Move this PC to the 5 GHz Wi-Fi", Now: "2.4 GHz", To: "5 GHz", Metric: "router", Risk: 1, Sight: true,
			Why:  []string{"2.4 GHz is shared with the neighbours, Bluetooth and the smart home. 5 GHz has more room, and reaches less far."},
			Gain: Gain{Text: measureIt, Kind: "none"}, Danger: "None. If the PC is far from the router, 5 GHz may be weaker.", Undo: "Connect to the old network name again.",
			Steps: append(open, "If both bands share one name, turn that off (Smart Connect) or give 5 GHz its own name.", "Connect this PC to the 5 GHz name.")})
	} else if f.Band != "" {
		ok("band", "Wi-Fi band", "%s GHz", f.Band)
	}
	if mine != nil && mine.Freq < 5925 {
		load := air.load(mine.Mid, mine.Width)
		best, bl := air.quietest(mine)
		n := air.heard(mine.Mid, mine.Width)
		five := mine.Freq > 5000
		heard := fmt.Sprintf("Your Wi-Fi covers %s, and %s there too, as heard from this PC.", chans(mine.Mid, mine.Width), model.Plural(n, "other network is", "other networks are"))
		src := []Source{{"TP-Link: channels, widths and radar", "https://www.tp-link.com/us/support/faq/4309"}}
		switch {
		case load >= 1 && best != 0 && bl <= load/2:
			danger := "Low. Everyone's Wi-Fi drops for a few seconds. "
			if best >= 5250 && best < 5735 {
				danger += "These channels are shared with radar: the router listens for a minute or more before it uses them, and moves away by itself if it hears one. Not every device can use them."
			}
			first := best
			if five {
				first = best - mine.Width/2 + 10
			}
			steps := append(open, split, fmt.Sprintf("Set the channel of the %s network to %d. If your router doesn't offer it, take the nearest it has.", map[bool]string{true: "5 GHz", false: "2.4 GHz"}[five], chanOf(first)), "Come back here and press It's done.")
			add(Item{ID: "wchan", Area: "net", Icon: "router", Title: "Move your Wi-Fi to a quieter channel", Now: upper(chans(mine.Mid, mine.Width)), To: upper(chans(best, mine.Width)), Metric: "rspike", Risk: 1,
				Why:  []string{heard, fmt.Sprintf("On %s it hears %s.", chans(best, mine.Width), someNets(air.heard(best, mine.Width))), "Networks on the same channel wait for each other, so each one makes yours a little slower and less even."},
				Gain: Gain{Text: measureIt, Kind: "none"}, Danger: strings.TrimSpace(danger), Undo: "Set the channel back to Auto, or to what it was.", Steps: steps, Src: src})
		case mine.Width >= 80 && load >= 1:
			add(Item{ID: "wwidth", Area: "net", Icon: "router", Title: "Make your Wi-Fi channel narrower", Now: fmt.Sprintf("%d MHz", mine.Width), To: "40 MHz", Metric: "rspike", Risk: 1,
				Why:  []string{heard, "No other place is quieter. A narrower channel overlaps with fewer of them, so answers come more evenly."},
				Gain: Gain{Text: "Steadier, but the top speed halves", Kind: "none"}, Danger: "None, but downloads over Wi-Fi get slower if your line is faster than about 300 Mbps.", Undo: back,
				Steps: append(open, split, "Set the channel width of the 5 GHz network to 40 MHz.", "Come back here and press It's done."), Src: src})
		case !five && mine.Width > 20 && n > 0:
			add(Item{ID: "wwidth", Area: "net", Icon: "router", Title: "Make your 2.4 GHz channel narrower", Now: fmt.Sprintf("%d MHz", mine.Width), To: "20 MHz", Metric: "rspike", Risk: 1, Why: []string{heard, "At 40 MHz one network takes up most of the 2.4 GHz band."},
				Gain: Gain{Text: measureIt, Kind: "none"}, Danger: "None. The top speed on 2.4 GHz goes down.", Undo: back, Steps: append(open, split, "Set the channel width of the 2.4 GHz network to 20 MHz.", "Come back here and press It's done."), Src: src})
		case five && mine.Width < 80 && block5(mine.Freq) != 0 && air.load(block5(mine.Freq), 80) < .3 && !(f.LinkMax > 0 && f.LinkMax < 400e6):
			x := 80 / mine.Width
			add(Item{ID: "wwidth", Area: "net", Icon: "router", Title: "Make your Wi-Fi channel wider", Now: fmt.Sprintf("%d MHz", mine.Width), To: "80 MHz", Metric: "router", Risk: 1,
				Why:  []string{fmt.Sprintf("Hardly anyone else is on %s, so there's room to use all of it.", chans(block5(mine.Freq), 80))},
				Gain: Gain{Text: fmt.Sprintf("Up to %d times the link speed", x), Kind: "sure", Lo: 0, Hi: float64(x-1) * 100}, Danger: "Low. A wider channel is easier to disturb, and reaches a little less far.", Undo: back,
				Steps: append(open, split, "Set the channel width of the 5 GHz network to 80 MHz.", "Come back here and press It's done."), Src: src})
		default:
			ok("wchan", "Wi-Fi channel", "%s, and no other place is clearly quieter", upper(chans(mine.Mid, mine.Width)))
		}
	}
	if up := strings.ToUpper(r.Model); strings.Contains(up, "AX") || strings.Contains(up, "BE") {
		add(Item{ID: "ofdma", Area: "net", Icon: "router", Title: "Let the router answer several devices at once", Now: "Can't be seen from here", To: "OFDMA on", Metric: "router", Risk: 1, Blind: true,
			Why:  []string{"With OFDMA a Wi-Fi 6 router splits one turn between several devices, so they wait less for each other. TP-Link ships with it off.", "It only does something for devices that have Wi-Fi 6 themselves, and the more of them are busy, the more it helps."},
			Gain: Gain{Text: measureIt, Kind: "none"}, Danger: "Low. Some older devices have trouble connecting while it's on.", Undo: "Turn it off on the same page.", Steps: append(open, "Turn on OFDMA. If there's a choice, allow both directions.", "Check that older devices still connect. If one doesn't, turn it off again.", "Come back here and press It's done."),
			Src: []Source{{"TP-Link: Wi-Fi settings, OFDMA included", "https://www.tp-link.com/us/user-guides/archer-ax72_v1/chapter-6-wireless-settings"}}})
	}
	if g.fair != "" {
		add(Item{ID: "fair", Area: "net", Icon: "router", Title: "Keep slow devices from holding up the fast ones", Now: "Can't be seen from here", To: "Airtime Fairness on", Metric: "router", Risk: 1, Blind: true,
			Why:  []string{"An old or far-away device takes much longer to send the same thing, and the rest waits. This gives everyone the same time instead of the same amount."},
			Gain: Gain{Text: measureIt, Kind: "none"}, Danger: "Low. Old phones and smart plugs get slower, and a few may drop off. Turn it off if one does.", Undo: "Turn it off on the same page.",
			Steps: append(g.steps(r, nil, "", "", ""), "Go to "+g.fair+".", "Turn on Airtime Fairness and save.", "Come back here and press It's done."), Src: []Source{{"TP-Link's user guide for the Archer AX12", "https://www.tp-link.com/uk/document/53776/"}}})
	}
}

// ---- what's on the air ----

// blocks80 are the 80 MHz wide places in the 5 GHz band, by their middle. The
// last one isn't allowed everywhere, so it only counts where someone uses it.
var blocks80 = []int{5210, 5290, 5530, 5610, 5690, 5775}

func block5(freq int) int {
	for _, b := range blocks80 {
		if freq > b-40 && freq < b+40 {
			return b
		}
	}
	return 0
}

func chanOf(freq int) int {
	switch {
	case freq == 2484:
		return 14
	case freq < 3000:
		return (freq - 2407) / 5
	case freq >= 5925:
		return (freq - 5950) / 5
	}
	return (freq - 5000) / 5
}

func chans(mid, width int) string {
	if width <= 20 || mid < 3000 {
		return fmt.Sprintf("channel %d", chanOf(mid))
	}
	return fmt.Sprintf("channels %d to %d", chanOf(mid-width/2+10), chanOf(mid+width/2-10))
}

func upper(s string) string { return strings.ToUpper(s[:1]) + s[1:] }

func someNets(n int) string {
	if n == 0 {
		return "none"
	}
	return model.Plural(n, "network", "networks")
}

func (n *Net5) over(mid, width int) bool {
	return math.Abs(float64(n.Mid-mid))*2 < float64(n.Width+width)-1
}

// load says how much others are in the way: a loud one counts for one, a
// barely audible one for almost nothing.
func (a *Air) load(mid, width int) (sum float64) {
	for i := range a.Others {
		if a.Others[i].over(mid, width) {
			sum += math.Max(0, math.Min(1, float64(a.Others[i].Signal+90)/30))
		}
	}
	return
}

func (a *Air) heard(mid, width int) (n int) {
	for i := range a.Others {
		if a.Others[i].over(mid, width) {
			n++
		}
	}
	return
}

// quietest is the best other place for a network this wide. One that has to
// watch for radar must be clearly better than one that doesn't.
func (a *Air) quietest(m *Net5) (best int, load float64) {
	var l []int
	if m.Freq < 3000 {
		l = []int{2412, 2437, 2462}
	} else {
		for _, b := range blocks80 {
			if b == 5775 {
				used := m.Freq > 5735
				for _, o := range a.Others {
					used = used || o.Freq > 5735 && o.Freq < 5900
				}
				if !used {
					continue
				}
			}
			for at := b - 40 + min(m.Width, 80)/2; at < b+40; at += min(m.Width, 80) {
				l = append(l, at)
			}
		}
	}
	score := math.Inf(1)
	for _, c := range l {
		if m.Width <= 80 && math.Abs(float64(c-m.Mid)) < float64(m.Width)/2 {
			continue
		}
		v := a.load(c, min(m.Width, 80))
		s := v
		if c > 5250 && c < 5735 {
			s += .3
		}
		if s < score {
			best, load, score = c, v, s
		}
	}
	return
}

// ---- how each part is set now, in one line ----

func (t *Tuner) parts() []Part {
	f := t.facts
	if f == nil {
		return []Part{}
	}
	var gpu, board, disk, nic, win []string
	put := func(l *[]string, yes bool, format string, a ...any) {
		if yes {
			*l = append(*l, fmt.Sprintf(format, a...))
		}
	}
	put(&gpu, f.GPU != "", "%s", strings.TrimPrefix(f.GPU, "NVIDIA GeForce "))
	put(&gpu, f.WattNow > 0, "%d W limit", f.WattNow)
	put(&gpu, f.WattMax > f.WattStd && f.WattStd > 0, "%d W at most", f.WattMax)
	put(&gpu, f.OffsetOK && f.Offset != 0, "%+d MHz on the clock", f.Offset)
	put(&gpu, f.Lanes > 0, "%d lanes", f.Lanes)
	cpu, _, _ := strings.Cut(strings.TrimPrefix(f.CPU, "AMD "), " Processor")
	put(&board, cpu != "", "%s", cpu)
	put(&board, f.RAMNow > 0, "%s memory at %d MT/s", model.FirstOf(f.RAMType, "the"), f.RAMNow)
	put(&board, f.Bar > 0, "Resizable BAR %s", map[bool]string{true: "on", false: "off"}[f.Bar > 256])
	for _, d := range f.SSDs {
		put(&disk, d.Gen > 0, "%s on %s", d.Name, pcie(d.Gen, d.Lanes))
	}
	if f.Wifi {
		put(&nic, true, "Wi-Fi, %s", fmtLink(f.Link))
		put(&nic, f.Band != "", "%s GHz", f.Band)
	} else {
		put(&nic, f.Link > 0, "Cable, %s", fmtLink(f.Link))
	}
	put(&nic, f.Adapter != "", "%s", f.Adapter)
	put(&win, f.Plan != "", "%s power plan", f.Plan)
	for i, s := range f.Screens {
		put(&win, i < 2 && s.Hz > 0, "%s at %d Hz", model.FirstOf(s.Name, "screen"), s.Hz)
	}
	router := []string{t.routerInfo().Name()}
	air := ""
	if f.Wifi {
		switch {
		case !t.st.Air:
			air = "ask"
		case f.Air != nil && f.Air.Denied:
			air = "denied"
		case f.Air != nil && f.Air.Mine != nil:
			router = append(router, chans(f.Air.Mine.Mid, f.Air.Mine.Width), fmt.Sprintf("%d MHz wide", f.Air.Mine.Width), model.Plural(len(f.Air.Others), "other network", "other networks")+" in reach")
		}
	}
	say := func(l []string) string { return strings.Join(l, ", ") }
	return []Part{{"gpu", "Graphics card", "gpu", say(gpu), ""}, {"board", "Motherboard and processor", "board", say(board), ""}, {"disk", "SSD", "disk", say(disk), ""},
		{"router", "Router", "router", say(router), air}, {"nic", "Network card", "jack", say(nic), ""}, {"win", "Windows and screen", "win", say(win), ""}}
}

// ---- reading what an access point says about itself ----

// widthOf reads the channel width out of the facts every network sends along.
func widthOf(freq int, ie []byte) (mid, width int) {
	mid, width = freq, 20
	for len(ie) >= 2 && len(ie) >= 2+int(ie[1]) {
		id, b := ie[0], ie[2:2+int(ie[1])]
		ie = ie[2+int(ie[1]):]
		switch {
		case id == 61 && len(b) >= 2 && width < 80: // HT operation
			switch b[1] & 3 {
			case 1:
				mid, width = freq+10, 40
			case 3:
				mid, width = freq-10, 40
			}
		case id == 192 && len(b) >= 3 && b[0] >= 1 && freq > 5000 && freq < 5925 && b[1] > 0: // VHT operation
			s0, s1 := int(b[1]), int(b[2])
			mid, width = 5000+s0*5, 80
			if d := s1 - s0; b[0] == 2 || b[0] == 1 && s1 > 0 && (d == 8 || d == -8) {
				width = 160
				if b[0] == 1 {
					mid = 5000 + s1*5
				}
			}
		}
	}
	return
}

// sameBox recognises the other names one router sends out, such as its guest
// network. Their addresses differ only in the first or the last byte.
func sameBox(a, b [6]byte) bool {
	return a[1] == b[1] && a[2] == b[2] && a[3] == b[3] && a[4] == b[4] && (a[0]|2 == b[0]|2 || a[5] == b[5])
}
