package store

import (
	"bufio"
	"compress/gzip"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"lookylook/internal/model"
)

const blockMs = 5 * 60 * 1000

// Store keeps the recording on disk: every second in five-minute blocks, plus
// one summary per minute for long ranges.
type Store struct {
	Dir  string
	mu   sync.Mutex
	cur  *os.File
	curB int64
	last time.Time

	minute []model.Tick
	minB   int64

	packing sync.WaitGroup // finished blocks being compressed

	past [2]pastBlock // blocks looked at just now, packed
}

type pastBlock struct {
	b    int64
	p    *pack
	used time.Time
}

func NewStore(dir string) (*Store, error) {
	for _, d := range []string{"raw", "roll", "icons"} {
		if err := os.MkdirAll(filepath.Join(dir, d), 0o755); err != nil {
			return nil, err
		}
	}
	return &Store{Dir: dir}, nil
}

func blockOf(t int64) int64 { return t / blockMs * blockMs }

func (s *Store) blockPath(b int64) string {
	u := time.UnixMilli(b).UTC()
	return filepath.Join(s.Dir, "raw", u.Format("20060102"), u.Format("1504")+".jsonl")
}

func (s *Store) rollPath(t int64) string {
	return filepath.Join(s.Dir, "roll", time.UnixMilli(t).UTC().Format("20060102")+".jsonl")
}

// Add appends one second. It is flushed to the physical disk every few seconds
// so that a hard freeze still leaves its last moments on record.
func (s *Store) Add(t *model.Tick) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	b := blockOf(t.T)
	if s.cur == nil || b != s.curB {
		if s.cur != nil {
			old := s.cur.Name()
			s.cur.Close()
			s.packing.Add(1)
			go func() { defer s.packing.Done(); Compress(old) }()
		}
		p := s.blockPath(b)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			return err
		}
		f, err := os.OpenFile(p, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
		if err != nil {
			return err
		}
		s.cur, s.curB = f, b
	}
	j, err := json.Marshal(t)
	if err != nil {
		return err
	}
	if _, err := s.cur.Write(append(j, '\n')); err != nil {
		return err
	}
	if time.Since(s.last) > 5*time.Second {
		s.cur.Sync()
		s.last = time.Now()
	}
	mb := t.T / 60000 * 60000
	if mb != s.minB && len(s.minute) > 0 {
		s.writeRoll()
	}
	s.minB = mb
	lite := *t
	lite.Apps, lite.Conns, lite.Hit, lite.Cores = nil, nil, nil, nil
	s.minute = append(s.minute, lite)
	return nil
}

func (s *Store) writeRoll() {
	r := MergeTicks(s.minute)
	r.T = s.minB
	s.minute = s.minute[:0]
	f, err := os.OpenFile(s.rollPath(r.T), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return
	}
	defer f.Close()
	j, _ := json.Marshal(r)
	f.Write(append(j, '\n'))
}

// Close writes what is left and waits for the last block to be packed, so that
// nothing touches the folder afterwards.
func (s *Store) Close() {
	defer s.packing.Wait()
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.minute) > 0 {
		s.writeRoll()
	}
	if s.cur != nil {
		s.cur.Sync()
		s.cur.Close()
		s.cur = nil
	}
}

func Compress(p string) {
	in, err := os.Open(p)
	if err != nil {
		return
	}
	out, err := os.Create(p + ".tmp")
	if err != nil {
		in.Close()
		return
	}
	z, _ := gzip.NewWriterLevel(out, 6)
	_, err = io.Copy(z, in)
	if e := z.Close(); err == nil {
		err = e
	}
	if e := out.Close(); err == nil {
		err = e
	}
	in.Close()
	if err != nil {
		os.Remove(p + ".tmp")
		return
	}
	if os.Rename(p+".tmp", p+".gz") == nil {
		os.Remove(p)
	}
}

// CompressLeftovers packs blocks that an earlier run left open.
func (s *Store) CompressLeftovers(now int64) {
	files, _ := filepath.Glob(filepath.Join(s.Dir, "raw", "*", "*.jsonl"))
	cur := s.blockPath(blockOf(now))
	for _, f := range files {
		if f != cur {
			Compress(f)
		}
	}
}

// ReadTicks goes through a file one second at a time. t is reused for the next
// second, so whoever wants to keep it has to copy it.
func ReadTicks(p string, fn func(t *model.Tick)) {
	var r io.Reader
	f, err := os.Open(p)
	if err != nil {
		f, err = os.Open(p + ".gz")
		if err != nil {
			return
		}
		defer f.Close()
		z, err := gzip.NewReader(f)
		if err != nil {
			return
		}
		r = z
	} else {
		defer f.Close()
		r = f
	}
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 64<<10), 4<<20)
	var t model.Tick
	for sc.Scan() {
		apps, conns := t.Apps[:cap(t.Apps)], t.Conns[:cap(t.Conns)]
		clear(apps)
		clear(conns)
		t = model.Tick{Apps: apps[:0], Conns: conns[:0]}
		if json.Unmarshal(sc.Bytes(), &t) == nil && t.T > 0 {
			fn(&t)
		}
	}
}

