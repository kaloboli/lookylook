package store

import (
	"encoding/binary"
	"math"

	"lookylook/internal/model"
)

// The last quarter of an hour stays in memory, every program and connection
// included, because that is what gets looked at. Written out as ordinary
// values it took 20 MB on a busy PC. Packed, the same seconds take about 2 MB,
// and every number comes back exactly as it went in.

const packSecs = 60

// pack is a run of seconds. The readings of the PC as a whole stay as they
// are; what each program and connection did is written into data.
type pack struct {
	ticks []model.Tick
	at    []uint32 // where each second begins in data
	data  []byte
	names []string
	ix    map[string]uint64 // only while seconds are still being added
}

// num writes a reading. Nearly all of them are whole or have one decimal, and
// fit in two or three bytes that way. Anything else is written in full.
func num(b []byte, v float32) []byte {
	if k := math.Round(float64(v) * 10); k >= 0 && k < 1<<30 && float32(k)/10 == v && !(v == 0 && math.Signbit(float64(v))) {
		return binary.AppendUvarint(b, uint64(k)<<1)
	}
	b = append(b, 1)
	return binary.LittleEndian.AppendUint32(b, math.Float32bits(v))
}

type unpacker struct {
	b []byte
}

func (u *unpacker) uint() uint64 {
	v, n := binary.Uvarint(u.b)
	if n <= 0 {
		u.b = nil
		return 0
	}
	u.b = u.b[n:]
	return v
}

func (u *unpacker) num() float32 {
	k := u.uint()
	if k&1 == 0 {
		return float32(float64(k>>1)) / 10
	}
	if len(u.b) < 4 {
		u.b = nil
		return 0
	}
	v := math.Float32frombits(binary.LittleEndian.Uint32(u.b))
	u.b = u.b[4:]
	return v
}

func (p *pack) name(s string) uint64 {
	i, ok := p.ix[s]
	if !ok {
		i = uint64(len(p.names))
		p.ix[s] = i
		p.names = append(p.names, s)
	}
	return i
}

func fieldsOf(a *model.AppS) [12]*float32 {
	return [12]*float32{&a.C, &a.P, &a.G, &a.V, &a.M, &a.R, &a.W, &a.L, &a.I, &a.O, &a.HF, &a.E}
}

func (p *pack) add(t *model.Tick) {
	if p.ix == nil {
		p.ix = map[string]uint64{}
	}
	b := p.data
	p.at = append(p.at, uint32(len(b)))
	b = binary.AppendUvarint(b, uint64(len(t.Apps)))
	for i := range t.Apps {
		a := &t.Apps[i]
		var has uint64
		f := fieldsOf(a)
		for j, v := range f {
			if *v != 0 {
				has |= 1 << j
			}
		}
		if a.S {
			has |= 1 << 12
		}
		if a.N != 0 {
			has |= 1 << 13
		}
		b = binary.AppendUvarint(b, p.name(a.K))
		b = binary.AppendUvarint(b, has)
		if a.N != 0 {
			b = binary.AppendUvarint(b, uint64(a.N))
		}
		for _, v := range f {
			if *v != 0 {
				b = num(b, *v)
			}
		}
	}
	b = binary.AppendUvarint(b, uint64(len(t.Conns)))
	for i := range t.Conns {
		c := &t.Conns[i]
		for _, s := range [4]string{c.K, c.H, c.A, c.S} {
			b = binary.AppendUvarint(b, p.name(s))
		}
		v := uint64(c.P) << 1
		if c.U {
			v |= 1
		}
		b = binary.AppendUvarint(b, v)
		b = num(num(num(b, c.I), c.O), c.RT)
	}
	p.data = b
	l := *t
	l.Apps, l.Conns = nil, nil
	p.ticks = append(p.ticks, l)
}

// close lets go of everything that was only needed for adding.
func (p *pack) close() {
	p.ix = nil
	p.data = append(make([]byte, 0, len(p.data)), p.data...)
	p.names = append(make([]string, 0, len(p.names)), p.names...)
	p.ticks = append(make([]model.Tick, 0, len(p.ticks)), p.ticks...)
	p.at = append(make([]uint32, 0, len(p.at)), p.at...)
}

// get writes second i into t, reusing whatever room t already has.
func (p *pack) get(i int, t *model.Tick) {
	apps, conns := t.Apps[:0], t.Conns[:0]
	*t = p.ticks[i]
	u := unpacker{p.data[p.at[i]:]}
	for n := u.uint(); n > 0 && len(u.b) > 0; n-- {
		a := model.AppS{K: p.names[u.uint()]}
		has := u.uint()
		if has>>13&1 == 1 {
			a.N = int(u.uint())
		}
		a.S = has>>12&1 == 1
		for j, v := range fieldsOf(&a) {
			if has>>j&1 == 1 {
				*v = u.num()
			}
		}
		apps = append(apps, a)
	}
	for n := u.uint(); n > 0 && len(u.b) > 0; n-- {
		c := model.ConnS{K: p.names[u.uint()], H: p.names[u.uint()], A: p.names[u.uint()], S: p.names[u.uint()]}
		v := u.uint()
		c.P, c.U = uint16(v>>1), v&1 == 1
		c.I, c.O, c.RT = u.num(), u.num(), u.num()
		conns = append(conns, c)
	}
	if len(apps) > 0 {
		t.Apps = apps
	}
	if len(conns) > 0 {
		t.Conns = conns
	}
}

func (p *pack) size() int { return len(p.data) + len(p.ticks)*360 + len(p.names)*32 }

// Recent is the last fifteen to sixteen minutes.
type Recent struct {
	packs []*pack
	Last  model.Tick // the newest second, in full
}

const keepPacks = 16

func (m *Recent) Push(t *model.Tick) {
	n := len(m.packs)
	if n == 0 || len(m.packs[n-1].ticks) >= packSecs {
		if n > 0 {
			m.packs[n-1].close()
		}
		m.packs = append(m.packs, &pack{})
		if n++; n > keepPacks {
			m.packs[0] = nil
			m.packs = append(m.packs[:0], m.packs[1:]...)
			n--
		}
	}
	m.packs[n-1].add(t)
	m.Last = *t
}

func (m *Recent) Empty() bool { return len(m.packs) == 0 }

// Covers reports whether everything from this moment on is still in memory.
func (m *Recent) Covers(from int64) bool {
	return len(m.packs) > 0 && m.First() <= from
}

// First is the oldest moment still in memory, which must not be empty.
func (m *Recent) First() int64 { return m.packs[0].ticks[0].T }

// Base goes over the readings of the PC as a whole, oldest first. t must not be kept.
func (m *Recent) Base(fn func(t *model.Tick)) {
	for _, p := range m.packs {
		for i := range p.ticks {
			fn(&p.ticks[i])
		}
	}
}

// Each goes over the seconds in a span with everything in them. t is reused
// for the next second, so whoever wants to keep it has to copy it.
func (m *Recent) Each(from, to int64, fn func(t *model.Tick)) {
	var t model.Tick
	for _, p := range m.packs {
		p.each(from, to, &t, fn)
	}
}

func (p *pack) each(from, to int64, t *model.Tick, fn func(t *model.Tick)) {
	if len(p.ticks) == 0 || p.ticks[0].T > to || p.ticks[len(p.ticks)-1].T < from {
		return
	}
	for i := range p.ticks {
		if v := p.ticks[i].T; v >= from && v <= to {
			p.get(i, t)
			fn(t)
		}
	}
}
