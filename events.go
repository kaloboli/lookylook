package main

import (
	"fmt"
	"regexp"
	"strings"
	"sync"
)

// The Windows log is thousands of lines a week and almost all of it is routine.
// Every entry is grouped with its twins, given a plain title, and ranked.

type evWord struct {
	prov  string // lower case
	id    int    // 0 = any
	rank  int    // 0 noise, 1 info, 2 worth a look, 3 important
	cat   string
	title string
	plain string
}

var evWords = []evWord{
	// Crashes and power
	{"microsoft-windows-kernel-power", 41, 3, "power", "PC restarted without shutting down", "Power was lost, it froze and was reset, or it crashed. If it repeats, suspect the power supply, overheating or an unstable overclock."},
	{"microsoft-windows-kernel-power", 42, 1, "power", "PC went to sleep", ""},
	{"microsoft-windows-kernel-power", 107, 1, "power", "PC woke up", ""},
	{"microsoft-windows-kernel-power", 137, 1, "power", "Firmware changed the clock while asleep", "Harmless."},
	{"eventlog", 6008, 3, "power", "Last shutdown was unexpected", "The PC went off without closing Windows first."},
	{"eventlog", 6005, 0, "power", "Windows started", ""},
	{"eventlog", 6006, 0, "power", "Windows shut down", ""},
	{"eventlog", 6013, 0, "power", "Uptime report", ""},
	{"user32", 1074, 1, "power", "A program or person restarted the PC", "The message says who asked and why."},
	{"microsoft-windows-wer-systemerrorreporting", 1001, 3, "power", "Blue screen", "Windows crashed and restarted. The code in the message identifies the kind of crash."},
	{"bugcheck", 1001, 3, "power", "Blue screen", "Windows crashed and restarted. The code in the message identifies the kind of crash."},

	// Hardware
	{"microsoft-windows-whea-logger", 0, 3, "hardware", "Hardware error", "The processor, memory or a slot reported a fault. Undo overclocks and EXPO/XMP first, then test memory."},
	{"display", 4101, 3, "hardware", "Graphics driver crashed and recovered", "The screen may have gone black for a moment. Update or roll back the graphics driver."},
	{"nvlddmkm", 0, 2, "hardware", "NVIDIA driver reported a problem", "Now and then is normal. Many in a row means a bad driver, an unstable overclock or a failing card."},
	{"disk", 7, 3, "hardware", "Drive has a bad block", "Part of a drive can't be read. Back it up now."},
	{"disk", 11, 3, "hardware", "Drive controller error", "Often a cable or a failing drive. Back it up."},
	{"disk", 51, 2, "hardware", "Drive error while swapping memory", "Check the drive's health."},
	{"disk", 153, 2, "hardware", "Drive had to retry", "One is nothing. Many means the drive or cable is failing."},
	{"storahci", 129, 3, "hardware", "Drive stopped answering and was reset", "This freezes the PC for seconds. Check cable, firmware and health."},
	{"stornvme", 129, 3, "hardware", "SSD stopped answering and was reset", "This freezes the PC for seconds. Check firmware and health."},
	{"stornvme", 11, 3, "hardware", "SSD controller error", "Check firmware and health, and back it up."},
	{"ntfs", 55, 3, "hardware", "Disk structure is damaged", "Run a disk check (chkdsk) and back up."},
	{"microsoft-windows-ntfs", 0, 1, "hardware", "Disk housekeeping", ""},
	{"volmgr", 161, 2, "hardware", "Crash report could not be saved", "It crashed, but the details were lost."},
	{"microsoft-windows-kernel-processor-power", 37, 2, "hardware", "Processor held back by the motherboard", "Firmware limited its speed. Normal on laptops, worth a look on a desktop."},
	{"microsoft-windows-kernel-processor-power", 0, 0, "hardware", "Processor power report", ""},
	{"microsoft-windows-kernel-pnp", 219, 1, "hardware", "A device's driver failed to load", "Usually a device that was unplugged or slow to start."},
	{"microsoft-windows-kernel-pnp", 0, 1, "hardware", "Device plugged in or changed", ""},
	{"microsoft-windows-driverframeworks-usermode", 0, 1, "hardware", "Device driver restarted", ""},
	{"bthusb", 0, 1, "hardware", "Bluetooth hiccup", "Harmless unless Bluetooth is dropping out."},
	{"acpi", 0, 1, "hardware", "Motherboard firmware complaint", "Common and nearly always harmless. A BIOS update may clear it."},

	// Programs
	{"application error", 1000, 2, "programs", "A program crashed", "The message names the program and the part that failed."},
	{"application hang", 1002, 2, "programs", "A program stopped responding", "It was stuck long enough for Windows to close it."},
	{".net runtime", 1026, 2, "programs", "A .NET program crashed", ""},
	{".net runtime", 0, 1, "programs", "Message from a .NET program", ""},
	{"windows error reporting", 1001, 0, "programs", "Crash report filed", "Paperwork for a crash listed separately."},
	{"sidebyside", 0, 0, "programs", "A program is missing a component", "Harmless if everything you use still works."},
	{"msiinstaller", 0, 1, "programs", "Software installed, updated or removed", ""},
	{"microsoft-windows-restartmanager", 0, 0, "programs", "Installer closed some programs", ""},
	{"microsoft-windows-user profiles service", 0, 0, "programs", "User profile housekeeping", ""},

	// Services
	{"service control manager", 7045, 2, "services", "New service installed", "Something added a background service. Fine if you just installed software."},
	{"service control manager", 7000, 1, "services", "A service failed to start", "Often left over from something you removed."},
	{"service control manager", 7001, 1, "services", "A service failed because another one did", ""},
	{"service control manager", 7009, 1, "services", "A service was slow to start", "Common right after starting the PC."},
	{"service control manager", 7011, 1, "services", "A service was slow to answer", "If it lines up with freezes, that service is a suspect."},
	{"service control manager", 7023, 1, "services", "A service stopped with an error", ""},
	{"service control manager", 7024, 1, "services", "A service stopped with an error", ""},
	{"service control manager", 7031, 2, "services", "A service crashed and was restarted", ""},
	{"service control manager", 7034, 2, "services", "A service crashed", ""},
	{"service control manager", 7040, 0, "services", "A service's start setting changed", "Windows Update does this constantly."},
	{"service control manager", 7036, 0, "services", "A service started or stopped", ""},
	{"service control manager", 0, 0, "services", "Service activity", ""},

	// Security
	{"microsoft-windows-eventlog", 1102, 3, "security", "Security log was cleared", "Windows never does this by itself."},
	{"microsoft-windows-eventlog", 104, 3, "security", "A log was cleared", "Windows never does this by itself."},
	{"microsoft-windows-windows defender", 1116, 3, "security", "Defender found malware", ""},
	{"microsoft-windows-windows defender", 1117, 2, "security", "Defender dealt with malware", ""},
	{"microsoft-windows-windows defender", 5001, 3, "security", "Defender protection turned off", ""},
	{"microsoft-windows-windows defender", 1000, 1, "security", "Defender scan started", "Scans can cause stutter."},
	{"microsoft-windows-windows defender", 1001, 1, "security", "Defender scan finished", ""},
	{"microsoft-windows-windows defender", 1002, 1, "security", "Defender scan was stopped early", ""},
	{"microsoft-windows-windows defender", 5007, 1, "security", "Defender settings changed", "Windows does this itself with updates."},
	{"microsoft-windows-windows defender", 2000, 0, "security", "Defender updated its definitions", ""},
	{"microsoft-windows-windows defender", 2001, 1, "security", "Defender failed to update", "It retries by itself."},
	{"microsoft-windows-windows defender", 0, 0, "security", "Defender activity", ""},
	{"microsoft-windows-security-auditing", 4625, 2, "security", "Failed sign-in", "A wrong password, by you or a device with an old one saved."},
	{"microsoft-windows-security-auditing", 4720, 3, "security", "New Windows account created", ""},
	{"microsoft-windows-security-auditing", 4732, 2, "security", "Account added to a group", "Worth a look if the group is Administrators."},
	{"microsoft-windows-security-auditing", 0, 0, "security", "Security record", ""},

	// Updates
	{"microsoft-windows-windowsupdateclient", 19, 1, "updates", "Update installed", ""},
	{"microsoft-windows-windowsupdateclient", 20, 2, "updates", "Update failed to install", "Windows will try again. If the same one keeps failing, look up its KB number."},
	{"microsoft-windows-windowsupdateclient", 43, 1, "updates", "Update started installing", "Installing can cause stutter."},
	{"microsoft-windows-windowsupdateclient", 44, 1, "updates", "Update started downloading", "Can raise your ping."},
	{"microsoft-windows-windowsupdateclient", 0, 0, "updates", "Update activity", ""},

	// Network
	{"microsoft-windows-dns-client", 1014, 1, "network", "A website name could not be looked up", "Your DNS server didn't answer in time. Many in a row means a flaky connection."},
	{"microsoft-windows-wlan-autoconfig", 0, 1, "network", "Wi-Fi activity", ""},
	{"e2fexpress", 27, 2, "network", "Network cable link dropped", "Check the cable and port."},
	{"tcpip", 4199, 2, "network", "Another device has your IP address", "Restart the router."},
	{"tcpip", 0, 1, "network", "Network system message", ""},
	{"microsoft-windows-time-service", 0, 0, "network", "Clock sync", ""},
	{"microsoft-windows-dhcp-client", 0, 0, "network", "Address renewed", ""},
	{"netwtw10", 0, 1, "network", "Intel Wi-Fi driver message", ""},
	{"netwtw14", 0, 1, "network", "Intel Wi-Fi driver message", ""},

	// Known noise
	{"microsoft-windows-distributedcom", 0, 0, "noise", "Permission mismatch inside Windows", "Microsoft says to ignore it."},
	{"distributedcom", 0, 0, "noise", "Permission mismatch inside Windows", "Microsoft says to ignore it."},
	{"microsoft-windows-security-spp", 0, 0, "noise", "Licence check", ""},
	{"microsoft-windows-perflib", 0, 0, "noise", "A performance counter is missing", ""},
	{"microsoft-windows-kernel-general", 0, 0, "noise", "Registry housekeeping", ""},
	{"microsoft-windows-kernel-boot", 0, 0, "noise", "Startup details", ""},
	{"esent", 0, 0, "noise", "Internal database housekeeping", ""},
	{"microsoft-windows-esent", 0, 0, "noise", "Internal database housekeeping", ""},
	{"microsoft-windows-search", 0, 0, "noise", "Search index housekeeping", ""},
	{"vss", 0, 0, "noise", "Snapshot service", ""},
	{"microsoft-windows-taskscheduler", 0, 0, "noise", "Scheduled task activity", ""},
	{"microsoft-windows-grouppolicy", 0, 0, "noise", "Policy refresh", ""},
	{"microsoft-windows-winlogon", 0, 0, "noise", "Sign-in housekeeping", ""},
	{"microsoft-windows-wmi", 0, 0, "noise", "Internal query failed", "Leftover from a program. Harmless."},
	{"microsoft-windows-tpm-wmi", 0, 0, "noise", "Security chip housekeeping", ""},
	{"microsoft-windows-filtermanager", 0, 0, "noise", "Disk filter loaded", ""},
	{"microsoft-windows-hal", 0, 0, "noise", "Hardware layer message", ""},
	{"edgeupdate", 0, 0, "noise", "Edge updater", ""},
	{"gupdate", 0, 0, "noise", "Google updater", ""},
}