// block returns one five-minute block, packed. The last two that were looked
// at stay around for a minute, since stepping through a moment comes back to
// the same ones over and over.
func (s *Store) block(b int64) *pack {
	s.mu.Lock()
	done := s.cur == nil || b != s.curB // the one being written still grows
	for i := range s.past {
		if o := &s.past[i]; o.p != nil && o.b == b && done {
			o.used = time.Now()
			s.mu.Unlock()
			return o.p
		}
	}
	s.mu.Unlock()
	p := &pack{}
	ReadTicks(s.blockPath(b), p.add)
	p.close()
	if done {
		s.mu.Lock()
		i := 0
		if s.past[1].used.Before(s.past[0].used) {
			i = 1
		}
		s.past[i] = pastBlock{b, p, time.Now()}
		s.mu.Unlock()
	}
	return p
}

// Rest lets go of blocks nobody has looked at for a minute.
func (s *Store) Rest() {
	s.mu.Lock()
	for i := range s.past {
		if s.past[i].p != nil && time.Since(s.past[i].used) > time.Minute {
			s.past[i] = pastBlock{}
		}
	}
	s.mu.Unlock()
}

// Each goes over the recorded seconds in a span, oldest first. t is reused.
func (s *Store) Each(from, to int64, fn func(t *model.Tick)) {
	var t model.Tick
	for b := blockOf(from); b <= to; b += blockMs {
		if to-from <= 2*blockMs {
			s.block(b).each(from, to, &t, fn)
			continue
		}
		ReadTicks(s.blockPath(b), func(t *model.Tick) {
			if t.T >= from && t.T <= to {
				fn(t)
			}
		})
	}
}

func (s *Store) Roll(from, to int64) []model.Tick {
	var out []model.Tick
	const day = 86400000
	for d := from / day * day; d <= to; d += day {
		ReadTicks(s.rollPath(d), func(t *model.Tick) {
			if t.T >= from-60000 && t.T <= to {
				l := *t
				l.Apps, l.Conns = nil, nil
				out = append(out, l)
			}
		})
	}
	return out
}

// Last finds the newest recorded second.
func (s *Store) Last() *model.Tick {
	files, _ := filepath.Glob(filepath.Join(s.Dir, "raw", "*", "*"))
	sort.Strings(files)
	for i := len(files) - 1; i >= 0 && i >= len(files)-4; i-- {
		if strings.HasSuffix(files[i], ".tmp") {
			continue
		}
		var last *model.Tick
		ReadTicks(strings.TrimSuffix(files[i], ".gz"), func(t *model.Tick) {
			c := t.Full()
			last = &c
		})
		if last != nil {
			return last
		}
	}
	return nil
}

func (s *Store) Oldest() int64 {
	files, _ := filepath.Glob(filepath.Join(s.Dir, "roll", "*.jsonl"))
	sort.Strings(files)
	if len(files) == 0 {
		return 0
	}
	var first int64
	ReadTicks(files[0], func(t *model.Tick) {
		if first == 0 {
			first = t.T
		}
	})
	return first
}

// Prune drops recordings older than the chosen number of days.
func (s *Store) Prune(days int, now int64) {
	cut := time.UnixMilli(now).UTC().AddDate(0, 0, -days).Format("20060102")
	dirs, _ := os.ReadDir(filepath.Join(s.Dir, "raw"))
	for _, d := range dirs {
		if len(d.Name()) == 8 && d.Name() < cut {
			os.RemoveAll(filepath.Join(s.Dir, "raw", d.Name()))
		}
	}
	rolls, _ := os.ReadDir(filepath.Join(s.Dir, "roll"))
	cut30 := time.UnixMilli(now).UTC().AddDate(0, 0, -max(days, 30)).Format("20060102")
	for _, d := range rolls {
		if n := strings.TrimSuffix(d.Name(), ".jsonl"); len(n) == 8 && n < cut30 {
			os.Remove(filepath.Join(s.Dir, "roll", d.Name()))
		}
	}
}

// Shrink takes away the oldest seconds until the folder fits. The last two hours
// always stay, and so does everything that's small: lag, flags and history.
func (s *Store) Shrink(most, now int64) (gone int) {
	over := s.Size() - most
	if over <= 0 {
		return
	}
	files, _ := filepath.Glob(filepath.Join(s.Dir, "raw", "*", "*"))
	sort.Strings(files) // named by day and time, so oldest first
	for _, f := range files {
		i, err := os.Stat(f)
		if over <= 0 || err == nil && i.ModTime().UnixMilli() > now-2*3600_000 {
			break
		}
		if err == nil && os.Remove(f) == nil {
			over -= i.Size()
			gone++
			os.Remove(filepath.Dir(f)) // only works once it's empty
		}
	}
	return
}

func (s *Store) Size() int64 {
	var n int64
	filepath.WalkDir(s.Dir, func(_ string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			if i, e := d.Info(); e == nil {
				n += i.Size()
			}
		}
		return nil
	})
	return n
}

