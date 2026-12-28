package devices

import (
	"context"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"lookylook/internal/detect"
	"lookylook/internal/hub"
	"lookylook/internal/model"
)

// The hardware in this PC and the state of its drivers, tied to what the
// recording knows: which driver held the PC up, and which one logs errors.

type Device struct {
	ID    string   `json:"id"`
	Name  string   `json:"name"`
	Kind  string   `json:"kind"` // gpu cpu board mem net audio disk bt screen usb other
	Maker string   `json:"maker,omitempty"`
	HW    []string `json:"hw,omitempty"`
	Sys   string   `json:"sys,omitempty"` // driver file
	Svc   string   `json:"svc,omitempty"`
	Ver   string   `json:"ver,omitempty"`
	Date  int64    `json:"date,omitempty"`
	From  string   `json:"from,omitempty"` // who supplied the driver
	Code  int      `json:"code,omitempty"` // Windows' problem number
	Note  string   `json:"note,omitempty"`

	State string    `json:"state"` // ok, watch, bad, off
	Say   string    `json:"say"`   // the state in one line
	Todo  string    `json:"todo,omitempty"`
	Lag   *drvLag   `json:"lag,omitempty"`
	Errs  int       `json:"errs,omitempty"` // entries it wrote to the Windows log this week
	ErrK  string    `json:"errk,omitempty"`
	Upd   *Update   `json:"upd,omitempty"`
	Links []devLink `json:"links,omitempty"`

	Inst  string `json:"-"`
	class string
}

type Update struct {
	State string `json:"state"` // newer, current, offered
	Ver   string `json:"ver,omitempty"`
	Date  string `json:"date,omitempty"`
	From  string `json:"from"`
}

type devLink struct {
	Text string `json:"t"`
	URL  string `json:"u"`
}

type drvLag struct {
	Max  float32 `json:"max"`  // longest hold-up, ms
	Mins int     `json:"mins"` // minutes this week with one of 1 ms or more
	Last int64   `json:"last"`
	Via  string  `json:"via,omitempty"` // the part of Windows it was seen in
}

type Board struct {
	Maker string `json:"maker"`
	Model string `json:"model"`
	Bios  string `json:"bios"`
	Date  string `json:"date"`
}

type RAM struct {
	Sticks []Stick `json:"sticks"`
	Type   string  `json:"type"`
}
type Stick struct {
	GB    float64 `json:"gb"`
	Rated int     `json:"rated"`
	Speed int     `json:"speed"`
	Maker string  `json:"maker"`
	Part  string  `json:"part"`
}

// Hardware is what the platform code reads.
type Hardware struct {
	Board   Board
	RAM     RAM
	Chipset string // version of AMD's chipset package, when installed
	Devices []Device
	Plain   int // standard Windows parts, all fine
}

type offered struct {
	Title string `json:"t"`
	HW    string `json:"h"`
	Date  string `json:"d"`
	From  string `json:"p"`
	Model string `json:"m"`
}

type checked struct {
	At    int64     `json:"at"`
	NV    *Update   `json:"nv,omitempty"`
	NVURL string    `json:"nvurl,omitempty"`
	AMD   *Update   `json:"amd,omitempty"`
	WU    []offered `json:"wu,omitempty"`
	WUOK  bool      `json:"wuok"`
	Notes []string  `json:"notes,omitempty"`
}

type Devices struct {
	h      *hub.Hub
	mu     sync.Mutex
	hw     *Hardware
	at     time.Time
	last   checked
	busy   bool
	lag    map[string]*drvLag
	lagAt  time.Time
	read   func() (*Hardware, error)
	offers func(context.Context) ([]offered, error)
	hc     *http.Client
	nvAsk  func(ctx context.Context, card string, win11 bool) (*Update, string, error)
	amdAsk func(ctx context.Context, page string) (*Update, error)
}

func New(h *hub.Hub) *Devices {
	d := &Devices{h: h, read: ReadHardware, offers: windowsOffers, hc: &http.Client{Timeout: 25 * time.Second}}
	d.nvAsk, d.amdAsk = d.nvidia, d.amdChipset
	h.Store().LoadJSON("devices.json", &d.last)
	return d
}

// ---- judging ----

