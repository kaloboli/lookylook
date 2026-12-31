package hub

import "testing"

// A stretch from long ago has to be read from a record that still exists.
func TestGrainFitsWhatIsKept(t *testing.T) {
	const min, hour, day = 60_000, 3600_000, 86400_000
	for _, c := range []struct {
		span, age int64
		kind      string
	}{
		{30 * min, 30 * min, ""}, {30 * min, 6 * day, ""}, {30 * min, 7*day + hour, "min"}, {30 * min, 9 * day, "hour"},
		{3 * hour, 3 * hour, "min"}, {24 * hour, 7 * day, "min"}, {3 * hour, 12 * day, "hour"}, {7 * day, 7 * day, "hour"},
	} {
		if kind, _ := grain(c.span, c.age, 7); kind != c.kind {
			t.Errorf("%d minutes, %d hours ago: %q, want %q", c.span/min, c.age/hour, kind, c.kind)
		}
	}
}
