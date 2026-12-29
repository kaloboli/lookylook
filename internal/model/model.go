package model

import "net/netip"

// Tick is one recorded second of the whole PC. Field names are short because
// one is written to disk every second.
type Tick struct {
	T int64 `json:"t"` // start of the second, unix ms

	CPU   float32 `json:"c"`            // total processor %
	CPUp  float32 `json:"cp"`           // busiest quarter-second inside this second
	Core  float32 `json:"cm"`           // busiest single core %
	Clk   float32 `json:"ck,omitempty"` // clock as % of the rated speed
	CpuT  float32 `json:"ct,omitempty"` // °C
	Cores []uint8 `json:"cs,omitempty"`

	Dpc    float32 `json:"d"`            // % of processor time spent in drivers (DPC + interrupts)
	DpcMs  float32 `json:"dm"`           // longest single driver interruption, ms
	DpcDrv string  `json:"dd,omitempty"` // driver behind it
	Stall  float32 `json:"st,omitempty"` // longest time nothing on the PC could run, ms

	GPU   float32 `json:"g"`
	GpuT  float32 `json:"gt,omitempty"`
	GpuW  float32 `json:"gw,omitempty"`
	CpuW  float32 `json:"cw,omitempty"` // processor package, watts
	CpuE  bool    `json:"ce,omitempty"` // those watts are worked out from load, not measured
	GpuMz float32 `json:"gz,omitempty"`
	GpuTh string  `json:"gh,omitempty"` // "heat" or "power" when the card is holding itself back
	VMem  float32 `json:"v,omitempty"`  // MB
	VTot  float32 `json:"vt,omitempty"`

	Mem  float32 `json:"m"` // MB in use
	MTot float32 `json:"mt"`
	Com  float32 `json:"cc"` // committed MB
	CTot float32 `json:"cl"`
	HF   float32 `json:"hf"` // pages read back from disk per second

	DR   float32  `json:"dr"` // bytes/s
	DW   float32  `json:"dw"`
	DAct float32  `json:"da"` // busiest disk, % active
	DLat float32  `json:"dl"` // slowest single disk request, ms
	DNam string   `json:"dn,omitempty"`
	DrvT []DriveT `json:"kt,omitempty"` // each drive that says how warm it is

	NI float32 `json:"ni"` // bytes/s
	NO float32 `json:"no"`
	PG float32 `json:"pg"`           // ping to router, ms. -1 lost, -2 not measured
	PN float32 `json:"pn"`           // ping to internet
	P2 float32 `json:"p2,omitempty"` // ping to a second address, asked only while the first is silent. -1 lost, 0 not asked
	PH float32 `json:"ph,omitempty"` // ping to the first box past the router, likewise

	Fg   string `json:"fg,omitempty"` // program in front
	Hung bool   `json:"hu,omitempty"` // program in front has stopped responding

	Game string    `json:"gm,omitempty"` // program whose frames are being timed
	FPS  float32   `json:"fp,omitempty"`
	FMed float32   `json:"fm,omitempty"` // typical frame, ms
	FMax float32   `json:"fx,omitempty"` // slowest frame, ms
	Hit  []float32 `json:"fh,omitempty"` // hitches: offset ms, length ms, ...

	Own   float32 `json:"om,omitempty"` // MB used by the recorder itself, without the window
	Apps  []AppS  `json:"a,omitempty"`
	Conns []ConnS `json:"n,omitempty"`

	Dt    float32 `json:"-"` // real length of the sample, s
	Heard bool    `json:"-"` // a ping got lost, yet a program received something from the internet
}

// DriveT is one drive's own temperature sensor. Whole ticks share these lists,
// so a list is replaced, never changed.
type DriveT struct {
	N string  `json:"n"` // model
	C float32 `json:"c"` // °C
}

// Warmest is the hottest drive, or nothing when none of them says.
func Warmest(l []DriveT) (d DriveT) {
	for _, x := range l {
		if x.C > d.C {
			d = x
		}
	}
	return d
}

