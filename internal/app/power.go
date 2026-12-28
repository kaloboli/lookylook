package app

import (
	"math"
	"regexp"
	"strconv"
	"strings"

	"lookylook/internal/model"
)

// Windows doesn't hand out processor power on every PC. When neither Windows nor
// AIDA64 reports it, it is worked out from the load and the most this kind of
// processor is built to draw, and shown as an estimate everywhere.

var (
	reRyzen = regexp.MustCompile(`(?i)Ryzen\s+(?:Threadripper\s+)?(?:PRO\s+)?(\d)\s+(?:PRO\s+)?(\d{4})\s*([A-Z0-9]*)`)
	reCore  = regexp.MustCompile(`(?i)i([3579])-(\d{4,5})([A-Z]*)`)
	reUltra = regexp.MustCompile(`(?i)Ultra\s+(\d)\s+(\d{3})([A-Z]*)`)
)

// cpuRange is roughly what a processor draws doing nothing and doing everything.
func cpuRange(name string) (idle, most float64) {
	if m := reRyzen.FindStringSubmatch(name); m != nil {
		tier, n, x := m[1], 0, strings.ToUpper(m[3])
		n, _ = strconv.Atoi(m[2])
		switch {
		case strings.HasPrefix(x, "HX"):
			return 8, 100
		case strings.HasPrefix(x, "H"):
			return 5, 54
		case strings.HasPrefix(x, "U") || strings.HasPrefix(x, "C"):
			return 3, 28
		case strings.HasPrefix(x, "G"):
			return 12, 88
		case strings.HasPrefix(x, "X3D"):
			return 25, 120
		case strings.HasPrefix(x, "X") && tier == "9" && n >= 7000:
			return 30, 200
		case strings.HasPrefix(x, "X") && n >= 9000:
			return 24, 88
		case strings.HasPrefix(x, "X"):
			return 25, 142
		}
		return 24, 88
	}
	if m := reCore.FindStringSubmatch(name); m != nil {
		x := strings.ToUpper(m[3])
		top := map[string]float64{"3": 89, "5": 148, "7": 200, "9": 219}[m[1]]
		switch {
		case strings.Contains(x, "HX"):
			return 8, 157
		case strings.Contains(x, "H"):
			return 5, 90
		case strings.Contains(x, "U") || strings.Contains(x, "P") || strings.Contains(x, "Y") || strings.Contains(x, "G"):
			return 3, 40
		case strings.Contains(x, "T"):
			return 8, 82
		case strings.Contains(x, "K"):
			return 14, map[string]float64{"5": 170, "7": 230, "9": 253}[m[1]]
		}
		return 10, top
	}
	if m := reUltra.FindStringSubmatch(name); m != nil {
		x := strings.ToUpper(m[3])
		switch {
		case strings.Contains(x, "K"):
			return 14, 220
		case strings.Contains(x, "H"):
			return 5, 80
		case strings.Contains(x, "U") || strings.Contains(x, "V"):
			return 3, 37
		}
		return 10, 150
	}
	return 15, 100
}

// guessWatts follows the usual shape: the first busy cores cost the most, because
// they run fastest.
func guessWatts(idle, most, load float64) float32 {
	return float32(idle + (most-idle)*math.Pow(model.Clamp(load, 0, 100)/100, .65))
}