// problem numbers from Device Manager, in words
var devProblem = map[int][2]string{
	1:  {"Not set up correctly", "Reinstall its driver."},
	3:  {"Its driver is damaged, or memory ran out", "Reinstall its driver."},
	10: {"Can't start", "Restart the PC first. If it stays, reinstall its driver."},
	12: {"Clashes with another device", "Turn off a device you don't use, or update the BIOS."},
	14: {"Needs a restart to work", "Restart the PC."},
	18: {"Needs its driver reinstalled", "Install the driver from its maker."},
	19: {"Its settings in Windows are damaged", "Uninstall it in Device Manager, then restart."},
	21: {"Being removed", "Restart the PC."},
	22: {"Turned off", "Turn it on in Device Manager if you want to use it."},
	24: {"Not found, or not working", "Check that it's plugged in properly."},
	28: {"No driver installed", "Install the driver from its maker."},
	29: {"Turned off by the BIOS", "Turn it on in the BIOS."},
	31: {"Not working, Windows can't load its driver", "Reinstall its driver."},
	32: {"Its driver is turned off", "Reinstall its driver."},
	37: {"Its driver failed to start", "Reinstall its driver."},
	38: {"An old copy of its driver is still loaded", "Restart the PC."},
	39: {"Its driver is missing or damaged", "Reinstall its driver."},
	40: {"Its driver's settings are damaged", "Reinstall its driver."},
	43: {"Stopped after reporting a fault", "Unplug it or restart the PC. If it keeps happening, the device itself may be failing."},
	47: {"Ready to unplug", "Unplug it and plug it in again to use it."},
	48: {"Blocked by Windows because its driver is known to cause trouble", "Get a newer driver from its maker."},
	52: {"Its driver isn't signed", "Get a signed driver from its maker."},
}

const oldDriver = 3 * 365 * 86400_000 // three years, in ms

func verLess(a, b string) bool {
	x, y := strings.FieldsFunc(a, notDigit), strings.FieldsFunc(b, notDigit)
	for i := 0; i < len(x) || i < len(y); i++ {
		m, n := 0, 0
		if i < len(x) {
			m, _ = strconv.Atoi(x[i])
		}
		if i < len(y) {
			n, _ = strconv.Atoi(y[i])
		}
		if m != n {
			return m < n
		}
	}
	return false
}
func notDigit(r rune) bool { return r < '0' || r > '9' }

// nvVersion turns Windows' number 32.0.16.2147 into the one NVIDIA uses, 621.47.
func nvVersion(v string) string {
	p := strings.Split(v, ".")
	if len(p) != 4 {
		return v
	}
	n := p[2] + strings.Repeat("0", max(0, 4-len(p[3]))) + p[3]
	if len(n) < 5 {
		return v
	}
	n = n[len(n)-5:]
	return n[:3] + "." + n[3:]
}

func inbox(d *Device) bool { return d.From == "" || strings.HasPrefix(d.From, "Microsoft") }

func (c *Devices) judge(d *Device, now int64, hw *Hardware) {
	d.State, d.Say, d.Todo = "ok", "Working", ""
	set := func(st, say, todo string) { d.State, d.Say, d.Todo = st, say, todo }
	if d.Code != 0 && d.Kind != "board" {
		p, ok := devProblem[d.Code]
		if !ok {
			p = [2]string{fmt.Sprintf("Windows reports problem %d", d.Code), "Reinstall its driver."}
		}
		if d.Code == 22 || d.Code == 47 {
			set("off", p[0], p[1])
			return
		}
		set("bad", p[0], p[1])
	} else if d.Kind == "gpu" && strings.Contains(d.Name, "Basic") {
		set("bad", "Running on Windows' basic driver", "Install the graphics driver. Games will be slow until then.")
	} else if d.Upd != nil && d.Upd.State == "newer" {
		set("watch", "Working. Version "+d.Upd.Ver+" is out", "")
	} else if d.Upd != nil && d.Upd.State == "offered" {
		set("watch", "Working. Windows Update offers a newer driver", "")
	} else if d.Errs >= 3 {
		set("watch", fmt.Sprintf("Working, but it logged %d errors this week", d.Errs), "")
	} else if d.Lag != nil && (d.Lag.Max >= 8 || d.Lag.Mins >= 30) && d.Lag.Via == "" {
		set("watch", "Working, but its driver has held the PC up", "")
	} else if !inbox(d) && d.Date > 0 && now-d.Date > oldDriver && (d.Kind == "gpu" || d.Kind == "net" || d.Kind == "bt") {
		set("watch", fmt.Sprintf("Working. Its driver is from %s", time.UnixMilli(d.Date).Format("2006")), "")
	}
	if d.Upd != nil && d.Upd.State == "current" && d.State == "ok" {
		d.Say = "Working, newest driver"
	}
	if d.State == "bad" && d.Upd != nil && d.Upd.State == "offered" {
		d.Todo = "Windows Update has a driver for it."
	}
}

// ---- makers and links ----

