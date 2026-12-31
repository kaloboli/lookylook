package devices

import (
	"context"
	"time"

	"lookylook/internal/model"
)

// Demo swaps in invented hardware, so the page can be tried without a PC to read.
func (c *Devices) Demo() {
	day := func(s string) int64 { t, _ := time.Parse("2006-01-02", s); return t.UnixMilli() }
	c.read = func() (*Hardware, error) {
		return &Hardware{
			Board:   Board{Maker: "Demo", Model: "Demo B650 board", Bios: "2.10", Date: "03/14/2024"},
			RAM:     RAM{Type: "DDR5", Sticks: []Stick{{32, 6000, 4800, "Demo", "DM5-6000-32"}, {32, 6000, 4800, "Demo", "DM5-6000-32"}}},
			Chipset: "7.02.13.148", Plain: 117,
			Devices: []Device{
				{ID: model.HashID("d1"), Name: "NVIDIA demo graphics card", Kind: "gpu", HW: []string{`PCI\VEN_10DE&DEV_0000`}, Svc: "nvlddmkm", Sys: "nvlddmkm.sys", Ver: "32.0.16.1033", Date: day("2026-08-11"), From: "NVIDIA", Inst: "x"},
				{ID: model.HashID("d2"), Name: "Realtek Gaming 2.5GbE Family Controller", Kind: "net", HW: []string{`PCI\VEN_10EC&DEV_8125`}, Svc: "rt25cx21", Sys: "rt25cx21x64.sys", Ver: "1125.21.903.2024", Date: day("2024-09-03"), From: "Realtek", Inst: "x"},
				{ID: model.HashID("d3"), Name: "MediaTek Wi-Fi 6E Wireless LAN Card", Kind: "net", HW: []string{`PCI\VEN_14C3&DEV_0608`}, Svc: "mtkwecx", Sys: "mtkwecx.sys", Ver: "3.3.2.1201", Date: day("2022-11-30"), From: "MediaTek, Inc.", Inst: "x"},
				{ID: model.HashID("d4"), Name: "Demo NVMe SSD 2TB", Kind: "disk", HW: []string{`SCSI\DiskDemo`}, Svc: "disk", Sys: "disk.sys", Ver: "10.0.26100.1", From: "Microsoft", Inst: "x"},
				{ID: model.HashID("d5"), Name: "Realtek High Definition Audio", Kind: "audio", HW: []string{`HDAUDIO\FUNC_01&VEN_10EC&DEV_0897`}, Svc: "IntcAzAudAddService", Sys: "rtkvhd64.sys", Ver: "6.0.9549.1", Date: day("2023-08-08"), From: "Realtek Semiconductor Corp.", Inst: "x"},
				{ID: model.HashID("d6"), Name: "NVIDIA High Definition Audio", Kind: "audio", HW: []string{`HDAUDIO\FUNC_01&VEN_10DE&DEV_0000`}, Svc: "NVHDA", Sys: "nvhda64v.sys", Ver: "1.4.5.7", Date: day("2026-01-20"), From: "NVIDIA Corporation", Inst: "x"},
				{ID: model.HashID("d7"), Name: "Screen DEMO4K", Kind: "screen", HW: []string{`MONITOR\DEMO4K`}, Svc: "monitor", Sys: "monitor.sys", Ver: "10.0.26100.1", From: "Microsoft", Inst: "x"},
				{ID: model.HashID("d8"), Name: "USB Receiver", Kind: "usb", HW: []string{`USB\VID_046D&PID_C548`}, Svc: "usbccgp", Sys: "usbccgp.sys", Ver: "10.0.26100.1", From: "Microsoft", Inst: "x"},
				{ID: model.HashID("d9"), Name: "PCI Encryption/Decryption Controller by AMD", Kind: "other", HW: []string{`PCI\VEN_1022&DEV_1649`}, Code: 28, Inst: "x"},
				{ID: model.HashID("da"), Name: "MediaTek Bluetooth Adapter", Kind: "bt", HW: []string{`USB\VID_0E8D&PID_E616`}, Svc: "BTHUSB", Sys: "bthusb.sys", Ver: "1.3.15.143", Date: day("2022-12-02"), From: "MediaTek, Inc.", Inst: "x"},
			},
		}, nil
	}
	c.offers = func(context.Context) ([]offered, error) {
		time.Sleep(2 * time.Second)
		return []offered{{Title: "Demo", HW: `PCI\VEN_1022&DEV_1649`, Date: "2026-03-01", From: "AMD"}, {Title: "Demo", HW: `PCI\VEN_14C3&DEV_0608`, Date: "2025-06-10", From: "MediaTek"}}, nil
	}
	c.nvAsk = func(context.Context, string, bool) (*Update, string, error) {
		return &Update{Ver: "621.47", Date: "2026-12-01", From: "NVIDIA", Log: []string{"Made ready for Demo Game 3", "Fixed: Demo Game 2: colours may look wrong after updating", "Fixed: Video may look corrupted when rotated"}}, "", nil
	}
	c.amdAsk = func(context.Context, string) (*Update, error) {
		return &Update{Ver: "8.11.26.148", Date: "2026-12-03", From: "AMD", Notes: "https://www.amd.com/en/resources/support-articles/release-notes/RN-RYZEN-CHIPSET-8-11-26-148.html", Log: []string{"Bug fixes: I2C devices, security processor, processor power settings"}}, nil
	}
}
