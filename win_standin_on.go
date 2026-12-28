//go:build windows && standin

package main

// Test builds only: replaces parts of Windows that Wine doesn't have.
func standIn(name string) string {
	switch name {
	case "arp:iphlpapi.dll", "icmp:iphlpapi.dll", "trace:advapi32.dll", "wevtapi.dll", "pdh.dll", "nvml.dll", "powrprof.dll", "wlanapi.dll", "link:cfgmgr32.dll":
		return `C:\standin\standin.dll`
	}
	return ""
}
