package flags

import (
	"fmt"
	"math"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"lookylook/internal/model"
)

// Flags are changes from this PC's own normal that a careful person would want
// to hear about. Each one says why it stands out, what the innocent explanation
// is, and what to do next. Nothing is ever stopped or blocked.

type Baseline struct {
	Born   int64             `json:"born"`
	Autos  map[string]string `json:"autos"` // startup entry -> command
	Listen map[string]bool   `json:"listen"`
	Net    map[string]string `json:"net"` // proxy, dns, hosts
	Ready  bool              `json:"ready"`
}

type ProcStart struct {
	T              int64
	PID, PPID      uint32
	Exe, Path, Cmd string
	ParentExe      string
	App            string
	Signed         int
	Signer         string
}

type Auto struct {
	Key, Where, Name, Cmd, Path string
	Signed                      int
	Signer                      string
}

type Flagger struct {
	mu    sync.Mutex
	flags map[string]*model.Flag
	Base  Baseline
	emit  func(*model.Flag)
	save  func([]*model.Flag, Baseline)
	up    map[string]*upload
	fails []int64
	dirty bool
}

type upload struct {
	win   [10]float64 // bytes out per minute
	min   int64
	best  float64 // most ever sent in ten minutes while nothing looked odd
	calls int
}

func NewFlagger() *Flagger {
	return &Flagger{flags: map[string]*model.Flag{}, up: map[string]*upload{},
		Base: Baseline{Autos: map[string]string{}, Listen: map[string]bool{}, Net: map[string]string{}}}
}

// Open puts back what was found before, and tells the Flagger whom to tell about
// a flag and how to keep them all.
func (f *Flagger) Open(list []*model.Flag, b Baseline, tell func(*model.Flag), save func([]*model.Flag, Baseline)) {
	for _, x := range list {
		f.flags[x.ID] = x
	}
	if b.Autos != nil && b.Listen != nil && b.Net != nil {
		f.Base = b
	}
	f.emit, f.save = tell, save
}

// Close keeps everything a last time.
func (f *Flagger) Close() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.save(f.listLocked(), f.Base)
}

func (f *Flagger) add(fl model.Flag) {
	fl.ID = model.HashID(fl.Rule + "|" + fl.App + "|" + fl.Detail)
	if x := f.flags[fl.ID]; x != nil {
		if x.Mark < 0 && !x.Known {
			if p := Print(x.File); p == "" || x.Print == "" || p == x.Print {
				return // a false alarm stays quiet while it's about the same file
			}
			x.Mark, x.Print, x.Arch = 0, "", max(x.Arch, 1)
		}
		if x.Arch > 0 && !x.Known && fl.T > x.Arch { // archived, and now it happened again
			x.Arch, x.T, x.Sev = 0, fl.T, max(x.Sev, fl.Sev)
			f.dirty = true
			if f.emit != nil {
				c := *x
				f.emit(&c)
			}
		}
		return
	}
	c := fl
	f.flags[c.ID] = &c
	f.dirty = true
	if f.emit != nil {
		f.emit(&c)
	}
}

var systemHomes = map[string][]string{
	"svchost.exe": {"system32", "syswow64"}, "lsass.exe": {"system32"}, "csrss.exe": {"system32"}, "services.exe": {"system32"},
	"winlogon.exe": {"system32"}, "smss.exe": {"system32"}, "wininit.exe": {"system32"}, "dwm.exe": {"system32"}, "spoolsv.exe": {"system32"},
	"taskhostw.exe": {"system32"}, "conhost.exe": {"system32"}, "runtimebroker.exe": {"system32"}, "fontdrvhost.exe": {"system32"},
	"sihost.exe": {"system32"}, "ctfmon.exe": {"system32"}, "dllhost.exe": {"system32", "syswow64"}, "explorer.exe": {"", "syswow64"},
}

