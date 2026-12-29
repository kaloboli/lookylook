package record

import (
	"net"
	"testing"
	"time"
)

func listen(t *testing.T, serve func(net.Conn)) string {
	l, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close() })
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			go serve(c)
		}
	}()
	return l.Addr().String()
}

func TestReach(t *testing.T) {
	answers := listen(t, func(c net.Conn) {
		b := make([]byte, 2000)
		c.Read(b)
		time.Sleep(20 * time.Millisecond)
		c.Write([]byte{21, 3, 3, 0, 2, 2, 40}) // any answer will do
		c.Close()
	})
	mute := listen(t, func(c net.Conn) { time.Sleep(3 * time.Second); c.Close() }) // opens, and then nothing, like a filter on this PC
	hangs := listen(t, func(c net.Conn) { c.Close() })
	if ms, by := reachAny(time.Second, mute, hangs, answers); by != answers || ms <= 0 || ms > 500 {
		t.Fatalf("%.1f ms from %q", ms, by)
	}
	t0 := time.Now()
	if ms, by := reachAny(300*time.Millisecond, mute, hangs); ms != -1 || by != "" {
		t.Fatalf("%.1f ms from %q, which never answered", ms, by)
	}
	if d := time.Since(t0); d > 900*time.Millisecond {
		t.Fatalf("took %s", d)
	}
}

func TestTrip(t *testing.T) {
	for _, c := range []struct {
		open, answer time.Duration
		want         float32
	}{{12 * time.Millisecond, 30 * time.Millisecond, 12}, {200 * time.Microsecond, 20 * time.Millisecond, 20}, {0, 0, .1}} {
		if got := trip(c.open, c.answer); got != c.want {
			t.Errorf("opened in %s, answered in %s: %.1f ms, not %.1f", c.open, c.answer, got, c.want)
		}
	}
}

func TestPace(t *testing.T) {
	// One ping in twenty is answered, and connections always work.
	var p pace
	at := int64(0)
	for i := 0; i < 30; i++ {
		if at += 1000; p.slow(at) {
			break
		}
		p.saw(i%20 == 0, true, at)
	}
	if !p.slow(at) || at > 15_000 {
		t.Fatalf("still asking every second after %d s", at/1000)
	}
	// It gives every second another chance later on.
	if p.slow(at + slowFor + 1000) {
		t.Fatal("never tries again")
	}
	// The line really goes: back to every second at once.
	if p.saw(false, false, at); p.slow(at) {
		t.Fatal("still slow in an outage")
	}
	for i := 0; i < 60; i++ {
		at += 1000
		if p.saw(false, false, at); p.slow(at) {
			t.Fatal("went slow during an outage")
		}
	}
	// Ordinary loss that hits both alike is worth every second too.
	p = pace{}
	for i := 0; i < 600; i++ {
		at += 1000
		if p.saw(i%3 != 0, i%4 != 0, at); p.slow(at) {
			t.Fatal("went slow on a bad line")
		}
	}
}
