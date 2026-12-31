package detect

import (
	"math"
	"slices"
)

// Trouble that returns on a steady interval has a timer behind it, and a timer
// belongs to something. Finding the interval is the easy half. The hard half is
// not finding one in things that merely happen often, so a beat has to be about
// as unlikely by chance as winning a lottery.

const (
	BeatMin   = 4   // seconds; anything faster is one long trouble
	BeatMax   = 600 // seconds
	beatTimes = 6   // times it has to come back
	beatLong  = 120 // seconds it has to go on for
	beatShare = .8  // of the times it was due, it has to have come
	beatOdds  = 1e-9
)

// Beat is a steady interval in a list of times. All times are in seconds.
type Beat struct {
	Every float64
	Hits  []int64 // oldest first
}

// FindBeat looks for a steady interval that is still going on at the end of a
// list of times, which must be in order.
func FindBeat(at []int64) (best Beat, ok bool) {
	odds := beatOdds
	for a := len(at) - 1; a >= max(0, len(at)-3); a-- { // the last one or two may be strays
		tried := map[int64]bool{}
		for i := a; i > max(0, a-12); i-- {
			for j := i - 1; j >= max(0, i-4); j-- {
				p := at[i] - at[j]
				if p < BeatMin || p > BeatMax || tried[p] {
					continue
				}
				tried[p] = true
				if b, o := follow(at[:a+1], float64(p)); o < odds {
					best, odds, ok = b, o, true
				}
			}
		}
	}
	return
}

// follow goes back from the last time in steps of p, and says how likely it is
// to find that many by chance.
func follow(at []int64, p float64) (Beat, float64) {
	last := at[len(at)-1]
	hits, pos := []int64{last}, float64(last)
	n, due, seen, missed, every := len(at)-1, 0, 0, 0, p
	slack := max(1, p/60) // timers drift, and times are whole seconds
	for missed < 3 {
		pos -= every
		if pos < float64(at[0])-slack {
			break
		}
		due++
		for n > 0 && float64(at[n-1]) > pos+slack {
			n--
		}
		near := -1
		for k := n - 1; k >= 0 && float64(at[k]) >= pos-slack; k-- {
			if near < 0 || math.Abs(float64(at[k])-pos) < math.Abs(float64(at[near])-pos) {
				near = k
			}
		}
		if near < 0 || at[near] == hits[len(hits)-1] {
			missed++
			continue
		}
		missed, seen = 0, due
		hits = append(hits, at[near])
		pos = float64(at[near])
		if every = float64(last-at[near]) / float64(due); len(hits) > 3 { // steadier than any single time
			pos = float64(last) - every*float64(due)
			if math.Abs(pos-float64(at[near])) > slack {
				pos = float64(at[near])
			}
		}
	}
	first, got := hits[len(hits)-1], len(hits)-1
	length := float64(last - first)
	if len(hits) < beatTimes || length < beatLong || float64(got) < beatShare*float64(seen) {
		return Beat{}, 1
	}
	from, _ := slices.BinarySearch(at, first)
	all := len(at) - from
	if 4*(all-len(hits)) > all { // too much else going on for the beat to be the story
		return Beat{}, 1
	}
	// the chance that times thrown down at random land where they were due
	hit := 1 - math.Exp(-float64(all)/length*(2*slack+1))
	odds := 0.0
	for k := got; k <= seen; k++ {
		a, _ := math.Lgamma(float64(seen + 1))
		b, _ := math.Lgamma(float64(k + 1))
		c, _ := math.Lgamma(float64(seen - k + 1))
		odds += math.Exp(a - b - c + float64(k)*math.Log(hit) + float64(seen-k)*math.Log(1-hit))
	}
	slices.Reverse(hits)
	return Beat{Every: length / float64(seen), Hits: hits}, odds
}