var evIndex = func() map[string]*evWord {
	m := map[string]*evWord{}
	for i := range evWords {
		w := &evWords[i]
		m[fmt.Sprintf("%s|%d", w.prov, w.id)] = w
	}
	return m
}()

func explain(e *RawEvent) evWord {
	p := strings.ToLower(e.Prov)
	if w := evIndex[fmt.Sprintf("%s|%d", p, e.ID)]; w != nil {
		return *w
	}
	if w := evIndex[p+"|0"]; w != nil {
		return *w
	}
	w := evWord{cat: "programs", title: "Message from " + cleanProv(e.Prov), rank: 1}
	if e.Level >= 4 || e.Level == 0 {
		w.rank = 0
	}
	if e.Level == 1 {
		w.rank = 2
	}
	return w
}

func cleanProv(p string) string {
	return strings.ReplaceAll(strings.TrimPrefix(p, "Microsoft-Windows-"), "-", " ")
}

var reExe = regexp.MustCompile(`(?i)([\w .+\-]+\.(exe|dll))`)

type EventLog struct {
	mu     sync.Mutex
	groups map[string]*EventGroup
	recent []RawEvent
	total  int
}

func NewEventLog() *EventLog { return &EventLog{groups: map[string]*EventGroup{}} }

func (l *EventLog) Add(e *RawEvent) *EventGroup {
	l.mu.Lock()
	defer l.mu.Unlock()
	w := explain(e)
	key := fmt.Sprintf("%s:%d", e.Prov, e.ID)
	title := w.title
	low := strings.ToLower(e.Prov)
	// Crashes are only useful per program, so split those.
	if low == "application error" || low == "application hang" || low == ".net runtime" {
		who := firstNonEmpty(e.Data["AppName"], e.Data["param1"], e.Data["#0"])
		if who == "" {
			if m := reExe.FindString(e.Msg); m != "" {
				who = m
			}
		}
		if who = strings.TrimSpace(who); who != "" && len(who) < 60 {
			key += ":" + strings.ToLower(who)
			title = who + " crashed"
			if low == "application hang" {
				title = who + " stopped responding"
			}
		}
	}
	if low == "service control manager" && e.ID != 7036 && e.ID != 7040 {
		if s := firstNonEmpty(e.Data["ServiceName"], e.Data["param1"]); s != "" && len(s) < 80 && !strings.HasPrefix(s, "%") && (e.ID == 7031 || e.ID == 7034 || e.ID == 7045 || e.ID == 7000 || e.ID == 7023) {
			key += ":" + strings.ToLower(s)
			title += ": " + s
		}
	}
	g := l.groups[key]
	if g == nil {
		g = &EventGroup{Key: key, Prov: e.Prov, EID: e.ID, Chan: e.Chan, Title: title, Plain: w.plain, Cat: w.cat, Rank: w.rank, First: e.T, Last: e.T, Level: e.Level}
		l.groups[key] = g
	}
	g.Count++
	l.total++
	if e.T >= g.Last {
		g.Last = e.T
		g.Sample = short(e.Msg, 700)
	}
	if e.T < g.First {
		g.First = e.T
	}
	g.Times = append(g.Times, e.T)
	if len(g.Times) > 400 {
		g.Times = g.Times[len(g.Times)-400:]
	}
	l.recent = append(l.recent, *e)
	if len(l.recent) > 2000 {
		l.recent = append(l.recent[:0], l.recent[len(l.recent)-1500:]...)
	}
	c := *g
	return &c
}

func firstNonEmpty(v ...string) string {
	for _, s := range v {
		if strings.TrimSpace(s) != "" {
			return s
		}
	}
	return ""
}

func (l *EventLog) Between(t0, t1 int64) []RawEvent {
	l.mu.Lock()
	defer l.mu.Unlock()
	var out []RawEvent
	for i := len(l.recent) - 1; i >= 0; i-- {
		if e := l.recent[i]; e.T >= t0 && e.T <= t1 {
			out = append(out, e)
		}
	}
	return out
}

func (l *EventLog) Groups() ([]*EventGroup, int) {
	l.mu.Lock()
	defer l.mu.Unlock()
	out := make([]*EventGroup, 0, len(l.groups))
	for _, g := range l.groups {
		c := *g
		c.Times = append([]int64(nil), g.Times...)
		out = append(out, &c)
	}
	return out, l.total
}
