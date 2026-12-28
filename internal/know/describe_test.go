package know

import (
	"strings"
	"testing"

	"lookylook/internal/model"
)

func TestDescribe(t *testing.T) {
	for _, c := range []struct {
		a               model.AppInfo
		what, tag, need string
	}{
		{model.AppInfo{Exe: "nvcontainer.exe", Path: `C:\Program Files\NVIDIA Corporation\NvContainer\nvcontainer.exe`, Kind: "app"}, "NVIDIA app", "hardware", "h"},
		{model.AppInfo{Exe: "svchost.exe", Path: `C:\Windows\System32\svchost.exe`, Kind: "service", Svc: "wuauserv"}, "Windows updates", "update", "k"},
		{model.AppInfo{Exe: "svchost.exe", Kind: "service", Svc: "BFE, mpssvc"}, "Firewall", "security", "k"},
		{model.AppInfo{Exe: "svchost.exe", Kind: "service", Svc: "SomethingNew"}, "A Windows service", "windows", "k"},
		{model.AppInfo{Exe: "Agent.exe", Path: `C:\ProgramData\Battle.net\Agent\Agent.8000\Agent.exe`, Kind: "app"}, "Blizzard", "launcher", "h"},
		{model.AppInfo{Exe: "Agent.exe", Name: "Agent", Co: "Someone", Path: `C:\X\Agent.exe`, Kind: "app"}, "Looks like a background helper for Someone", "other", "h"},
		{model.AppInfo{Exe: "csrss.exe", Name: "csrss", Path: `C:\Users\me\AppData\csrss.exe`, Kind: "app"}, "Says nothing about itself", "other", "y"},
		{model.AppInfo{Exe: "Hades2.exe", Name: "Hades II", Path: `D:\SteamLibrary\steamapps\common\Hades II\Ship\Hades2.exe`, Kind: "app", Co: "Supergiant Games"}, "A game by Supergiant Games", "game", "y"},
		{model.AppInfo{Exe: "FooUpdater.exe", Name: "Foo Updater", Prod: "Foo", Path: `C:\Foo\FooUpdater.exe`, Kind: "app"}, "Looks like it checks for updates for Foo", "update", "h"},
	} {
		a := c.a
		Describe(&a)
		if !strings.Contains(a.What, c.what) || a.Tag != c.tag || a.Need != c.need {
			t.Errorf("%s %s: %q %s %s", a.Exe, a.Svc, a.What, a.Tag, a.Need)
		}
	}
	for k, v := range KnownApps {
		if v.What == "" || !strings.Contains("k h s y", v.Need) || len(v.What) > 130 {
			t.Errorf("%s: %+v (%d)", k, v, len(v.What))
		}
	}
}
