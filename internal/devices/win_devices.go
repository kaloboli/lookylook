//go:build windows

package devices

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"lookylook/internal/decode"
	"lookylook/internal/model"
	"lookylook/internal/win"
)

var (
	setupapi    = win.Dll("setupapi.dll")
	cfgmgr      = win.Dll("cfgmgr32.dll")
	pDevList    = setupapi.NewProc("SetupDiGetClassDevsW")
	pDevEnum    = setupapi.NewProc("SetupDiEnumDeviceInfo")
	pDevInst    = setupapi.NewProc("SetupDiGetDeviceInstanceIdW")
	pDevProp    = setupapi.NewProc("SetupDiGetDevicePropertyW")
	pDevReg     = setupapi.NewProc("SetupDiGetDeviceRegistryPropertyW")
	pDevFree    = setupapi.NewProc("SetupDiDestroyDeviceInfoList")
	pDevStatus  = cfgmgr.NewProc("CM_Get_DevNode_Status")
	pFirmware   = win.Kernel32.NewProc("GetSystemFirmwareTable")
	gDevice     = win.NewGuid(0xa45c254e, 0xdf1c, 0x4efd, [8]byte{0x80, 0x20, 0x67, 0xd1, 0x46, 0xa8, 0x50, 0xe0})
	gDriver     = win.NewGuid(0xa8b865dd, 0x2e3d, 0x4094, [8]byte{0xad, 0x97, 0xe5, 0x93, 0xa7, 0x0c, 0x75, 0xd6})
	gBusReports = win.NewGuid(0x540b947e, 0x8b40, 0x45bc, [8]byte{0xa8, 0xa2, 0x6a, 0x0b, 0x89, 0x4c, 0xbd, 0xa2})
)

type devReader struct {
	set  uintptr
	info []byte
	key  []byte
	buf  []byte
}

func (r *devReader) prop(g win.Guid, pid uint32) (typ uint32, b []byte) {
	*(*win.Guid)(unsafe.Pointer(&r.key[0])) = g
	decode.Le.PutUint32(r.key[16:], pid)
	var need uint32
	ok, _, _ := pDevProp.Call(r.set, win.Addr(r.info), win.Addr(r.key), uintptr(unsafe.Pointer(&typ)), win.Addr(r.buf), uintptr(len(r.buf)), uintptr(unsafe.Pointer(&need)), 0)
	if ok == 0 || int(need) > len(r.buf) {
		return 0, nil
	}
	return typ, r.buf[:need]
}

func (r *devReader) str(g win.Guid, pid uint32) string {
	t, b := r.prop(g, pid)
	if t != 0x12 {
		return ""
	}
	return strings.TrimSpace(win.FromUTF16(b))
}

// reg reads the same facts the older way, for when the newer call has nothing.
func (r *devReader) reg(what uint32) []byte {
	var typ, need uint32
	ok, _, _ := pDevReg.Call(r.set, win.Addr(r.info), uintptr(what), uintptr(unsafe.Pointer(&typ)), win.Addr(r.buf), uintptr(len(r.buf)), uintptr(unsafe.Pointer(&need)))
	if ok == 0 || int(need) > len(r.buf) {
		return nil
	}
	return r.buf[:need]
}

func (r *devReader) text(pid, old uint32) string {
	if s := r.str(gDevice, pid); s != "" {
		return s
	}
	return strings.TrimSpace(win.FromUTF16(r.reg(old)))
}

func (r *devReader) list(g win.Guid, pid uint32) []string {
	t, b := r.prop(g, pid)
	if t != 0x2012 {
		if b = r.reg(1); b == nil { // the only list asked for is the hardware IDs
			return nil
		}
	}
	u := make([]uint16, len(b)/2)
	for i := range u {
		u[i] = decode.Le.Uint16(b[i*2:])
	}
	var out []string
	for i := 0; i < len(u); {
		j := i
		for j < len(u) && u[j] != 0 {
			j++
		}
		if j == i {
			break
		}
		out = append(out, syscall.UTF16ToString(append(append([]uint16(nil), u[i:j]...), 0)))
		i = j + 1
	}
	return out
}