var pciMakers = map[string]string{"10DE": "NVIDIA", "1002": "AMD", "1022": "AMD", "8086": "Intel", "10EC": "Realtek", "14C3": "MediaTek", "1B21": "ASMedia", "144D": "Samsung", "15B7": "Western Digital", "C0A9": "Crucial", "2646": "Kingston", "1CC1": "ADATA", "1987": "Phison", "17CB": "Qualcomm", "14E4": "Broadcom", "1D6A": "Marvell", "1102": "Creative"}
var usbMakers = map[string]string{"046D": "Logitech", "1532": "Razer", "1038": "SteelSeries", "1B1C": "Corsair", "0B05": "ASUS", "0BDA": "Realtek", "8087": "Intel", "045E": "Microsoft", "054C": "Sony", "3434": "Keychron", "31E3": "Wooting", "0D8C": "C-Media", "1235": "Focusrite", "0FD9": "Elgato", "1462": "MSI", "1E71": "NZXT", "0951": "HyperX", "03F0": "HP", "057E": "Nintendo", "28DE": "Valve"}
var reHW = regexp.MustCompile(`(?i)\b(VEN|VID)_([0-9A-F]{4})`)
var reModel = regexp.MustCompile(`(?i)(VEN_[0-9A-F]{4}&DEV_[0-9A-F]{4}|VID_[0-9A-F]{4}&PID_[0-9A-F]{4})`)

func makerOf(hw []string) string {
	for _, h := range hw {
		if m := reHW.FindStringSubmatch(h); m != nil {
			if strings.EqualFold(m[1], "VEN") {
				return pciMakers[strings.ToUpper(m[2])]
			}
			return usbMakers[strings.ToUpper(m[2])]
		}
	}
	return ""
}

var boardSites = []struct{ match, name, site string }{
	{"asustek", "ASUS", "asus.com"}, {"asus", "ASUS", "asus.com"}, {"micro-star", "MSI", "msi.com"}, {"msi", "MSI", "msi.com"}, {"gigabyte", "Gigabyte", "gigabyte.com"},
	{"asrock", "ASRock", "asrock.com"}, {"biostar", "Biostar", "biostar.com.tw"}, {"nzxt", "NZXT", "nzxt.com"}, {"evga", "EVGA", "evga.com"},
	{"lenovo", "Lenovo", "support.lenovo.com"}, {"dell", "Dell", "dell.com"}, {"hewlett", "HP", "support.hp.com"}, {"hp", "HP", "support.hp.com"}, {"acer", "Acer", "acer.com"},
}

func boardMaker(s string) (name, site string) {
	l := strings.ToLower(s)
	for _, b := range boardSites {
		if strings.HasPrefix(l, b.match) {
			return b.name, b.site
		}
	}
	return s, ""
}

func search(site, q string) string {
	if site != "" {
		q = "site:" + site + " " + q
	}
	return "https://www.google.com/search?q=" + strings.ReplaceAll(url.QueryEscape(q), "+", "%20")
}

var reChipset = regexp.MustCompile(`(?i)\b(X870E|X870|B850|B840|X670E|X670|B650E|B650|A620|X570|B550|A520|X470|B450|X370|B350|A320)`)

// chipsetPage is AMD's own download page for the chipset on this board.
func chipsetPage(model string) (chip, page string) {
	m := reChipset.FindString(model)
	if m == "" {
		return "", ""
	}
	chip = strings.ToUpper(m)
	sock := "am4"
	if strings.HasPrefix(chip, "X8") || strings.HasPrefix(chip, "B8") || strings.HasPrefix(chip, "X6") || strings.HasPrefix(chip, "B65") || chip == "A620" {
		sock = "am5"
	}
	return chip, "https://www.amd.com/en/support/downloads/drivers.html/chipsets/" + sock + "/" + strings.ToLower(chip) + ".html"
}

