package main

import (
	"fmt"
	"hash/fnv"
	"math"
	"sort"
	"strings"
)

func hashID(s string) string {
	h := fnv.New64a()
	h.Write([]byte(strings.ToLower(s)))
	return fmt.Sprintf("%012x", h.Sum64()&0xffffffffffff)
}

func r1(v float32) float32 { return float32(math.Round(float64(v)*10) / 10) }
func r0(v float32) float32 { return float32(math.Round(float64(v))) }

func fmtBytes(v float64) string {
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

func fmtMs(ms float64) string {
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

func median(v []float32) float32 {
	if len(v) == 0 {
		return 0
	}
	c := append([]float32(nil), v...)
	sort.Slice(c, func(i, j int) bool { return c[i] < c[j] })
	return c[len(c)/2]
}

func clamp(v, lo, hi float64) float64 { return math.Max(lo, math.Min(hi, v)) }

func plural(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return fmt.Sprintf("%d %s", n, many)
}

func fmtMB(m float32) string {
	if m >= 1000 {
		return fmt.Sprintf("%.1f GB", m/1024)
	}
	return fmt.Sprintf("%.0f MB", m)
}
