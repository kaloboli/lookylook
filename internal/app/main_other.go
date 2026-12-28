//go:build !windows

package app

import (
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"runtime"
	"runtime/debug"
	"runtime/pprof"
	"syscall"

	"lookylook/internal/demo"
	"lookylook/internal/home"
	"lookylook/internal/hub"
)

var keySealer sealer // the demo keeps a key in memory only

// The recorder itself needs Windows. Elsewhere only the demo runs, for development.
func Main() {
	dir := flag.String("dir", "demo-data", "where to keep recordings")
	hours := flag.Float64("hours", 1.5, "hours of demo history")
	flag.Bool("demo", true, "")
	flag.StringVar(&apiBase, "api", apiBase, "stand-in for the Claude API, for tests")
	flag.BoolVar(&home.DemoFound, "found", true, "start with the home network already known")
	flag.IntVar(&demo.Busy, "busy", 0, "extra quiet programs, to measure memory under a real load")
	flag.Parse()
	go memOnSignal()
	debug.SetGCPercent(50)
	h, err := hub.New(*dir, true)
	if err != nil {
		log.Fatal(err)
	}
	s, ln, err := NewServer(h)
	if err != nil {
		log.Fatal(err)
	}
	stop := make(chan struct{})
	go demo.New(h).Run(*hours, stop)
	go http.Serve(ln, s)
	fmt.Println(s.Link())
	c := make(chan os.Signal, 1)
	signal.Notify(c, os.Interrupt)
	<-c
	close(stop)
	h.Close()
}

// memOnSignal writes what is in memory to a file when asked with SIGUSR1.
func memOnSignal() {
	c := make(chan os.Signal, 1)
	signal.Notify(c, syscall.SIGUSR1)
	for range c {
		runtime.GC()
		var m runtime.MemStats
		runtime.ReadMemStats(&m)
		fmt.Printf("live %.1f MB, heap in use %.1f, heap kept from the system %.1f, stacks %.1f, runtime %.1f, goal %.1f, objects %d\n", float64(m.HeapAlloc)/1e6, float64(m.HeapInuse)/1e6, float64(m.HeapSys-m.HeapReleased)/1e6, float64(m.StackSys)/1e6, float64(m.MSpanSys+m.MCacheSys+m.GCSys+m.OtherSys+m.BuckHashSys)/1e6, float64(m.NextGC)/1e6, m.HeapObjects)
		if f, err := os.Create("/tmp/bb.heap"); err == nil {
			pprof.WriteHeapProfile(f)
			f.Close()
		}
	}
}