func (c *Devices) links(d *Device, hw *Hardware) []devLink {
	var l []devLink
	bm, site := boardMaker(hw.Board.Maker)
	board := devLink{"Find " + bm + "'s page for this board", search(site, hw.Board.Model+" support BIOS drivers")}
	switch {
	case d.Kind == "board":
		if hw.Board.Model != "" {
			l = append(l, board)
		}
	case d.Kind == "gpu" && d.Maker == "NVIDIA":
		u := "https://www.nvidia.com/en-us/drivers/"
		if c.last.NVURL != "" {
			u = c.last.NVURL
		}
		l = append(l, devLink{"NVIDIA's driver page", u})
	case d.Kind == "gpu" && d.Maker == "AMD":
		l = append(l, devLink{"AMD's driver page", "https://www.amd.com/en/support/download/drivers.html"})
	case d.Kind == "chipset" && d.Maker == "AMD":
		if _, p := chipsetPage(hw.Board.Model); p != "" {
			l = append(l, devLink{"AMD's chipset page", p})
		} else {
			l = append(l, devLink{"AMD's driver page", "https://www.amd.com/en/support/download/drivers.html"})
		}
	case d.Maker == "Intel" && d.Kind != "usb":
		l = append(l, devLink{"Intel's driver downloads", "https://www.intel.com/content/www/us/en/download-center/home.html"})
	case d.Maker == "Logitech":
		l = append(l, devLink{"Logi Options+", "https://www.logitech.com/software/logi-options-plus.html"})
	case d.Kind == "audio" && d.Maker == "NVIDIA":
		l = append(l, devLink{"Comes with NVIDIA's driver", "https://www.nvidia.com/en-us/drivers/"})
	case (d.Kind == "net" || d.Kind == "audio" || d.Kind == "bt") && len(d.HW) > 0 && !strings.HasPrefix(strings.ToUpper(d.HW[0]), "USB") && hw.Board.Model != "":
		l = append(l, board)
	case d.Kind == "disk":
		l = append(l, devLink{"Find firmware and health tools", search("", d.Name+" firmware update tool")})
	case d.Kind == "usb" || d.Kind == "screen" || d.Kind == "bt" || d.Kind == "other":
		if d.Name != "" && !strings.Contains(strings.ToLower(d.Name), "unknown") {
			l = append(l, devLink{"Find its driver page", search("", strings.TrimSpace(model.FirstNonEmpty(d.Maker, "")+" "+d.Name)+" driver download")})
		}
	}
	if d.Kind != "board" && d.Kind != "chipset" && d.Kind != "mem" {
		for _, h := range d.HW {
			if m := reModel.FindString(h); m != "" {
				l = append(l, devLink{"Microsoft's driver catalogue", "https://www.catalog.update.microsoft.com/Search.aspx?q=" + url.QueryEscape(strings.ToUpper(m))})
				break
			}
		}
	}
	return l
}

// ---- which driver held the PC up ----

// parts of Windows that act for a kind of hardware
var drvKind = map[string]string{"ndis.sys": "net", "tcpip.sys": "net", "hdaudbus.sys": "audio", "portcls.sys": "audio", "usbxhci.sys": "usb", "usbport.sys": "usb", "usbhub3.sys": "usb", "storport.sys": "disk", "stornvme.sys": "disk", "dxgkrnl.sys": "gpu", "dxgmms2.sys": "gpu", "bthport.sys": "bt", "acpi.sys": "board"}

func (c *Devices) lagByDriver() map[string]*drvLag {
	if c.lag != nil && time.Since(c.lagAt) < 5*time.Minute {
		return c.lag
	}
	now := time.Now().UnixMilli()
	m := map[string]*drvLag{}
	rows := c.h.Store().Roll(now-7*86400_000, now)
	for i := range rows {
		t := &rows[i]
		if t.DpcMs < 1 || t.DpcDrv == "" {
			continue
		}
		k := strings.ToLower(t.DpcDrv)
		l := m[k]
		if l == nil {
			l = &drvLag{}
			m[k] = l
		}
		l.Max = max(l.Max, t.DpcMs)
		l.Mins++
		l.Last = max(l.Last, t.T)
	}
	c.lag, c.lagAt = m, time.Now()
	return m
}

// ---- the page ----

func (c *Devices) hardware() (*Hardware, error) {
	if c.hw != nil && time.Since(c.at) < 60*time.Second {
		return c.hw, nil
	}
	hw, err := c.read()
	if err != nil {
		return nil, err
	}
	c.hw, c.at = hw, time.Now()
	return hw, nil
}

// Hardware is what's in this PC, read again if a minute has passed.
func (c *Devices) Hardware() (*Hardware, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.hardware()
}

var kindOrder = map[string]int{"gpu": 0, "chipset": 1, "board": 2, "mem": 3, "net": 4, "disk": 5, "audio": 6, "screen": 7, "bt": 8, "usb": 9, "other": 10}

