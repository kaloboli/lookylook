package browser

import (
	"time"

	"lookylook/internal/hub"
)

// Demo shows a shopping helper that copies pages, among well-behaved ones.
func Demo(h *hub.Hub) *Watch {
	w := &Watch{h: h, tell: map[string]bool{}, had: map[string]*Ext{}, found: true, at: time.Now()}
	now := time.Now().UnixMilli()
	w.exts = []*Ext{
		{ID: "shop", Name: "Bargain finder", Ver: "2.4.1", On: true, Reach: "every"},
		{ID: "ads", Name: "Ad blocker", Ver: "1.71.0", On: true, Reach: "every", Many: true},
		{ID: "pass", Name: "Password keeper", Ver: "2026.11.2", On: true, Reach: "every"},
		{ID: "tabs", Name: "Tab groups", Ver: "5.0", On: true, Reach: "none"},
		{ID: "video", Name: "Video speed", Ver: "0.9", On: false, Reach: "some"},
	}
	day := now - 86400_000
	w.k = kept{Key: "demo", Ver: "0.1.0", Seen: now + 1e12, Rows: []*Row{
		{X: "shop", Name: "Bargain finder", To: "bargain.example", First: day, Last: now - 40_000, N: 212, Up: 11_400_000, What: "pages", Sites: 31, Open: 34, Size: 52_000},
		{X: "shop", Name: "Bargain finder", To: "metrics.example", First: day, Last: now - 40_000, N: 230, Up: 74_000, What: "follows", Sites: 29, Open: 34, Size: 320},
		{X: "ads", Name: "Ad blocker", To: "lists.example", First: day, Last: now - 7200_000, N: 9, What: "quiet"},
		{X: "pass", Name: "Password keeper", To: "vault.example", First: day, Last: now - 300_000, N: 48, Up: 61_000, Live: 1, What: "quiet"},
	}}
	for _, r := range w.k.Rows {
		r.describe()
	}
	return w
}