// AppS is one program during one second (all its processes together).
type AppS struct {
	K  string  `json:"k"`
	N  int     `json:"n,omitempty"` // processes
	C  float32 `json:"c,omitempty"` // CPU %
	P  float32 `json:"p,omitempty"` // CPU % in its busiest quarter-second
	G  float32 `json:"g,omitempty"`
	V  float32 `json:"v,omitempty"` // video memory MB
	M  float32 `json:"m,omitempty"` // MB
	R  float32 `json:"r,omitempty"` // disk read B/s
	W  float32 `json:"w,omitempty"`
	L  float32 `json:"l,omitempty"` // slowest disk request, ms
	I  float32 `json:"i,omitempty"` // net in B/s
	O  float32 `json:"o,omitempty"`
	HF float32 `json:"h,omitempty"`
	E  float32 `json:"e,omitempty"` // its share of the watts above idle
	S  bool    `json:"s,omitempty"` // started during this second
}

// ConnS is one program talking to one address during one second.
type ConnS struct {
	K  string  `json:"k"`
	H  string  `json:"h,omitempty"` // host name when the PC looked it up
	A  string  `json:"a"`           // address
	P  uint16  `json:"p"`
	U  bool    `json:"u,omitempty"` // UDP
	I  float32 `json:"i,omitempty"`
	O  float32 `json:"o,omitempty"`
	RT float32 `json:"r,omitempty"` // round trip ms
	S  string  `json:"s,omitempty"` // service this address belongs to
}

// AppInfo describes a program. Kept once, referenced by ID everywhere.
type AppInfo struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Exe    string `json:"exe"`
	Path   string `json:"path,omitempty"`
	Signer string `json:"signer,omitempty"`
	Signed int    `json:"signed"` // 0 not checked, 1 signed, 2 unsigned, 3 signature broken
	First  int64  `json:"first"`
	Kind   string `json:"kind"`          // app, windows, service
	Svc    string `json:"svc,omitempty"` // services hosted inside
	Icon   bool   `json:"icon,omitempty"`
	Net    int64  `json:"net,omitempty"` // first time seen using the internet

	What  string `json:"what,omitempty"`  // what it is, in plain words
	Tag   string `json:"tag,omitempty"`   // kind of program: game, browser, hardware...
	Need  string `json:"need,omitempty"`  // k Windows needs it, h part of another program, s safe to close, y yours to decide
	Co    string `json:"co,omitempty"`    // company named in the file
	Prod  string `json:"prod,omitempty"`  // product named in the file
	Ver   string `json:"ver,omitempty"`   // version named in the file
	Auto  string `json:"auto,omitempty"`  // where it is set to start with Windows
	By    string `json:"by,omitempty"`    // program that started it
	Began int64  `json:"began,omitempty"` // when the copy running now started
	Front int64  `json:"front,omitempty"` // last time it was the program in front
}

type Cause struct {
	Kind  string   `json:"kind"`
	App   string   `json:"app,omitempty"`
	Text  string   `json:"text"`
	Score float64  `json:"score"`
	Ev    []string `json:"ev"`
	Fix   string   `json:"fix,omitempty"`
	Lane  string   `json:"lane"`
}

type Incident struct {
	ID     string    `json:"id"`
	Kind   string    `json:"kind"`
	T0     int64     `json:"t0"`
	T1     int64     `json:"t1"`
	App    string    `json:"app,omitempty"`
	Title  string    `json:"title"`
	What   string    `json:"what"` // one line: how it felt
	Worst  float32   `json:"worst"`
	Lost   float32   `json:"lost"` // ms of lag added up
	Count  int       `json:"count"`
	Sev    int       `json:"sev"`
	Conf   string    `json:"conf"` // strong, likely, guess
	Causes []Cause   `json:"causes"`
	FT     []FramePt `json:"ft,omitempty"`
	Sig    string    `json:"sig"` // same kind + same culprit
	Open   bool      `json:"open,omitempty"`
	V      int       `json:"v,omitempty"`     // which generation of rules judged it
	Vote   int       `json:"vote,omitempty"`  // 1 the person said it was right, -1 wrong
	Arch   bool      `json:"arch,omitempty"`  // off the lists, still on record
	Aside  string    `json:"aside,omitempty"` // why it is no lag after all: on record, but raised nowhere
	Old    bool      `json:"old,omitempty"`   // so old that it lives in a file, never written as such
}

