package hub

import (
	"fmt"
	"testing"

	"lookylook/internal/know"
	"lookylook/internal/model"
)

// A row without a name has to say which addresses are behind it, in seconds, in
// minutes and in hours, and the parts have to add up to the whole.
func TestAddressesWithoutAName(t *testing.T) {
	h, err := New(t.TempDir(), true)
	if err != nil {
		t.Fatal(err)
	}
	defer h.Close()
	t0 := int64(1_800_000_000_000)
	for i := int64(0); i < 7300; i++ {
		h.Push(&model.Tick{T: t0 + i*1000, PG: 1, PN: 20, Apps: []model.AppS{{K: "aa", N: 1, C: 5, M: 200, I: 1500, O: 100}}, Conns: []model.ConnS{
			{K: "aa", A: "203.0.113.7", P: 443, I: 900, O: 100}, {K: "aa", A: "198.51.100.4", P: 443, I: 100}, {K: "aa", A: "1.1.1.1", P: 443, I: 500}}})
	}
	for name, span := range map[string]int64{"seconds": 600_000, "minutes": 3600_000, "hours": 27 * 3600_000} {
		to := t0 + 7200_000 - 1
		v := h.Program("aa", to-span+1, to, 100).(map[string]any)["sites"].([]siteSum)
		if len(v) != 2 || v[0].S != know.Unnamed || v[1].S != "Cloudflare" || v[1].A != nil {
			t.Fatalf("%s: %+v", name, v)
		}
		if a := v[0].A; len(a) != 2 || a[0].S != "203.0.113.7" || a[1].S != "198.51.100.4" || a[0].I+a[1].I != v[0].I || a[0].O != v[0].O {
			t.Errorf("%s: %+v", name, v[0])
		}
	}
}

// Recordings from before an owner was known say so in every second. They get the
// name when they're read.
func TestOldSecondsGetTheName(t *testing.T) {
	sites, addrs := sitesOf(&model.Tick{Conns: []model.ConnS{{K: "aa", A: "1.1.1.1", S: know.Unnamed, I: 5}}})
	if sites["aa"]["Cloudflare"][0] != 5 || addrs != nil {
		t.Errorf("%v %v", sites, addrs)
	}
}

func TestAddressesKept(t *testing.T) {
	r, m := newAcc(0), map[string][2]float32{}
	for i := range 100 {
		m[fmt.Sprintf("203.0.113.%d", i)] = [2]float32{float32(i + 1), 0}
	}
	r.add(nil, nil, map[string]map[string][2]float32{"aa": m}, [2]float32{}, 1)
	if u := r.row().U["aa"]; len(u) != addrsKept || u["203.0.113.99"][0] != 100 || u["203.0.113.80"][0] != 81 {
		t.Errorf("%v", u)
	}
}