func LooseFolder(p string) string {
	l := strings.ToLower(p)
	switch {
	case strings.Contains(l, `\appdata\local\temp\`), strings.Contains(l, `\windows\temp\`):
		return "a temporary folder"
	case strings.Contains(l, `\downloads\`):
		return "your Downloads folder"
	case strings.Contains(l, `\users\public\`):
		return "the shared Public folder"
	case strings.Contains(l, `\$recycle.bin\`):
		return "the Recycle Bin"
	}
	return ""
}

var (
	reEnc     = regexp.MustCompile(`(?i)\s[-/]e(nc|ncodedcommand|c)?\s+[A-Za-z0-9+/=]{40,}`)
	reFetch   = regexp.MustCompile(`(?i)(downloadstring|downloadfile|invoke-webrequest|\biwr\b|\birm\b|net\.webclient|start-bitstransfer).*(\biex\b|invoke-expression|start-process|\|\s*iex)|(\biex\b|invoke-expression).*(downloadstring|\biwr\b|\birm\b|net\.webclient)`)
	reHidden  = regexp.MustCompile(`(?i)-w(indowstyle)?\s+h(idden)?`)
	docParent = map[string]string{"winword.exe": "Word", "excel.exe": "Excel", "powerpnt.exe": "PowerPoint", "outlook.exe": "Outlook",
		"acrord32.exe": "Adobe Reader", "acrobat.exe": "Acrobat", "onenote.exe": "OneNote"}
	ScriptHost = map[string]bool{"powershell.exe": true, "pwsh.exe": true, "cmd.exe": true, "wscript.exe": true, "cscript.exe": true,
		"mshta.exe": true, "regsvr32.exe": true, "rundll32.exe": true, "certutil.exe": true, "bitsadmin.exe": true}
)

func WinBase(p string) string {
	p = strings.ReplaceAll(p, `\`, "/")
	return filepath.Base(p)
}

func winDir(p string) string {
	i := strings.LastIndexAny(p, `\/`)
	if i < 0 {
		return ""
	}
	return p[:i]
}

// Started looks at a program that just launched.
func (f *Flagger) Started(p ProcStart) {
	f.mu.Lock()
	defer f.mu.Unlock()
	exe, path := strings.ToLower(p.Exe), strings.ToLower(p.Path)

	if homes, ok := systemHomes[exe]; ok && path != "" && !strings.Contains(path, `\winsxs\`) {
		good := false
		dir := strings.ToLower(winDir(p.Path))
		for _, h := range homes {
			want := `\windows`
			if h != "" {
				want += `\` + h
			}
			good = good || (len(dir) > 2 && dir[2:] == want)
		}
		if !good {
			f.add(model.Flag{T: p.T, Sev: 3, Rule: "impostor", App: p.App, Title: p.Exe + " is running from the wrong place",
				Why:    "That name belongs to a core part of Windows, which only ever runs from the Windows folder. Malware borrows these names to blend in.",
				Benign: "Rare. Some developer tools ship copies.",
				Next:   "Run a full Defender scan and look the file up before trusting it.", Detail: p.Path, File: p.Path})
		}
	}

	cmd := p.Cmd
	if ScriptHost[exe] && cmd != "" {
		if doc, ok := docParent[strings.ToLower(p.ParentExe)]; ok {
			f.add(model.Flag{T: p.T, Sev: 3, Rule: "docscript", App: p.App, Title: doc + " started a command line",
				Why:    "Documents have no reason to run commands. It is how booby-trapped attachments start.",
				Benign: "A company add-in or macro you use on purpose.",
				Next:   "Close the document, and scan it before opening it again.", Detail: model.Short(cmd, 300)})
		}
		switch {
		case (exe == "powershell.exe" || exe == "pwsh.exe") && reEnc.MatchString(cmd):
			sev := 2
			if LooseFolder(p.ParentExe) != "" || reHidden.MatchString(cmd) {
				sev = 3
			}
			f.add(model.Flag{T: p.T, Sev: sev, Rule: "encoded", App: p.App, Title: "A scrambled PowerShell command ran",
				Why:    "The command was encoded so it can't be read at a glance. Attack tools do this to hide what they run.",
				Benign: "Installers, device managers and some game launchers also do it.",
				Next:   "It was started by " + orUnknown(p.ParentExe) + ". If you know that program, you're fine.", Detail: model.Short(cmd, 300)})
		case reFetch.MatchString(cmd),
			exe == "mshta.exe" && strings.Contains(strings.ToLower(cmd), "http"),
			exe == "regsvr32.exe" && strings.Contains(strings.ToLower(cmd), "/i:http"),
			exe == "certutil.exe" && strings.Contains(strings.ToLower(cmd), "urlcache"):
			f.add(model.Flag{T: p.T, Sev: 3, Rule: "fetchrun", App: p.App, Title: "A script downloaded something and ran it",
				Why:    "One command fetched code from the internet and ran it straight away, with nothing saved for antivirus to check first.",
				Benign: "Developer tools such as Scoop, Chocolatey and Rust install this way. Fine if you just ran one.",
				Next:   "If you didn't start this yourself, disconnect and run a full Defender scan.", Detail: model.Short(cmd, 300)})
		}
	}

	if where := LooseFolder(p.Path); where != "" && (p.Signed == 2 || p.Signed == 3) && !Own(p.Path) {
		f.add(model.Flag{T: p.T, Sev: 2, Rule: "loose", App: p.App, Title: p.Exe + " is unsigned and ran from " + where,
			Why:    "No publisher stands behind this file, and that folder is where unwanted downloads end up.",
			Benign: "Small free tools and installers often look like this.",
			Next:   "If you didn't open it, delete it and scan the PC.", Detail: p.Path, File: p.Path})
	}
	if p.Signed == 3 {
		f.add(model.Flag{T: p.T, Sev: 3, Rule: "tampered", App: p.App, Title: p.Exe + " was changed after its maker signed it",
			Why:    "The file's signature no longer matches its contents, so something altered it.",
			Benign: "Game mods and cracks do this. So does a damaged download.",
			Next:   "Reinstall the program from its official source.", Detail: p.Path, File: p.Path})
	}
}

func orUnknown(s string) string {
	if s == "" {
		return "a program that has already closed"
	}
	return s
}

// Online is called the first time a program ever uses the internet.
func (f *Flagger) Online(t int64, a *model.AppInfo, host string) {
	if a == nil || a.Signed != 2 || a.Path == "" || Own(a.Path) {
		return
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	sev := 1
	where := LooseFolder(a.Path)
	if where != "" {
		sev = 2
	}
	l := strings.ToLower(a.Path)
	if sev == 1 && !f.Base.Ready && (strings.Contains(l, `\program files`) || strings.Contains(l, `\games\`) || strings.Contains(l, `\steamapps\`)) {
		return // already here before the recorder was; not news
	}
	why := "It has no publisher signature, and this is the first time it has used your connection."
	if where != "" {
		why = "It has no publisher signature, it runs from " + where + ", and it just used your connection for the first time."
	}
	d := a.Path
	if host != "" {
		d += "\nFirst contact: " + host
	}
	f.add(model.Flag{T: t, Sev: sev, Rule: "online", App: a.ID, Title: a.Name + " went online for the first time", Why: why,
		Benign: "Indie games, mods and your own tools are often unsigned.",
		Next:   "Check you recognise the program and who it is talking to.", Detail: d, File: a.Path})
}

func (f *Flagger) Listening(t int64, a *model.AppInfo, port uint16, proto string) {
	if a == nil || a.Kind != "app" {
		return
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	k := a.ID + "|" + proto
	if f.Base.Listen[k] {
		return
	}
	f.Base.Listen[k] = true
	f.dirty = true
	if !f.Base.Ready {
		return
	}
	sev := 1
	if a.Signed == 2 {
		sev = 2
	}
	f.add(model.Flag{T: t, Sev: sev, Rule: "listen", App: a.ID, Title: a.Name + " now accepts connections from your network",
		Why:    fmt.Sprintf("It opened %s port %d to other devices, which it hadn't done before.", proto, port),
		Benign: "Games, casting apps, and developer tools do this.",
		Next:   "Fine if you use it for multiplayer or sharing. Otherwise look at its settings.", Detail: a.Path, File: a.Path})
}

// Autos compares everything that starts with Windows against last time.
func (f *Flagger) Autos(t int64, list []Auto) {
	f.mu.Lock()
	defer f.mu.Unlock()
	first := len(f.Base.Autos) == 0
	now := map[string]string{}
	for _, a := range list {
		now[a.Key] = a.Cmd
		old, had := f.Base.Autos[a.Key]
		loose := LooseFolder(a.Path)
		script := false
		if b := strings.ToLower(WinBase(a.Path)); ScriptHost[b] {
			lc := strings.ToLower(a.Cmd)
			script = reEnc.MatchString(a.Cmd) || reFetch.MatchString(a.Cmd) || strings.Contains(lc, "http") || strings.Contains(lc, `\temp\`)
		}
		bad := loose != "" || script
		if first && !bad {
			continue
		}
		if had && old == a.Cmd {
			continue
		}
		sev, title := 1, a.Name+" now starts with Windows"
		why := "It added itself to " + a.Where + "."
		if had {
			title = a.Name + " changed what it starts with Windows"
			why = "The entry in " + a.Where + " used to run something else."
		}
		if first {
			title = a.Name + " starts with Windows from an odd place"
			why = "It is listed in " + a.Where + "."
		}
		if a.Signed == 2 {
			sev = 2
			why += " It has no publisher signature."
		} else if a.Signer != "" {
			why += " Signed by " + a.Signer + "."
		}
		if bad {
			sev = 3
			if loose != "" {
				why += " It runs from " + loose + ", which real programs avoid."
			} else {
				why += " It runs a script that hides itself or fetches code from the internet."
			}
		}
		d := a.Cmd
		if had {
			d += "\nBefore: " + old
		}
		f.add(model.Flag{T: t, Sev: sev, Rule: "autostart", Title: title, Why: why,
			Benign: "Normal just after you install or update something.",
			Next:   "Didn't install anything? Turn it off in Task Manager, Startup apps, then look it up.", Detail: d})
	}
	f.Base.Autos = now
	f.dirty = true
}

// NetConfig watches the settings that can silently redirect traffic.
func (f *Flagger) NetConfig(t int64, key, val string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	old, had := f.Base.Net[key]
	if had && old == val {
		return
	}
	f.Base.Net[key] = val
	f.dirty = true
	if !had && !(key == "proxy" && val != "") {
		return
	}
	name := map[string]string{"proxy": "Your internet traffic is going through a proxy", "hosts": "The hosts file changed", "dns": "Your DNS servers changed"}[key]
	why := map[string]string{
		"proxy": "Everything your browser loads can be read or changed by whoever runs that proxy.",
		"hosts": "This file overrides where websites point. Changing it can send you to a fake copy.",
		"dns":   "DNS decides which address a website name leads to.",
	}[key]
	benign := map[string]string{
		"proxy": "VPNs, ad blockers and work laptops set one.",
		"hosts": "Ad blockers, Docker and developer tools edit it.",
		"dns":   "Normal after joining another network or turning on a VPN.",
	}[key]
	sev := 2
	if key == "dns" {
		sev = 1
	}
	if key == "proxy" && val == "" {
		return
	}
	d := "Now: " + model.Short(val, 300)
	if old != "" {
		d += "\nBefore: " + model.Short(old, 300)
	}
	f.add(model.Flag{T: t, Sev: sev, Rule: "netconfig", Title: name, Why: why, Benign: benign, Next: "If you didn't change this, find out what did before signing in anywhere.", Detail: d})
}

// Event turns the few log entries that matter for security into flags.
func (f *Flagger) Event(e *model.RawEvent) {
	f.mu.Lock()
	defer f.mu.Unlock()
	p := strings.ToLower(e.Prov)
	get := func(k ...string) string {
		for _, n := range k {
			if v := e.Data[n]; v != "" {
				return v
			}
		}
		return ""
	}
	switch {
	case p == "service control manager" && e.ID == 7045:
		name, path := get("ServiceName"), get("ImagePath")
		sev := 1
		if LooseFolder(path) != "" || strings.Contains(strings.ToLower(path), "powershell") || strings.Contains(strings.ToLower(path), "cmd.exe") {
			sev = 3
		}
		f.add(model.Flag{T: e.T, Sev: sev, Rule: "service", Title: "New background service: " + model.Short(name, 60),
			Why:    "Services run without a window and with high rights, so a new one is worth a glance.",
			Benign: "Games with anti-cheat, drivers and hardware monitors install them.",
			Next:   "Check the name matches something you installed around then.", Detail: path})
	case (p == "microsoft-windows-eventlog" && (e.ID == 1102 || e.ID == 104)):
		f.add(model.Flag{T: e.T, Sev: 3, Rule: "logclear", Title: "Someone cleared a Windows log",
			Why:    "Clearing logs removes the traces of what happened before. Windows never does it by itself.",
			Benign: "Cleaner tools such as CCleaner do it if you tell them to.",
			Next:   "If that wasn't you or a cleaner, run a full Defender scan.", Detail: fmt.Sprintf("%s, %s", get("Channel"), time.UnixMilli(e.T).Format("2 Jan 15:04"))})
	case p == "microsoft-windows-windows defender":
		threat, path := get("Threat Name"), get("Path")
		switch e.ID {
		case 1116, 1006:
			f.add(model.Flag{T: e.T, Sev: 3, Rule: "malware", Title: "Defender found " + orWord(threat, "malware"),
				Why: "Windows' own antivirus identified this file as harmful.", Benign: "False alarms happen with game mods and cracks.",
				Next: "Open Windows Security, Protection history, and check it was removed.", Detail: path})
		case 5001, 5010, 5012:
			f.add(model.Flag{T: e.T, Sev: 3, Rule: "avoff", Title: "Defender protection was switched off",
				Why: "Malware often turns it off first.", Benign: "Installing another antivirus does it too.",
				Next: "Open Windows Security and turn real-time protection back on.", Detail: time.UnixMilli(e.T).Format("2 Jan 15:04")})
		}
	case p == "microsoft-windows-security-auditing" && e.ID == 4625:
		keep := f.fails[:0]
		for _, t := range f.fails {
			if e.T-t < 600_000 {
				keep = append(keep, t)
			}
		}
		f.fails = append(keep, e.T)
		if len(f.fails) == 6 {
			f.add(model.Flag{T: e.T, Sev: 2, Rule: "logon", Title: "Repeated failed sign-ins",
				Why:    "Six wrong passwords in ten minutes looks like guessing.",
				Benign: "A saved password that is out of date, often from another device on your network.",
				Next:   "Check where they came from. If Remote Desktop is on and you don't use it, turn it off.",
				Detail: fmt.Sprintf("Account %s, from %s, %s", orWord(get("TargetUserName"), "unknown"), orWord(get("IpAddress"), "this PC"), time.UnixMilli(e.T).Format("2 Jan 15:04"))})
		}
	case p == "microsoft-windows-security-auditing" && e.ID == 4720:
		f.add(model.Flag{T: e.T, Sev: 2, Rule: "newuser", Title: "A new Windows account was created", Why: "A hidden extra account is a way back in.",
			Benign: "You added a user, or a tool like Docker or a game service did.", Next: "Check Settings, Accounts, Other users.", Detail: get("TargetUserName")})
	}
}

func orWord(a, b string) string {
	if strings.TrimSpace(a) == "" || a == "-" {
		return b
	}
	return a
}

// Traffic watches for programs sending far more than they normally do.
func (f *Flagger) Traffic(t *model.Tick, info func(string) *model.AppInfo) {
	f.mu.Lock()
	defer f.mu.Unlock()
	m := t.T / 60000
	for i := range t.Apps {
		s := &t.Apps[i]
		if s.O == 0 {
			continue
		}
		u := f.up[s.K]
		if u == nil {
			u = &upload{min: m}
			f.up[s.K] = u
		}
		for u.min < m {
			u.min++
			u.win[u.min%10] = 0
			if m-u.min > 20 {
				u.win = [10]float64{}
				u.min = m
			}
		}
		u.win[m%10] += float64(s.O)
		u.calls++
		if u.calls%30 != 0 {
			continue
		}
		sum := 0.0
		for _, v := range u.win {
			sum += v
		}
		limit := math.Max(150e6, u.best*6)
		if sum > limit && s.K != t.Fg {
			if a := info(s.K); a != nil && a.Kind == "app" {
				sev := 1
				if a.Signed == 2 {
					sev = 2
				}
				f.add(model.Flag{T: t.T, Sev: sev, Rule: "upload", App: s.K, Title: fmt.Sprintf("%s sent %s in ten minutes", a.Name, model.FmtBytes(sum)),
					Why:    "That is far more than it normally uploads, and it wasn't the program you were using.",
					Benign: "Cloud backup, game sharing or a video call.",
					Next:   "See who it is talking to on the Network page.", Detail: time.UnixMilli(t.T).Format("2 Jan")})
			}
		}
		if sum < limit {
			u.best = math.Max(u.best, sum)
		}
	}
}

// Tick closes the learning period after a day of watching.
func (f *Flagger) Tick(now int64) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.Base.Born == 0 {
		f.Base.Born = now
		f.dirty = true
	}
	if !f.Base.Ready && now-f.Base.Born > 24*3600_000 {
		f.Base.Ready = true
		f.dirty = true
	}
	if f.dirty && f.save != nil {
		f.dirty = false
		f.save(f.listLocked(), f.Base)
	}
}

func (f *Flagger) List() []*model.Flag {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.listLocked()
}

func (f *Flagger) listLocked() []*model.Flag {
	out := make([]*model.Flag, 0, len(f.flags))
	for _, x := range f.flags {
		c := *x
		out = append(out, &c)
	}
	return out
}

func (f *Flagger) SetKnown(id string, known bool) *model.Flag {
	f.mu.Lock()
	defer f.mu.Unlock()
	x := f.flags[id]
	if x == nil {
		return nil
	}
	x.Known = known
	f.dirty = true
	c := *x
	return &c
}

// Home takes a warning about the home network.
func (f *Flagger) Home(fl model.Flag) string {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.add(fl)
	return model.HashID(fl.Rule + "|" + fl.App + "|" + fl.Detail)
}

func (f *Flagger) Archive(ids []string, on bool, now int64) (done []string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, id := range ids {
		if x := f.flags[id]; x != nil {
			x.Arch = 0
			if on {
				x.Arch = now
			} else if x.Mark < 0 { // back on the list means it counts again
				x.Mark, x.Print = 0, ""
			}
			f.dirty = true
			done = append(done, id)
		}
	}
	return
}

// Mark keeps what the person called a flag: 1 a real problem, -1 a false alarm, 0 neither.
func (f *Flagger) Mark(ids []string, v int) (done []string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, id := range ids {
		if x := f.flags[id]; x != nil {
			if x.Mark < 0 && v >= 0 { // it was only away because it was called false
				x.Arch = 0
			}
			x.Mark, x.Print = v, ""
			if v < 0 {
				x.Print = Print(x.File)
			}
			f.dirty = true
			done = append(done, id)
		}
	}
	return
}