// List reads the hardware and adds everything known about each part.
func (c *Devices) List() (map[string]any, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	hw, err := c.hardware()
	if err != nil {
		return nil, err
	}
	now := time.Now().UnixMilli()
	lag := c.lagByDriver()
	groups, _ := c.h.Events().Groups()
	list := append([]Device{}, hw.Devices...)
	if hw.Board.Model != "" {
		mk, _ := boardMaker(hw.Board.Maker)
		b := Device{ID: model.HashID("board"), Kind: "board", Name: hw.Board.Model, Maker: mk, Ver: hw.Board.Bios, From: "BIOS"}
		if t, err := time.Parse("01/02/2006", hw.Board.Date); err == nil {
			b.Date = t.UnixMilli()
		}
		list = append(list, b)
	}
	if chip, _ := chipsetPage(hw.Board.Model); chip != "" {
		d := Device{ID: model.HashID("chipset"), Kind: "chipset", Name: "AMD " + chip + " chipset", Maker: "AMD", Ver: hw.Chipset, From: "AMD"}
		list = append(list, d)
	}
	if n := len(hw.RAM.Sticks); n > 0 {
		s := hw.RAM.Sticks[0]
		tot := 0.0
		for _, x := range hw.RAM.Sticks {
			tot += x.GB
		}
		d := Device{ID: model.HashID("mem"), Kind: "mem", Maker: s.Maker, Name: fmt.Sprintf("%.0f GB %s, %d × %.0f GB", tot, hw.RAM.Type, n, s.GB), Note: strings.TrimSpace(s.Maker + " " + s.Part)}
		if s.Speed > 0 {
			d.Ver = fmt.Sprintf("%d MT/s", s.Speed)
		}
		list = append(list, d)
	}
	first := map[string]bool{}
	for i := range list {
		d := &list[i]
		if d.Maker == "" {
			d.Maker = makerOf(d.HW)
		}
		if l := lag[strings.ToLower(d.Sys)]; l != nil && d.Sys != "" {
			x := *l
			d.Lag = &x
		} else if !first[d.Kind] {
			for k, l := range lag {
				if drvKind[k] == d.Kind && (d.Lag == nil || l.Max > d.Lag.Max) {
					x := *l
					x.Via, _ = detect.DriverName(k)
					d.Lag = &x
				}
			}
		}
		first[d.Kind] = true
		for _, g := range groups {
			if d.Svc == "" || !strings.EqualFold(g.Prov, d.Svc) || g.Level > 3 || g.Level == 0 {
				continue
			}
			for _, t := range g.Times {
				if t > now-7*86400_000 {
					d.Errs++
					d.ErrK = g.Key
				}
			}
		}
		c.updates(d, hw)
		c.judge(d, now, hw)
		switch d.Kind {
		case "board":
			d.Say = "BIOS " + d.Ver
			if d.Date > 0 {
				d.Say += " from " + time.UnixMilli(d.Date).Format("January 2006")
				if now-d.Date > 2*365*86400_000 {
					d.State, d.Todo = "watch", "BIOS updates fix memory and stability problems. Worth a look at the maker's page. Get your BitLocker recovery key first, Windows can ask for it afterwards."
				}
			}
		case "chipset":
			if d.Ver == "" {
				d.State, d.Say, d.Todo = "watch", "AMD's chipset package isn't installed", "Windows' own drivers work, but AMD's add power plans and tuning for Ryzen."
			}
		case "mem":
			s := hw.RAM.Sticks[0]
			d.Say = "Running at " + d.Ver
			if s.Speed > 0 && s.Rated > s.Speed {
				d.State = "watch"
				d.Say = fmt.Sprintf("Running at %d, but it can do %d MT/s", s.Speed, s.Rated)
				d.Todo = "Turn on EXPO or XMP in the BIOS to get the speed you paid for. Get your BitLocker recovery key first, Windows can ask for it afterwards."
			} else if hw.RAM.Type == "DDR5" && s.Speed > 0 && s.Speed <= 4800 || hw.RAM.Type == "DDR4" && s.Speed > 0 && s.Speed <= 2666 {
				d.State, d.Todo = "watch", "That is the basic speed. If the sticks are sold as faster, turn on EXPO or XMP in the BIOS. Get your BitLocker recovery key first, Windows can ask for it afterwards."
			}
		}
		d.Links = c.links(d, hw)
	}
	rank := map[string]int{"bad": 0, "watch": 1, "ok": 2, "off": 3}
	sort.SliceStable(list, func(i, j int) bool {
		a, b := &list[i], &list[j]
		if rank[a.State] != rank[b.State] && (a.State == "bad" || b.State == "bad" || a.State == "off" || b.State == "off") {
			return rank[a.State] < rank[b.State]
		}
		if kindOrder[a.Kind] != kindOrder[b.Kind] {
			return kindOrder[a.Kind] < kindOrder[b.Kind]
		}
		return a.Name < b.Name
	})
	return map[string]any{"list": list, "plain": hw.Plain, "checked": c.last.At, "notes": c.last.Notes, "busy": c.busy, "board": hw.Board}, nil
}

func (c *Devices) updates(d *Device, hw *Hardware) {
	if c.last.At == 0 {
		return
	}
	cmp := func(u *Update, have string) {
		x := *u
		x.State = "current"
		if verLess(have, u.Ver) {
			x.State = "newer"
		}
		d.Upd = &x
	}
	switch {
	case d.Kind == "gpu" && d.Maker == "NVIDIA" && c.last.NV != nil && d.Ver != "":
		cmp(c.last.NV, nvVersion(d.Ver))
	case d.Kind == "chipset" && c.last.AMD != nil && d.Ver != "":
		cmp(c.last.AMD, d.Ver)
	default:
		for _, o := range c.last.WU {
			for _, h := range d.HW {
				if o.HW != "" && strings.EqualFold(o.HW, h) {
					t, _ := time.Parse("2006-01-02", o.Date)
					if d.Date > 0 && !t.IsZero() && t.UnixMilli() <= d.Date {
						continue
					}
					d.Upd = &Update{State: "offered", Date: o.Date, From: "Windows Update"}
				}
			}
		}
	}
}

