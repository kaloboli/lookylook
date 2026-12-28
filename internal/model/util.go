package model

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"hash/fnv"
	"math"
	"regexp"
	"slices"
	"sort"
	"strings"
)

func HashID(s string) string {
	h := fnv.New64a()
	h.Write([]byte(strings.ToLower(s)))
	return fmt.Sprintf("%012x", h.Sum64()&0xffffffffffff)
}

func R1(v float32) float32 { return float32(math.Round(float64(v)*10) / 10) }
func R0(v float32) float32 { return float32(math.Round(float64(v))) }

func FmtBytes(v float64) string {
	switch {
	case v >= 1e9:
		return fmt.Sprintf("%.1f GB", v/1e9)
	case v >= 1e7:
		return fmt.Sprintf("%.0f MB", v/1e6)
	case v >= 1e6:
		return fmt.Sprintf("%.1f MB", v/1e6)
	case v >= 1e3:
		return fmt.Sprintf("%.0f KB", v/1e3)
	}
	return fmt.Sprintf("%.0f B", v)
}

func FmtMs(ms float64) string {
	switch {
	case ms >= 60000:
		return fmt.Sprintf("%.0f min", ms/60000)
	case ms >= 10000:
		return fmt.Sprintf("%.0f s", ms/1000)
	case ms >= 1000:
		return fmt.Sprintf("%.1f s", ms/1000)
	case ms >= 10:
		return fmt.Sprintf("%.0f ms", ms)
	}
	return fmt.Sprintf("%.1f ms", ms)
}

func Median(v []float32) float32 {
	if len(v) == 0 {
		return 0
	}
	c := append([]float32(nil), v...)
	sort.Slice(c, func(i, j int) bool { return c[i] < c[j] })
	return c[len(c)/2]
}

func Clamp(v, lo, hi float64) float64 { return math.Max(lo, math.Min(hi, v)) }

func Plural(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return fmt.Sprintf("%d %s", n, many)
}

func FmtMB(m float32) string {
	if m >= 1000 {
		return fmt.Sprintf("%.1f GB", m/1024)
	}
	return fmt.Sprintf("%.0f MB", m)
}

func B2i(b bool) int {
	if b {
		return 1
	}
	return 0
}

func Clampf(v, lo, hi float32) float32 { return max(lo, min(hi, v)) }

func FirstNonEmpty(v ...string) string {
	for _, s := range v {
		if strings.TrimSpace(s) != "" {
			return s
		}
	}
	return ""
}

func UpFirst(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

func FirstOf(a, b string) string {
	if a != "" && !strings.HasPrefix(a, "Close it") {
		return a
	}
	return b
}

func Short(s string, n int) string {
	r := []rune(strings.TrimSpace(s))
	if len(r) > n {
		return string(r[:n]) + "…"
	}
	return string(r)
}

func RandHex(n int) string {
	b := make([]byte, n)
	rand.Read(b)
	return hex.EncodeToString(b)
}

var HexID = regexp.MustCompile(`^[0-9a-f]{12}$`)

// Mid is the middle one. It sorts v.
func Mid(v []float32) float32 {
	if len(v) == 0 {
		return 0
	}
	slices.Sort(v)
	return v[len(v)/2]
}