// Counts says whether a moment is held against anyone. The person's word goes first.
func (i *Incident) Counts() bool { return i.Vote > 0 || i.Vote == 0 && i.Aside == "" }

type FramePt struct {
	T  int64   `json:"t"` // unix ms
	Ms float32 `json:"m"`
}

type Flag struct {
	ID     string `json:"id"`
	T      int64  `json:"t"`
	Sev    int    `json:"sev"` // 1 worth knowing, 2 take a look, 3 act on it
	Rule   string `json:"rule"`
	App    string `json:"app,omitempty"`
	Title  string `json:"title"`
	Why    string `json:"why"`
	Benign string `json:"benign"`
	Next   string `json:"next"`
	Detail string `json:"detail,omitempty"`
	Known  bool   `json:"known"`
	Arch   int64  `json:"arch,omitempty"`  // when it was archived
	Mark   int    `json:"mark,omitempty"`  // 1 the person called it a real problem, -1 a false alarm
	File   string `json:"file,omitempty"`  // the file it is about
	Print  string `json:"print,omitempty"` // that file as it was when it was called a false alarm
}

type EventGroup struct {
	Key    string  `json:"key"`
	Prov   string  `json:"prov"`
	EID    int     `json:"eid"`
	Chan   string  `json:"chan"`
	Level  int     `json:"level"` // Windows level: 1 critical 2 error 3 warning 4 info
	Title  string  `json:"title"`
	Plain  string  `json:"plain"`
	Cat    string  `json:"cat"`
	Rank   int     `json:"rank"` // 0 noise, 1 info, 2 worth a look, 3 important
	Count  int     `json:"count"`
	First  int64   `json:"first"`
	Last   int64   `json:"last"`
	Sample string  `json:"sample"`
	Times  []int64 `json:"times"`
	Arch   bool    `json:"arch,omitempty"`
	Mark   int     `json:"mark,omitempty"` // 1 a real problem, -1 a false alarm
}

// RawEvent is one entry read from the Windows event log.
type RawEvent struct {
	Chan  string
	Prov  string
	ID    int
	Level int
	T     int64
	Rec   uint64
	Msg   string
	Data  map[string]string
}

type SourceState struct {
	Key  string `json:"key"`
	Name string `json:"name"`
	OK   int    `json:"ok"` // 0 off, 1 working, 2 failed
	Note string `json:"note"`
}

// ---- the six things a program can use ----

const (
	ResC = iota
	ResG
	ResM
	ResD
	ResN
	ResP
	NRes
)

var ResKeys = [NRes]string{"c", "g", "m", "d", "n", "p"}

func ResIndex(k string) int {
	for i, r := range ResKeys {
		if r == k {
			return i
		}
	}
	return ResC
}

func (s *AppS) Res(i int) float64 {
	switch i {
	case ResC:
		return float64(s.C)
	case ResG:
		return float64(s.G)
	case ResM:
		return float64(s.M)
	case ResD:
		return float64(s.R + s.W)
	case ResP:
		return float64(s.E)
	}
	return float64(s.I + s.O)
}

// Full makes a copy that can be kept.
func (t *Tick) Full() Tick {
	c := *t
	c.Apps, c.Conns = append([]AppS(nil), t.Apps...), append([]ConnS(nil), t.Conns...)
	return c
}

// Inet is the ping to the internet once both addresses have had their say:
// if the second one answers, the internet is there and the first is just quiet.
func (t *Tick) Inet() float32 {
	if t.PN == -1 && t.P2 > 0 {
		return t.P2
	}
	return t.PN
}

type PCInfo struct {
	Name  string `json:"name"`
	CPU   string `json:"cpu"`
	Cores int    `json:"cores"`
	GPU   string `json:"gpu"`
	RAM   int    `json:"ram"` // GB
	OS    string `json:"os"`
	Boot  int64  `json:"boot"`
	Admin bool   `json:"admin"`
}

// Outside says whether any program received something from beyond this network.
func (t *Tick) Outside() bool {
	for i := range t.Conns {
		if c := &t.Conns[i]; c.I > 0 {
			if a, err := netip.ParseAddr(c.A); err == nil && a.IsGlobalUnicast() && !a.IsPrivate() {
				return true
			}
		}
	}
	return false
}