func (c *Devices) Find(id string) *Device {
	c.mu.Lock()
	defer c.mu.Unlock()
	hw, err := c.hardware()
	if err != nil {
		return nil
	}
	for i := range hw.Devices {
		if hw.Devices[i].ID == id {
			d := hw.Devices[i]
			return &d
		}
	}
	return nil
}

// ---- checking for newer drivers, only when asked ----

func (c *Devices) Check() error {
	c.mu.Lock()
	if c.busy {
		c.mu.Unlock()
		return nil
	}
	hw, err := c.hardware()
	if err != nil {
		c.mu.Unlock()
		return err
	}
	c.busy = true
	c.mu.Unlock()
	go func() {
		ctx, stop := context.WithTimeout(context.Background(), 4*time.Minute)
		defer stop()
		n := checked{At: time.Now().UnixMilli()}
		var mu sync.Mutex
		var wg sync.WaitGroup
		run := func(f func()) { wg.Add(1); go func() { defer wg.Done(); f() }() }
		note := func(s string) { mu.Lock(); n.Notes = append(n.Notes, s); mu.Unlock() }
		for _, d := range hw.Devices {
			if d.Kind == "gpu" && makerOf(d.HW) == "NVIDIA" {
				name := d.Name
				run(func() {
					u, link, err := c.nvAsk(ctx, name, strings.Contains(c.h.PC().OS, "Windows 11"))
					if err != nil {
						note("NVIDIA's version check didn't answer. Its page is linked on the graphics card.")
						return
					}
					mu.Lock()
					n.NV, n.NVURL = u, link
					mu.Unlock()
				})
				break
			}
		}
		if _, page := chipsetPage(hw.Board.Model); page != "" {
			run(func() {
				u, err := c.amdAsk(ctx, page)
				if err != nil {
					note("AMD's page couldn't be read. It's linked on the chipset.")
					return
				}
				mu.Lock()
				n.AMD = u
				mu.Unlock()
			})
		}
		run(func() {
			o, err := c.offers(ctx)
			if err != nil {
				note("Windows Update couldn't be asked: " + model.Short(err.Error(), 160))
				return
			}
			mu.Lock()
			n.WU, n.WUOK = o, true
			mu.Unlock()
		})
		wg.Wait()
		sort.Strings(n.Notes)
		c.mu.Lock()
		c.last, c.busy, c.at = n, false, time.Time{}
		c.mu.Unlock()
		c.h.Store().SaveJSON("devices.json", n)
		c.h.Cast("devices", n.At)
	}()
	return nil
}

func (c *Devices) fetch(ctx context.Context, u string, most int64) ([]byte, error) {
	r, err := http.NewRequestWithContext(ctx, "GET", u, nil)
	if err != nil {
		return nil, err
	}
	r.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) LookyLook/"+model.Version)
	r.Header.Set("Accept", "text/html,application/json,application/xml;q=0.9,*/*;q=0.8")
	r.Header.Set("Accept-Language", "en")
	a, err := c.hc.Do(r)
	if err != nil {
		return nil, err
	}
	defer a.Body.Close()
	if a.StatusCode != 200 {
		return nil, fmt.Errorf("status %d", a.StatusCode)
	}
	return io.ReadAll(io.LimitReader(a.Body, most))
}

var nvLookup = "https://www.nvidia.com/Download/API/lookupValueSearch.aspx?TypeID=3"
var nvDriver = "https://gfwsl.geforce.com/services_toolkit/services/com/nvidia/services/AjaxDriverService.php?func=DriverManualLookup&psfid=%s&pfid=%s&osID=%d&languageCode=1033&beta=0&isWHQL=1&dltype=-1&dch=1&upCRD=0&sort1=0&numberOfResults=1"

