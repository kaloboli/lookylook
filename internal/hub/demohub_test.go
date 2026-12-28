package hub

import (
	"testing"

	"lookylook/internal/demo"
	"lookylook/internal/store"
)

func demoHub(t *testing.T) *Hub { return demoHubFor(t, .6) }

func demoHubFor(t *testing.T, hours float64) *Hub {
	t.Helper()
	h, err := New(t.TempDir(), true)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(h.Close)
	stop := make(chan struct{})
	close(stop)
	demo.New(h).Run(hours, stop)
	empty := true
	h.Recent(func(r *store.Recent) { empty = r.Empty() })
	if empty || len(h.Incidents()) == 0 {
		t.Fatalf("demo recorded nothing, or no incidents (%d)", len(h.Incidents()))
	}
	return h
}
