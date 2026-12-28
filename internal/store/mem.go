package store

import (
	"runtime/debug"
	"runtime/metrics"
	"time"
)

// GiveBack returns memory that a look at the past needed, and that nothing
// needs any more. Go would hold on to most of it in case it's wanted again.
// A monitor should be as small as it can be whenever nobody is asking it things.
//
// This frees memory for real. The trick of pushing a program's pages out to
// make its number look small isn't used, because reading them back in is
// exactly the kind of hitch LookyLook exists to find.
func GiveBack(stop <-chan struct{}) {
	m := []metrics.Sample{{Name: "/memory/classes/heap/free:bytes"}, {Name: "/memory/classes/heap/objects:bytes"}, {Name: "/gc/heap/live:bytes"}, {Name: "/memory/classes/heap/unused:bytes"}}
	t := time.NewTicker(5 * time.Second)
	defer t.Stop()
	var last time.Time
	var need uint64 // what LookyLook really needs, as far as is known
	for {
		select {
		case <-stop:
			return
		case <-t.C:
		}
		metrics.Read(m)
		if tooMuch(m[0].Value.Uint64()+m[1].Value.Uint64()+m[3].Value.Uint64(), m[2].Value.Uint64(), &need) && time.Since(last) > 20*time.Second {
			debug.FreeOSMemory()
			last = time.Now()
			metrics.Read(m)
			need = m[2].Value.Uint64()
		}
	}
}

// tooMuch says whether held, all memory in use or kept ready, is worth tidying.
// live is what the last cleanup found in use. When that cleanup ran in the middle
// of a big question it counts the whole answer, so the lowest one seen decides.
func tooMuch(held, live uint64, need *uint64) bool {
	if live > 0 && (*need == 0 || live < *need) {
		*need = live
	}
	return *need > 0 && held > *need+max(8<<20, *need)
}