// nvidia asks NVIDIA's own driver lookup for the newest version for one card.
func (c *Devices) nvidia(ctx context.Context, card string, win11 bool) (*Update, string, error) {
	b, err := c.fetch(ctx, nvLookup, 8<<20)
	if err != nil {
		return nil, "", err
	}
	var x struct {
		V []struct {
			Parent string `xml:"ParentID,attr"`
			Name   string `xml:"Name"`
			Value  string `xml:"Value"`
		} `xml:"LookupValues>LookupValue"`
	}
	if err := xml.Unmarshal(b, &x); err != nil {
		return nil, "", err
	}
	norm := func(s string) string {
		return strings.TrimSpace(strings.TrimPrefix(strings.ToUpper(strings.TrimSpace(s)), "NVIDIA "))
	}
	series, id := "", ""
	for _, v := range x.V {
		if norm(v.Name) == norm(card) {
			series, id = v.Parent, v.Value
			break
		}
	}
	if id == "" || strings.Trim(series+id, "0123456789") != "" {
		return nil, "", errors.New("card not in NVIDIA's list")
	}
	osID := 57
	if win11 {
		osID = 135
	}
	b, err = c.fetch(ctx, fmt.Sprintf(nvDriver, series, id, osID), 1<<20)
	if err != nil {
		return nil, "", err
	}
	var r struct {
		IDS []struct {
			Info struct {
				Version string `json:"Version"`
				Date    string `json:"ReleaseDateTime"`
				URL     string `json:"DetailsURL"`
			} `json:"downloadInfo"`
		} `json:"IDS"`
	}
	if err := json.Unmarshal(b, &r); err != nil || len(r.IDS) == 0 || !regexp.MustCompile(`^\d{3,4}\.\d{2}$`).MatchString(r.IDS[0].Info.Version) {
		return nil, "", errors.New("unexpected answer")
	}
	i := r.IDS[0].Info
	link := ""
	if u, err := url.Parse(i.URL); err == nil && u.Scheme == "https" && (u.Host == "www.nvidia.com" || strings.HasSuffix(u.Host, ".nvidia.com")) {
		link = i.URL
	}
	date := ""
	if t, err := time.Parse("Mon Jan 02, 2006", i.Date); err == nil {
		date = t.Format("2006-01-02")
	}
	return &Update{Ver: i.Version, Date: date, From: "NVIDIA"}, link, nil
}

var reVer4 = regexp.MustCompile(`\d+\.\d+\.\d+\.\d+`)
var reDay = regexp.MustCompile(`\d{4}-\d{2}-\d{2}`)

// amdChipset reads the newest version off AMD's download page.
func (c *Devices) amdChipset(ctx context.Context, page string) (*Update, error) {
	b, err := c.fetch(ctx, page, 4<<20)
	if err != nil {
		return nil, err
	}
	t := string(b)
	for {
		_, t, _ = strings.Cut(t, "AMD Chipset Drivers")
		if t == "" {
			return nil, errors.New("no version on the page")
		}
		gap, rest, ok := strings.Cut(t, "Revision Number")
		if !ok || strings.Contains(gap, "RAID") {
			continue
		}
		v := reVer4.FindString(rest[:min(len(rest), 600)])
		if v == "" {
			continue
		}
		u := &Update{Ver: v, From: "AMD"}
		if _, d, ok := strings.Cut(rest[:min(len(rest), 5000)], "Release Date"); ok {
			u.Date = reDay.FindString(d[:min(len(d), 600)])
		}
		return u, nil
	}
}

// ---- memory sticks, from the table the motherboard fills in ----

func smbiosRAM(b []byte) RAM {
	var r RAM
	if len(b) < 8 {
		return r
	}
	b = b[8:]
	u16 := func(o int, s []byte) int {
		if o+2 > len(s) {
			return 0
		}
		return int(s[o]) | int(s[o+1])<<8
	}
	for len(b) >= 4 {
		n := int(b[1])
		if n < 4 || n > len(b) {
			break
		}
		s := b[:n]
		var strs []string
		e := n
		for e < len(b) && b[e] != 0 {
			q := e
			for q < len(b) && b[q] != 0 {
				q++
			}
			strs = append(strs, strings.TrimSpace(string(b[e:q])))
			e = q + 1
		}
		if e == n { // no strings: two zero bytes
			e++
		}
		e++
		str := func(o int) string {
			if o < n && s[o] > 0 && int(s[o]) <= len(strs) {
				return strs[s[o]-1]
			}
			return ""
		}
		if s[0] == 17 && n >= 0x22 {
			mb := u16(0x0C, s)
			if mb == 0x7FFF {
				mb = u16(0x1C, s) | u16(0x1E, s)<<16
			} else if mb&0x8000 != 0 {
				mb = (mb & 0x7FFF) / 1024
			}
			if mb > 0 && mb != 0xFFFF {
				t := map[byte]string{0x18: "DDR3", 0x1A: "DDR4", 0x1E: "LPDDR4", 0x22: "DDR5", 0x23: "LPDDR5"}[s[0x12]]
				r.Type = model.FirstNonEmpty(t, r.Type, "memory")
				r.Sticks = append(r.Sticks, Stick{GB: float64(mb) / 1024, Rated: u16(0x15, s), Speed: u16(0x20, s), Maker: str(0x17), Part: str(0x1A)})
			}
		}
		if s[0] == 127 || e > len(b) {
			break
		}
		b = b[e:]
	}
	return r
}

