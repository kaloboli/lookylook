package hub

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"

	"lookylook/internal/model"
)

// Archiving takes something off the lists without taking it off the record.
// Everything LookyLook works out (repeat offenders, tuning, the timeline) goes on
// counting it. What was archived comes back by itself only when it happens
// again: a lag moment is over for good, but a flag or a log entry can repeat.

// put remembers up to when each kind of Windows log entry was archived. The
// entries themselves belong to Windows and are read again at every start.
type put struct {
	mu sync.Mutex
	m  map[string]int64
	v  map[string]int // what the person called each kind of entry: 1 a real problem, -1 a false alarm
}

func (p *put) covers(key string, last int64) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return last <= p.m[key] || p.v[key] < 0
}

// Archive puts things away, or back. It returns the ones it found.
func (h *Hub) Archive(what string, ids []string, on bool, now int64) []string {
	var done []string
	switch what {
	case "lag":
		want := make(map[string]bool, len(ids))
		for _, id := range ids {
			want[id] = true
		}
		h.mu.Lock()
		for i, x := range h.incs {
			if want[x.ID] {
				c := *x // others may be reading the old one
				c.Arch = on
				h.incs[i], h.incDirty = &c, true
				done = append(done, c.ID)
			}
		}
		h.mu.Unlock()
	case "flag":
		done = h.fl.Archive(ids, on, now)
	case "finding":
		done = h.archiveFindings(ids, on, now)
	case "beat":
		done = h.archiveBeats(ids, on)
	case "event":
		last := map[string]int64{}
		groups, _ := h.ev.Groups()
		for _, g := range groups {
			last[g.Key] = g.Last
		}
		h.put.mu.Lock()
		for _, id := range ids {
			if t, ok := last[id]; ok {
				if on {
					h.put.m[id] = t
				} else {
					delete(h.put.m, id)
					if h.put.v[id] < 0 { // back on the list means it counts again
						delete(h.put.v, id)
					}
				}
				done = append(done, id)
			}
		}
		for k, t := range h.put.m { // Windows' log goes back a week here
			if t < now-30*86400_000 {
				delete(h.put.m, k)
			}
		}
		h.store.SaveJSON("archived.json", h.put.m)
		h.store.SaveJSON("logmarks.json", h.put.v)
		h.put.mu.Unlock()
	}
	if len(done) > 0 { // one message, however many there are
		h.Cast("arch", map[string]any{"what": what, "ids": done, "on": on})
	}
	return done
}

// ---------- the oldest lag moments ----------

const (
	oldDir   = "lag"
	incsMost = 3000 // kept in memory; what's older moves to files
	incsMove = 500
)

// retire writes moments to a packed file of their own, named by the first one's
// time, so that doing it twice after a crash gives the same file. A thousand
// take about 100 KB, so years of lag stay small.
func retire(dir string, list []*model.Incident) error {
	var b bytes.Buffer
	z := gzip.NewWriter(&b)
	enc := json.NewEncoder(z)
	for _, i := range list {
		if err := enc.Encode(i); err != nil {
			return err
		}
	}
	if err := z.Close(); err != nil {
		return err
	}
	os.MkdirAll(filepath.Join(dir, oldDir), 0o755)
	p := filepath.Join(dir, oldDir, fmt.Sprintf("%015d.jsonl.gz", list[0].T0))
	if err := os.WriteFile(p+".tmp", b.Bytes(), 0o644); err != nil {
		return err
	}
	return os.Rename(p+".tmp", p)
}

// retired reads the newest of them back. One damaged file costs only itself.
func retired(dir string, most int) (out []*model.Incident) {
	files, _ := filepath.Glob(filepath.Join(dir, oldDir, "*.gz"))
	sort.Strings(files)
	for n := len(files) - 1; n >= 0 && len(out) < most; n-- {
		b, err := os.ReadFile(files[n])
		if err != nil {
			continue
		}
		z, err := gzip.NewReader(bytes.NewReader(b))
		if err != nil {
			continue
		}
		var l []*model.Incident
		for dec := json.NewDecoder(z); ; {
			i := &model.Incident{}
			if dec.Decode(i) != nil {
				break
			}
			i.Arch, i.Old = true, true
			l = append(l, i)
		}
		out = append(l, out...)
	}
	return
}

// Lags is everything on record, for the Lag page.
func (h *Hub) Lags() []*model.Incident {
	old := retired(h.store.Dir, 5000)
	h.mu.RLock()
	defer h.mu.RUnlock()
	have := make(map[string]bool, len(h.incs))
	for _, i := range h.incs {
		have[i.ID] = true
	}
	out := make([]*model.Incident, 0, len(old)+len(h.incs))
	for _, i := range old {
		if !have[i.ID] {
			out = append(out, i)
		}
	}
	return append(out, h.incs...)
}

// trim keeps memory small by moving the oldest moments to a file. If the disk
// won't take them they stay, and it's tried again at the next one.
func (h *Hub) trim() {
	if len(h.incs) <= incsMost || time.Since(h.trimmed) < time.Minute {
		return
	}
	h.trimmed = time.Now()
	if retire(h.store.Dir, h.incs[:incsMove]) != nil {
		return
	}
	for _, o := range h.incs[:incsMove] {
		os.Remove(filepath.Join(h.store.Dir, "inc", o.ID+".json"))
	}
	h.incs = append([]*model.Incident(nil), h.incs[incsMove:]...)
}
