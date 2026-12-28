package hub

import (
	"strings"
	"testing"
)

func TestInsights(t *testing.T) {
	h := demoHubFor(t, 1.4)
	got := map[string]string{}
	for _, i := range h.Insights() {
		got[h.AppName(i.App)+"/"+i.Kind] = i.Text + " | " + i.Why
	}
	for _, k := range []string{"Microsoft OneDrive/leak", "Google Chrome/idle", "MapSniffer/unsigned", "Microsoft Defender Antivirus/blame"} {
		if got[k] == "" {
			t.Errorf("missing %s", k)
		}
	}
	for k, v := range got {
		if strings.HasPrefix(k, "World of Warcraft/leak") || strings.HasPrefix(k, "Spotify/leak") {
			t.Errorf("wrong: %s %s", k, v)
		}
		t.Logf("%s: %s", k, v)
	}
}