// deviceKind sorts a device into a group people recognise. Empty means it is
// one of the many standard parts every PC has.
func deviceKind(d *Device, bus string) string {
	up, cl := strings.ToUpper(d.Inst), strings.ToLower(d.class)
	virtual := strings.HasPrefix(up, `ROOT\`) || strings.HasPrefix(up, `SWD\`) || strings.HasPrefix(up, `{`)
	k := ""
	switch cl {
	case "display":
		k = "gpu"
	case "net":
		if !virtual && !strings.HasPrefix(up, `BTH`) && !strings.Contains(d.Name, "Virtual Adapter") {
			k = "net"
		}
	case "media":
		k = "audio"
		if strings.HasPrefix(up, `BTH`) {
			k = ""
		}
	case "diskdrive":
		k = "disk"
	case "monitor":
		k = "screen"
	case "bluetooth":
		if strings.HasPrefix(up, `USB\`) || strings.HasPrefix(up, `PCI\`) || strings.HasPrefix(up, `BTHENUM\DEV_`) || strings.HasPrefix(up, `BTHLE\DEV_`) {
			k = "bt"
		}
	case "softwarecomponent", "softwaredevice", "extension", "volume", "volumesnapshot", "audioendpoint", "printqueue", "legacydriver":
		return ""
	}
	// Something plugged in: the outer USB device carries the name on the box.
	if k == "" && strings.HasPrefix(up, `USB\VID_`) && !strings.Contains(up, "&MI_") && !strings.Contains(strings.ToLower(d.Name), "hub") && !strings.Contains(strings.ToLower(bus), "hub") {
		k = "usb"
		if bus != "" {
			d.Name = bus
		}
	}
	if k == "" && d.Code != 0 && d.Code != 45 && !virtual {
		k = "other"
		if d.Name == "" {
			d.Name = "Unknown device"
		}
		if m := makerOf(d.HW); m != "" && !strings.Contains(d.Name, m) {
			d.Name += " by " + m
		}
	}
	if k == "screen" && d.Name == "Generic PnP Monitor" && len(d.HW) > 0 {
		if _, id, ok := strings.Cut(d.HW[0], `\`); ok {
			d.Name = "Screen " + id
		}
	}
	return k
}

// foldTwins joins devices that are the same thing listed more than once.
func foldTwins(v []Device) []Device {
	at := map[string]int{}
	n := map[string]int{}
	var out []Device
	for _, d := range v {
		k := d.Kind + "|" + d.Name + "|" + d.Ver + "|" + strconv.Itoa(d.Code)
		if i, ok := at[k]; ok && d.Kind != "gpu" {
			n[k]++
			out[i].Note = fmt.Sprintf("%d of them", n[k]+1)
			continue
		}
		at[k] = len(out)
		out = append(out, d)
	}
	return out
}

// Text describes one part in plain lines, for a question to Claude.
func (c *Devices) Text(id string) string {
	v, err := c.List()
	if err != nil {
		return ""
	}
	for _, d := range v["list"].([]Device) {
		if d.ID != id {
			continue
		}
		l := []string{d.Name + ". " + d.Say + ". " + d.Todo}
		if d.Ver != "" {
			s := "Driver version " + d.Ver
			if d.Kind == "gpu" && d.Maker == "NVIDIA" {
				s += ", which NVIDIA calls " + nvVersion(d.Ver)
			}
			if d.Date > 0 {
				s += ", from " + time.UnixMilli(d.Date).Format("2 January 2006")
			}
			if d.From != "" {
				s += ", supplied by " + d.From
			}
			l = append(l, s)
		}
		if d.Sys != "" {
			l = append(l, "Driver file "+d.Sys)
		}
		if d.Lag != nil {
			l = append(l, fmt.Sprintf("Its driver, or the part of Windows it works through, held the PC up for as long as %s this week, in %s with a hold-up of 1 ms or more", model.FmtMs(float64(d.Lag.Max)), model.Plural(d.Lag.Mins, "minute", "minutes")))
		}
		if d.Errs > 0 {
			l = append(l, model.Plural(d.Errs, "error", "errors")+" from it in the Windows log this week")
		}
		if d.Code != 0 {
			l = append(l, fmt.Sprintf("Device Manager problem number %d", d.Code))
		}
		if d.Upd != nil {
			l = append(l, "Update check: "+d.Upd.State+" "+d.Upd.Ver+" "+d.Upd.Date+" according to "+d.Upd.From)
		}
		if len(d.HW) > 0 {
			l = append(l, "Hardware ID "+d.HW[0])
		}
		return strings.Join(l, "\n")
	}
	return ""
}
