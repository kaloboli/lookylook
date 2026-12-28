package hub

import (
	"math"
	"os"
	"path/filepath"
	"slices"
	"time"

	"lookylook/internal/detect"
	"lookylook/internal/model"
)

// Rejudge goes over the connection trouble of the past week with the rules of
// today, so that "same cause 8 times" counts like with like.
func (h *Hub) Rejudge(now int64) {
	type span struct{ a, b int64 }
	var spans []span
	h.mu.RLock()
	for _, i := range h.incs {
		if i.Kind != "net" || i.V >= 2 {
			continue
		}
		if n := len(spans); n > 0 && i.T0-spans[n-1].b < 3*detect.JoinGap {
			spans[n-1].b = max(spans[n-1].b, i.T1)
		} else {
			spans = append(spans, span{i.T0, i.T1})
		}
	}
	h.mu.RUnlock()
	if len(spans) == 0 {
		return
	}
	top := 0.0
	for _, t := range h.store.Roll(now-7*86400_000, now) {
		top = math.Max(top, float64(t.NI+t.NO))
	}
	for _, s := range spans {
		var found []*model.Incident
		d := detect.New()
		d.Name, d.Info, d.MaxNet = h.AppName, h.App, top
		d.Emit = func(in *model.Incident) {
			if in.Open || in.Kind != "net" {
				return
			}
			c := *in
			found = append(found, &c)
		}
		secs := 0
		h.store.Each(s.a-5*60_000, s.b+detect.JoinGap+10_000, func(t *model.Tick) {
			if t.T >= s.a-detect.OpenAhead {
				secs++
			}
			d.Push(t)
		})
		d.CloseNet()
		h.replaceNet(s.a, s.b, found, secs > 0)
		time.Sleep(20 * time.Millisecond) // stay out of the way
	}
	h.Flush()
}

// replaceNet swaps the old verdicts in a stretch for the new ones. Where the
// seconds are gone, the old event stays but no longer counts as "the same".
func (h *Hub) replaceNet(a, b int64, found []*model.Incident, have bool) {
	found = slices.DeleteFunc(found, func(i *model.Incident) bool { return i.T1 < a-detect.JoinGap || i.T0 > b+detect.JoinGap })
	h.mu.Lock()
	votes := map[string]int{}
	var gone []string
	keep := h.incs[:0:0]
	for _, i := range h.incs {
		if i.Kind != "net" || i.V >= 2 || i.T0 < a || i.T0 > b {
			keep = append(keep, i)
			continue
		}
		if !have {
			c := *i
			c.V, c.Sig = 2, c.Sig+"|before"
			keep = append(keep, &c)
			continue
		}
		if i.Vote != 0 && len(i.Causes) > 0 {
			votes[i.Causes[0].Kind] = i.Vote
		}
		gone = append(gone, i.ID)
	}
	for _, f := range found {
		if have && !slices.ContainsFunc(keep, func(k *model.Incident) bool { return k.ID == f.ID }) {
			f.Vote = votes[f.Causes[0].Kind] // a yes or no to a verdict that still stands
			keep = append(keep, f)
		}
	}
	slices.SortStableFunc(keep, func(x, y *model.Incident) int { return int(model.Clamp(float64(x.T0-y.T0), -1, 1)) })
	h.incs, h.incDirty = keep, true
	h.mu.Unlock()
	for _, id := range gone {
		os.Remove(filepath.Join(h.store.Dir, "inc", id+".json"))
		h.Cast("drop", id)
	}
	if have {
		for _, f := range found {
			h.Cast("incident", f)
		}
	}
}