func ReadHardware() (*Hardware, error) {
	for _, p := range []*syscall.LazyProc{pDevList, pDevEnum, pDevInst, pDevProp, pDevStatus} {
		if err := p.Find(); err != nil {
			return nil, errors.New("Windows' device list isn't available")
		}
	}
	hw := &Hardware{}
	bios := `HARDWARE\DESCRIPTION\System\BIOS`
	get := func(n string) string {
		s := strings.TrimSpace(win.RegGet(syscall.HKEY_LOCAL_MACHINE, bios, n))
		if l := strings.ToLower(s); strings.Contains(l, "to be filled") || l == "default string" || l == "system manufacturer" || l == "system product name" {
			return ""
		}
		return s
	}
	hw.Board = Board{Maker: model.FirstNonEmpty(get("BaseBoardManufacturer"), get("SystemManufacturer")), Model: model.FirstNonEmpty(get("BaseBoardProduct"), get("SystemProductName")), Bios: get("BIOSVersion"), Date: get("BIOSReleaseDate")}
	hw.RAM = readRAM()
	hw.Chipset = installedVersion("AMD Chipset Software")

	set, _, e := pDevList.Call(0, 0, 0, 6) // present, all classes
	if set == 0 || set == ^uintptr(0) {
		return nil, e
	}
	defer pDevFree.Call(set)
	r := &devReader{set: set, info: win.Alloc(32), key: win.Alloc(24), buf: win.Alloc(8192)}
	inst := make([]uint16, 512)
	for i := 0; i < 4000; i++ {
		clear(r.info)
		decode.Le.PutUint32(r.info, 32)
		if ok, _, _ := pDevEnum.Call(set, uintptr(i), win.Addr(r.info)); ok == 0 {
			break
		}
		inst[0] = 0
		pDevInst.Call(set, win.Addr(r.info), uintptr(unsafe.Pointer(&inst[0])), uintptr(len(inst)), 0)
		d := Device{Inst: syscall.UTF16ToString(inst), class: r.text(9, 7), Svc: r.text(6, 4), HW: r.list(gDevice, 3)}
		var status, code uint32
		if ret, _, _ := pDevStatus.Call(uintptr(unsafe.Pointer(&status)), uintptr(unsafe.Pointer(&code)), uintptr(decode.Le.Uint32(r.info[20:])), 0); ret == 0 && status&0x400 != 0 {
			d.Code = int(code)
		}
		d.Name = model.FirstNonEmpty(r.text(14, 0xC), r.text(2, 0))
		bus := r.str(gBusReports, 4)
		d.Kind = deviceKind(&d, bus)
		if d.Kind == "" {
			hw.Plain++
			continue
		}
		d.ID = model.HashID(d.Inst)
		d.Ver = r.str(gDriver, 3)
		d.From = r.str(gDriver, 9)
		if t, b := r.prop(gDriver, 2); t == 0x10 && len(b) >= 8 {
			if ms := int64(decode.Le.Uint64(b)/10000) - 11644473600000; ms > 1262304000000 { // earlier than 2010 is a placeholder
				d.Date = ms
			}
		}
		if key := r.text(11, 9); key != "" && (d.Ver == "" || d.From == "") {
			k := `SYSTEM\CurrentControlSet\Control\Class\` + key
			d.Ver = model.FirstNonEmpty(d.Ver, win.RegGet(syscall.HKEY_LOCAL_MACHINE, k, "DriverVersion"))
			d.From = model.FirstNonEmpty(d.From, win.RegGet(syscall.HKEY_LOCAL_MACHINE, k, "ProviderName"))
			if t, err := time.Parse("1-2-2006", win.RegGet(syscall.HKEY_LOCAL_MACHINE, k, "DriverDate")); err == nil && d.Date == 0 && t.Year() >= 2010 {
				d.Date = t.UnixMilli()
			}
		}
		if len(d.HW) > 4 {
			d.HW = d.HW[:4]
		}
		if d.Svc != "" {
			d.Sys = strings.ToLower(filepath.Base(strings.ReplaceAll(win.RegGet(syscall.HKEY_LOCAL_MACHINE, `SYSTEM\CurrentControlSet\Services\`+d.Svc, "ImagePath"), `\`, "/")))
			if d.Sys == "." || !strings.HasSuffix(d.Sys, ".sys") {
				d.Sys = strings.ToLower(d.Svc) + ".sys"
			}
		}
		hw.Devices = append(hw.Devices, d)
	}
	runtime.KeepAlive(r)
	hw.Devices = foldTwins(hw.Devices)
	return hw, nil
}

func installedVersion(name string) string {
	for _, wow := range []bool{true, false} {
		k := win.OpenKey(syscall.HKEY_LOCAL_MACHINE, `SOFTWARE\Microsoft\Windows\CurrentVersion\Uninstall`, wow)
		if k == 0 {
			continue
		}
		v := ""
		for _, s := range win.RegKeys(k) {
			sk := win.OpenKey(k, s, wow)
			if sk == 0 {
				continue
			}
			if strings.HasPrefix(win.RegStr(sk, "DisplayName"), name) {
				if x := win.RegStr(sk, "DisplayVersion"); verLess(v, x) {
					v = x
				}
			}
			syscall.RegCloseKey(sk)
		}
		syscall.RegCloseKey(k)
		if v != "" {
			return v
		}
	}
	return ""
}

func readRAM() RAM {
	if pFirmware.Find() != nil {
		return RAM{}
	}
	const rsmb = 0x52534D42
	n, _, _ := pFirmware.Call(rsmb, 0, 0, 0)
	if n == 0 || n > 1<<20 {
		return RAM{}
	}
	b := make([]byte, n)
	g, _, _ := pFirmware.Call(rsmb, 0, uintptr(unsafe.Pointer(&b[0])), n)
	if g == 0 || g > n {
		return RAM{}
	}
	return smbiosRAM(b[:g])
}

const wuScript = `$ErrorActionPreference='Stop';[Console]::OutputEncoding=[Text.Encoding]::UTF8;` +
	`$s=(New-Object -ComObject Microsoft.Update.Session).CreateUpdateSearcher();$r=$s.Search("IsInstalled=0 and Type='Driver'");` +
	`$o=@($r.Updates|ForEach-Object{[pscustomobject]@{t=[string]$_.Title;h=[string]$_.DriverHardwareID;d=$_.DriverVerDate.ToString('yyyy-MM-dd');p=[string]$_.DriverProvider;m=[string]$_.DriverModel}});` +
	`ConvertTo-Json -Compress -InputObject $o`

// windowsOffers asks Windows Update which drivers it would install, without installing any.
func windowsOffers(ctx context.Context) ([]offered, error) {
	c := exec.CommandContext(ctx, filepath.Join(win.Sysdir, `WindowsPowerShell\v1.0\powershell.exe`), "-NoProfile", "-NonInteractive", "-Command", wuScript)
	c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
	c.WaitDelay = 5 * time.Second
	var out, bad bytes.Buffer
	c.Stdout, c.Stderr = &out, &bad
	if err := c.Run(); err != nil {
		if s := strings.TrimSpace(strings.SplitN(bad.String(), "\n", 2)[0]); s != "" {
			return nil, errors.New(s)
		}
		return nil, err
	}
	b := bytes.TrimSpace(bytes.TrimPrefix(out.Bytes(), []byte("\xef\xbb\xbf")))
	if len(b) == 0 {
		return nil, nil
	}
	var o []offered
	if err := json.Unmarshal(b, &o); err != nil {
		return nil, errors.New("unexpected answer")
	}
	return o, nil
}