func (s *Store) LoadJSON(name string, v any) bool {
	b, err := os.ReadFile(filepath.Join(s.Dir, name))
	return err == nil && json.Unmarshal(b, v) == nil
}

func (s *Store) SaveJSON(name string, v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	p := filepath.Join(s.Dir, name)
	if err := os.WriteFile(p+".tmp", b, 0o644); err != nil {
		return err
	}
	return os.Rename(p+".tmp", p)
}

// Fold turns several seconds into one point: averages for load, the worst
// value for anything that shows up as lag.
type Fold struct {
	o             model.Tick
	N, fpsN, clkN float32
}

func (f *Fold) Add(t *model.Tick) {
	o := &f.o
	if f.N == 0 {
		*o = model.Tick{T: t.T, PG: -2, PN: -2}
	}
	f.N++
	mx := func(a *float32, b float32) {
		if b > *a {
			*a = b
		}
	}
	o.CPU += t.CPU
	mx(&o.CPUp, t.CPUp)
	mx(&o.Core, t.Core)
	if t.Clk > 0 {
		o.Clk += t.Clk
		f.clkN++
	}
	mx(&o.CpuT, t.CpuT)
	o.Dpc += t.Dpc
	if t.DpcMs > o.DpcMs {
		o.DpcMs, o.DpcDrv = t.DpcMs, t.DpcDrv
	}
	mx(&o.Stall, t.Stall)
	o.GPU += t.GPU
	mx(&o.GpuT, t.GpuT)
	o.GpuW += t.GpuW
	o.CpuW += t.CpuW
	o.CpuE = o.CpuE || t.CpuE
	mx(&o.GpuMz, t.GpuMz)
	if t.GpuTh == "heat" || o.GpuTh == "" {
		o.GpuTh = t.GpuTh
	}
	mx(&o.VMem, t.VMem)
	mx(&o.VTot, t.VTot)
	mx(&o.Mem, t.Mem)
	mx(&o.MTot, t.MTot)
	mx(&o.Com, t.Com)
	mx(&o.CTot, t.CTot)
	mx(&o.HF, t.HF)
	o.DR += t.DR
	o.DW += t.DW
	o.DAct += t.DAct
	if t.DLat > o.DLat {
		o.DLat, o.DNam = t.DLat, t.DNam
	}
	o.DrvT = hotter(o.DrvT, t.DrvT)
	o.NI += t.NI
	o.NO += t.NO
	worst := func(a *float32, b float32) {
		if b == -1 || (*a != -1 && b > *a) {
			*a = b
		}
	}
	worst(&o.PG, t.PG)
	worst(&o.PN, t.Inet())
	if t.Fg != "" {
		o.Fg = t.Fg
	}
	o.Hung = o.Hung || t.Hung
	if t.FPS > 0 {
		o.Game = t.Game
		o.FPS += t.FPS
		o.FMed += t.FMed
		mx(&o.FMax, t.FMax)
		f.fpsN++
	}
}

// hotter keeps the highest temperature of every drive. The lists belong to the
// seconds they came from, so a change is made in a copy.
func hotter(a, b []model.DriveT) []model.DriveT {
	if len(a) == 0 {
		return b
	}
	own := false
	for _, x := range b {
		i := slices.IndexFunc(a, func(y model.DriveT) bool { return y.N == x.N })
		if i >= 0 && a[i].C >= x.C {
			continue
		}
		if !own {
			a, own = slices.Clone(a), true
		}
		if i < 0 {
			a = append(a, x)
		} else {
			a[i].C = x.C
		}
	}
	return a
}

func (f *Fold) Done() model.Tick {
	if f.N == 0 {
		return model.Tick{}
	}
	o := f.o
	for _, v := range []*float32{&o.CPU, &o.Dpc, &o.GPU, &o.GpuW, &o.CpuW, &o.DR, &o.DW, &o.DAct, &o.NI, &o.NO} {
		*v /= f.N
	}
	if f.fpsN > 0 {
		o.FPS /= f.fpsN
		o.FMed /= f.fpsN
	}
	if f.clkN > 0 {
		o.Clk /= f.clkN
	}
	return o
}

func MergeTicks(v []model.Tick) model.Tick {
	var f Fold
	for i := range v {
		f.Add(&v[i])
	}
	return f.Done()
}

// Bucket reduces a list to at most n points.
func Bucket(v []model.Tick, from, to int64, n int) []model.Tick {
	if len(v) <= n || n <= 0 {
		for i := range v {
			v[i].Apps, v[i].Conns, v[i].Cores = nil, nil, nil
		}
		return v
	}
	w := (to - from + int64(n) - 1) / int64(n)
	if w < 1000 {
		w = 1000
	}
	var out []model.Tick
	for i := 0; i < len(v); {
		b := (v[i].T - from) / w
		j := i
		for j < len(v) && (v[j].T-from)/w == b {
			j++
		}
		out = append(out, MergeTicks(v[i:j]))
		i = j
	}
	return out
}
