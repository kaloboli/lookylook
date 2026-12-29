package record

import (
	"context"
	"crypto/tls"
	"io"
	"math/bits"
	"net"
	"time"

	"lookylook/internal/model"
)

// A lost ping says that nobody answered a ping, not that the internet is gone.
// Routers, providers and VPNs all drop pings when they feel like it. Whether
// anything else gets through is settled by an ordinary secure connection, the
// kind every website uses.

// once lets the first answer through and then hangs up, so that a check costs a
// few packets and not a whole certificate.
type once struct {
	net.Conn
	heard time.Time
}

func (o *once) Read(b []byte) (int, error) {
	if !o.heard.IsZero() {
		return 0, io.EOF
	}
	n, err := o.Conn.Read(b)
	if n > 0 {
		o.heard = time.Now()
	}
	return n, err
}

// reach says how long addr took to answer, in ms, or -1. A connection that only
// opens isn't enough: virus scanners and VPNs on the PC itself can open one
// while the line is dead. The far end has to say something back.
func reach(ctx context.Context, addr string) float32 {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		return -1
	}
	t0 := time.Now()
	c, err := (&net.Dialer{}).DialContext(ctx, "tcp4", addr)
	if err != nil {
		return -1
	}
	opened := time.Now()
	defer c.Close()
	if t, ok := c.(*net.TCPConn); ok {
		t.SetLinger(0)
	}
	if end, ok := ctx.Deadline(); ok {
		c.SetDeadline(end)
	}
	stop := context.AfterFunc(ctx, func() { c.Close() })
	defer stop()
	o := &once{Conn: c}
	tls.Client(o, &tls.Config{ServerName: host}).Handshake() // it always fails: the first answer is all that's wanted
	if o.heard.IsZero() {
		return -1
	}
	return trip(opened.Sub(t0), o.heard.Sub(opened))
}

// trip is the time there and back in ms, like a ping's. Opening the connection
// takes one trip, unless something on this PC opened it: that takes no time, and
// then the answer is the real trip.
func trip(open, answer time.Duration) float32 {
	if open < time.Millisecond {
		open = answer
	}
	return max(model.R1(float32(open.Seconds()*1000)), .1)
}

// reachAny asks all of them at once and takes the first answer.
func reachAny(wait time.Duration, addrs ...string) (ms float32, by string) {
	ctx, stop := context.WithTimeout(context.Background(), wait)
	defer stop()
	type got struct {
		ms float32
		by string
	}
	ch := make(chan got, len(addrs))
	for _, a := range addrs {
		go func() { ch <- got{reach(ctx, a), a} }()
	}
	for range addrs {
		if g := <-ch; g.ms > 0 {
			return g.ms, g.by
		}
	}
	return -1, ""
}

// pace decides how often to ping. Once it's clear that pings go unanswered
// while connections work, asking every second is pointless, and it may be the
// very thing that keeps them from being answered.
type pace struct {
	lost, down uint32 // the last seconds in which both were asked, one bit each
	until      int64
}

const (
	paceSecs = 30
	slowStep = 5              // seconds between pings while they go unanswered
	slowFor  = 30 * 60 * 1000 // ms, then every second gets another chance
)

// saw takes in a second in which both a ping and something else were tried.
func (p *pace) saw(pinged, reached bool, now int64) {
	if !reached && p.slow(now) { // that may be real trouble, and then every second counts
		*p = pace{}
	}
	p.lost = p.lost<<1 | uint32(model.B2i(!pinged))
	p.down = p.down<<1 | uint32(model.B2i(!reached))
	const seen = 1<<paceSecs - 1
	if l := bits.OnesCount32(p.lost & seen); l >= 10 && 2*bits.OnesCount32(p.down&seen) <= l {
		*p = pace{until: now + slowFor}
	}
}

func (p *pace) slow(now int64) bool { return now < p.until }
