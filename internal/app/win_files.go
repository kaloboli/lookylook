//go:build windows

package app

import (
	"bytes"
	"encoding/hex"
	"encoding/xml"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"unsafe"

	"lookylook/internal/decode"
	"lookylook/internal/flags"
)

// ---- a program's own description ----

var (
	pVerSize  = verdll.NewProc("GetFileVersionInfoSizeW")
	pVerInfo  = verdll.NewProc("GetFileVersionInfoW")
	pVerQuery = verdll.NewProc("VerQueryValueW")
)

func fileDescription(path string) string {
	return fileFact(path, "FileDescription", "ProductName")
}

// fileFact reads the first of these fields that a program's file carries.
func fileFact(path string, fields ...string) string {
	if path == "" {
		return ""
	}
	n, _, _ := pVerSize.Call(up(u16(path)), 0)
	if n == 0 || n > 1<<20 {
		return ""
	}
	b := alloc(int(n))
	if r, _, _ := pVerInfo.Call(up(u16(path)), 0, n, addr(b)); r == 0 {
		return ""
	}
	var p uintptr
	var l uint32
	langs := []string{}
	if r, _, _ := pVerQuery.Call(addr(b), up(u16(`\VarFileInfo\Translation`)), uintptr(unsafe.Pointer(&p)), uintptr(unsafe.Pointer(&l))); r != 0 && l >= 4 {
		const h = "0123456789abcdef"
		x := func(v uint16) string { return string([]byte{h[v>>12], h[v>>8&15], h[v>>4&15], h[v&15]}) }
		langs = append(langs, x(rd16(p))+x(rd16(p+2)))
	}
	langs = append(langs, "040904b0", "040904e4", "000004b0")
	for _, f := range fields {
		for _, g := range langs {
			if r, _, _ := pVerQuery.Call(addr(b), up(u16(`\StringFileInfo\`+g+`\`+f)), uintptr(unsafe.Pointer(&p)), uintptr(unsafe.Pointer(&l))); r != 0 && l > 1 {
				if s := strings.TrimSpace(wstr(p, int(min(l, 200)))); s != "" {
					runtime.KeepAlive(b)
					return s
				}
			}
		}
	}
	runtime.KeepAlive(b)
	return ""
}

// ---- its icon ----

var (
	pExtractIcons = user32.NewProc("PrivateExtractIconsW")
	pDestroyIcon  = user32.NewProc("DestroyIcon")
	pIconInfo     = user32.NewProc("GetIconInfo")
	pGetDC        = user32.NewProc("GetDC")
	pReleaseDC    = user32.NewProc("ReleaseDC")
	pGetObject    = gdi32.NewProc("GetObjectW")
	pGetDIBits    = gdi32.NewProc("GetDIBits")
	pDeleteObject = gdi32.NewProc("DeleteObject")
)

func fileIcon(path string) []byte {
	var ic uintptr
	var id uint32
	r, _, _ := pExtractIcons.Call(up(u16(path)), 0, 128, 128, uintptr(unsafe.Pointer(&ic)), uintptr(unsafe.Pointer(&id)), 1, 0)
	if r == 0 || r == 0xFFFFFFFF || ic == 0 {
		return nil
	}
	defer pDestroyIcon.Call(ic)
	ii := make([]byte, 32)
	if r, _, _ := pIconInfo.Call(ic, uintptr(unsafe.Pointer(&ii[0]))); r == 0 {
		return nil
	}
	mask, col := uintptr(decode.Le.Uint64(ii[16:])), uintptr(decode.Le.Uint64(ii[24:]))
	defer pDeleteObject.Call(mask)
	if col == 0 {
		return nil
	}
	defer pDeleteObject.Call(col)
	bm := make([]byte, 32)
	if r, _, _ := pGetObject.Call(col, 32, uintptr(unsafe.Pointer(&bm[0]))); r == 0 {
		return nil
	}
	w, h := int(int32(decode.Le.Uint32(bm[4:]))), int(int32(decode.Le.Uint32(bm[8:])))
	if w <= 0 || h <= 0 || w > 256 || h > 256 {
		return nil
	}
	dc, _, _ := pGetDC.Call(0)
	defer pReleaseDC.Call(0, dc)
	grab := func(bmp uintptr) []byte {
		hdr := make([]byte, 48)
		decode.Le.PutUint32(hdr, 40)
		decode.Le.PutUint32(hdr[4:], uint32(w))
		neg := int32(-h)
		decode.Le.PutUint32(hdr[8:], uint32(neg))
		decode.Le.PutUint16(hdr[12:], 1)
		decode.Le.PutUint16(hdr[14:], 32)
		px := make([]byte, w*h*4)
		if r, _, _ := pGetDIBits.Call(dc, bmp, 0, uintptr(h), uintptr(unsafe.Pointer(&px[0])), uintptr(unsafe.Pointer(&hdr[0])), 0); r == 0 {
			return nil
		}
		return px
	}
	px := grab(col)
	if px == nil {
		return nil
	}
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	alpha := false
	for i := 3; i < len(px); i += 4 {
		if px[i] != 0 {
			alpha = true
			break
		}
	}
	var mk []byte
	if !alpha {
		mk = grab(mask)
	}
	for i := 0; i < w*h; i++ {
		a := px[i*4+3]
		if !alpha {
			a = 255
			if mk != nil && mk[i*4] != 0 {
				a = 0
			}
		}
		img.SetNRGBA(i%w, i/w, color.NRGBA{px[i*4+2], px[i*4+1], px[i*4], a})
	}
	var out bytes.Buffer
	if png.Encode(&out, img) != nil {
		return nil
	}
	return out.Bytes()
}

// ---- who signed it ----

var (
	pVerifyTrust = wintrust.NewProc("WinVerifyTrust")
	pProvData    = wintrust.NewProc("WTHelperProvDataFromStateData")
	pProvSigner  = wintrust.NewProc("WTHelperGetProvSignerFromChain")
	pCatAcquire  = wintrust.NewProc("CryptCATAdminAcquireContext2")
	pCatHash     = wintrust.NewProc("CryptCATAdminCalcHashFromFileHandle2")
	pCatEnum     = wintrust.NewProc("CryptCATAdminEnumCatalogFromHash")
	pCatInfo     = wintrust.NewProc("CryptCATCatalogInfoFromContext")
	pCatRelease  = wintrust.NewProc("CryptCATAdminReleaseContext")
	pCatRelCat   = wintrust.NewProc("CryptCATAdminReleaseCatalogContext")
	pCertName    = crypt32.NewProc("CertGetNameStringW")
)

var actionVerify = guid{0x00aac56b, 0xcd44, 0x11d0, [8]byte{0x8c, 0xc2, 0, 0xc0, 0x4f, 0xc2, 0x95, 0xee}}

// verify runs one trust check. It never goes online.
func verify(union uintptr, choice uint32) (code uint32, signer string) {
	wd := alloc(88)
	clear(wd)
	decode.Le.PutUint32(wd, 88)
	decode.Le.PutUint32(wd[24:], 2)
	decode.Le.PutUint32(wd[32:], choice)
	decode.Le.PutUint64(wd[40:], uint64(union))
	decode.Le.PutUint32(wd[48:], 1)
	decode.Le.PutUint32(wd[72:], 0x1000|0x10) // cached certificates only, no revocation lookups
	act := actionVerify
	r, _, _ := pVerifyTrust.Call(^uintptr(0), uintptr(unsafe.Pointer(&act)), addr(wd))
	code = uint32(r)
	if st := uintptr(decode.Le.Uint64(wd[56:])); st != 0 {
		if pd, _, _ := pProvData.Call(st); pd != 0 {
			if sg, _, _ := pProvSigner.Call(pd, 0, 0, 0); sg != 0 && rd32(sg+12) > 0 {
				if ch := uintptr(rd64(sg + 16)); ch != 0 {
					if cert := uintptr(rd64(ch + 8)); cert != 0 {
						nb := make([]uint16, 256)
						pCertName.Call(cert, 4, 0, 0, uintptr(unsafe.Pointer(&nb[0])), 256)
						signer = syscall.UTF16ToString(nb)
					}
				}
			}
		}
	}
	decode.Le.PutUint32(wd[48:], 2)
	pVerifyTrust.Call(^uintptr(0), uintptr(unsafe.Pointer(&act)), addr(wd))
	return code, signer
}

// checkSignature returns 1 signed, 2 unsigned, 3 altered since signing, 0 could not tell.
func checkSignature(path string) (int, string) {
	name := u16(path)
	fi := alloc(32)
	clear(fi)
	decode.Le.PutUint32(fi, 32)
	decode.Le.PutUint64(fi[8:], uint64(up(name)))
	code, signer := verify(addr(fi), 1)
	runtime.KeepAlive(name)
	runtime.KeepAlive(fi)
	switch code {
	case 0:
		return 1, signer
	case 0x80096010:
		return 3, signer
	case 0x800B0100, 0x800B0001, 0x800B0003: // no signature inside the file: look in Windows' catalogs
	case 0x800B0101, 0x800B0109, 0x800B010A, 0x800B010C, 0x800B0004, 0x800B0111: // expired, unknown issuer, revoked, not trusted
		return 2, signer
	default:
		return 0, ""
	}

	f, err := syscall.CreateFile(name, syscall.GENERIC_READ, syscall.FILE_SHARE_READ|syscall.FILE_SHARE_WRITE|syscall.FILE_SHARE_DELETE, nil, syscall.OPEN_EXISTING, 0, 0)
	if err != nil {
		return 0, ""
	}
	defer syscall.CloseHandle(f)
	if pCatAcquire.Find() != nil || pCatHash.Find() != nil {
		return 0, ""
	}
	for _, alg := range []string{"SHA256", "SHA1"} {
		var ctx uintptr
		if r, _, _ := pCatAcquire.Call(uintptr(unsafe.Pointer(&ctx)), 0, up(u16(alg)), 0, 0); r == 0 {
			return 0, ""
		}
		h := alloc(64)
		n := uint32(64)
		r, _, _ := pCatHash.Call(ctx, uintptr(f), uintptr(unsafe.Pointer(&n)), addr(h), 0)
		if r == 0 {
			pCatRelease.Call(ctx, 0)
			return 0, ""
		}
		cat, _, _ := pCatEnum.Call(ctx, addr(h), uintptr(n), 0, 0)
		if cat == 0 {
			pCatRelease.Call(ctx, 0)
			continue
		}
		ci := alloc(524)
		clear(ci)
		decode.Le.PutUint32(ci, 524)
		pCatInfo.Call(cat, addr(ci), 0)
		tag := u16(strings.ToUpper(hex.EncodeToString(h[:n])))
		wc := alloc(72)
		clear(wc)
		decode.Le.PutUint32(wc, 72)
		decode.Le.PutUint64(wc[8:], uint64(addr(ci)+4))
		decode.Le.PutUint64(wc[16:], uint64(up(tag)))
		decode.Le.PutUint64(wc[24:], uint64(up(name)))
		decode.Le.PutUint64(wc[32:], uint64(f))
		decode.Le.PutUint64(wc[40:], uint64(addr(h)))
		decode.Le.PutUint32(wc[48:], n)
		decode.Le.PutUint64(wc[64:], uint64(ctx))
		code, signer := verify(addr(wc), 2)
		pCatRelCat.Call(ctx, cat, 0)
		pCatRelease.Call(ctx, 0)
		runtime.KeepAlive(wc)
		runtime.KeepAlive(tag)
		runtime.KeepAlive(ci)
		runtime.KeepAlive(h)
		runtime.KeepAlive(name)
		if code == 0 {
			return 1, signer
		}
	}
	return 2, ""
}

// ---- everything that starts with Windows ----

func splitCommand(c string) string {
	c = strings.TrimSpace(expand(c))
	c = strings.TrimPrefix(c, `\??\`)
	if strings.HasPrefix(c, `"`) {
		if i := strings.Index(c[1:], `"`); i > 0 {
			return c[1 : i+1]
		}
	}
	l := strings.ToLower(c)
	if strings.HasPrefix(l, `\systemroot\`) {
		c = windowsDir() + c[len(`\systemroot`):]
		l = strings.ToLower(c)
	} else if strings.HasPrefix(l, `system32\`) {
		c = windowsDir() + `\` + c
		l = strings.ToLower(c)
	}
	for _, e := range []string{".exe", ".sys", ".dll", ".bat", ".cmd", ".vbs", ".js", ".ps1"} {
		for i := strings.Index(l, e); i >= 0; {
			p := c[:i+len(e)]
			if st, err := os.Stat(p); err == nil && !st.IsDir() {
				return p
			}
			j := strings.Index(l[i+1:], e)
			if j < 0 {
				break
			}
			i += 1 + j
		}
	}
	if i := strings.IndexByte(c, ' '); i > 0 {
		c = c[:i]
	}
	if !strings.Contains(c, `\`) && c != "" {
		if p := filepath.Join(sysdir, c); fileExists(p) {
			return p
		}
		if p := filepath.Join(sysdir, c+".exe"); fileExists(p) {
			return p
		}
	}
	return c
}

func fileExists(p string) bool { st, err := os.Stat(p); return err == nil && !st.IsDir() }

var pExpand = kernel32.NewProc("ExpandEnvironmentStringsW")

func expand(s string) string {
	if !strings.Contains(s, "%") {
		return s
	}
	b := make([]uint16, 4096)
	n, _, _ := pExpand.Call(up(u16(s)), uintptr(unsafe.Pointer(&b[0])), 4096)
	if n == 0 || n > 4096 {
		return s
	}
	return syscall.UTF16ToString(b)
}

type taskXML struct {
	Exec []struct {
		Command   string `xml:"Command"`
		Arguments string `xml:"Arguments"`
	} `xml:"Actions>Exec"`
	Enabled string `xml:"Settings>Enabled"`
}

func scanAutostart(sign func(string) (int, string)) []flags.Auto {
	var out []flags.Auto
	add := func(key, where, name, cmd string, quietIfMicrosoft bool) {
		p := splitCommand(cmd)
		s, who := sign(p)
		b := strings.ToLower(flags.WinBase(p))
		if quietIfMicrosoft && s == 1 && strings.HasPrefix(who, "Microsoft") && !flags.ScriptHost[b] {
			return
		}
		out = append(out, flags.Auto{Key: key, Where: where, Name: name, Cmd: cmd, Path: p, Signed: s, Signer: who})
	}
	for _, r := range []struct {
		root  syscall.Handle
		path  string
		wow   bool
		where string
	}{
		{syscall.HKEY_CURRENT_USER, `Software\Microsoft\Windows\CurrentVersion\Run`, false, "your sign-in programs"},
		{syscall.HKEY_CURRENT_USER, `Software\Microsoft\Windows\CurrentVersion\RunOnce`, false, "your run-once list"},
		{syscall.HKEY_LOCAL_MACHINE, `Software\Microsoft\Windows\CurrentVersion\Run`, false, "every user's sign-in programs"},
		{syscall.HKEY_LOCAL_MACHINE, `Software\Microsoft\Windows\CurrentVersion\RunOnce`, false, "every user's run-once list"},
		{syscall.HKEY_LOCAL_MACHINE, `Software\Microsoft\Windows\CurrentVersion\Run`, true, "every user's sign-in programs (32-bit)"},
	} {
		k := openKey(r.root, r.path, r.wow)
		if k == 0 {
			continue
		}
		for _, v := range regValues(k) {
			w := ""
			if r.wow {
				w = "wow"
			}
			if cmd := regStr(k, v); cmd != "" {
				add("run"+w+"|"+r.path+"|"+v, r.where, v, cmd, false)
			}
		}
		syscall.RegCloseKey(k)
	}
	// Winlogon is a classic hiding place
	for _, v := range []struct{ name, want string }{{"Shell", "explorer.exe"}, {"Userinit", strings.ToLower(sysdir + `\userinit.exe`)}} {
		s := regGet(syscall.HKEY_LOCAL_MACHINE, `SOFTWARE\Microsoft\Windows NT\CurrentVersion\Winlogon`, v.name)
		if t := strings.Trim(strings.ToLower(s), ", "); s != "" && t != v.want {
			add("winlogon|"+v.name, "the Windows sign-in process", "Winlogon "+v.name, s, false)
		}
	}
	for _, d := range []string{os.Getenv("APPDATA") + `\Microsoft\Windows\Start Menu\Programs\Startup`, os.Getenv("ProgramData") + `\Microsoft\Windows\Start Menu\Programs\StartUp`} {
		es, _ := os.ReadDir(d)
		for _, e := range es {
			if !e.IsDir() && !strings.EqualFold(e.Name(), "desktop.ini") {
				out = append(out, flags.Auto{Key: "folder|" + e.Name(), Where: "the Startup folder", Name: strings.TrimSuffix(e.Name(), filepath.Ext(e.Name())), Cmd: filepath.Join(d, e.Name()), Path: filepath.Join(d, e.Name())})
			}
		}
	}
	if k := openKey(syscall.HKEY_LOCAL_MACHINE, `SYSTEM\CurrentControlSet\Services`, false); k != 0 {
		for _, s := range regKeys(k) {
			sk := openKey(k, s, false)
			if sk == 0 {
				continue
			}
			start, typ, img, disp := regStr(sk, "Start"), regStr(sk, "Type"), regStr(sk, "ImagePath"), regStr(sk, "DisplayName")
			syscall.RegCloseKey(sk)
			if img == "" || (start != "0" && start != "1" && start != "2") || perUser.MatchString(s) {
				continue
			}
			if disp == "" || strings.HasPrefix(disp, "@") {
				disp = s
			}
			where := "Windows services"
			if typ == "1" || typ == "2" {
				where = "Windows drivers"
			}
			add("svc|"+s, where, disp, img, true)
		}
		syscall.RegCloseKey(k)
	}
	root := filepath.Join(sysdir, "Tasks")
	filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		b, err := os.ReadFile(p)
		if err != nil || len(b) < 4 {
			return nil
		}
		s := string(b)
		if b[0] == 0xff && b[1] == 0xfe {
			s = utf16le(b[2:])
		}
		if i := strings.Index(s, "?>"); i > 0 && strings.HasPrefix(s, "<?xml") {
			s = s[i+2:]
		}
		var t taskXML
		if xml.Unmarshal([]byte(s), &t) != nil || strings.TrimSpace(t.Enabled) == "false" {
			return nil
		}
		rel := strings.TrimPrefix(p, root)
		if strings.EqualFold(rel, `\LookyLook`) || strings.EqualFold(rel, `\`+oldName) {
			return nil
		}
		for i, e := range t.Exec {
			add("task|"+rel+"|"+string(rune('0'+i%10)), "Task Scheduler", strings.TrimPrefix(filepath.Base(rel), `\`), strings.TrimSpace(e.Command+" "+e.Arguments), true)
		}
		return nil
	})
	return out
}

func utf16le(b []byte) string {
	u := make([]uint16, len(b)/2)
	for i := range u {
		u[i] = decode.Le.Uint16(b[i*2:])
	}
	return syscall.UTF16ToString(append(u, 0))
}

// ---- Windows event log ----

var (
	pEvtQuery  = wevt.NewProc("EvtQuery")
	pEvtNext   = wevt.NewProc("EvtNext")
	pEvtRender = wevt.NewProc("EvtRender")
	pEvtClose  = wevt.NewProc("EvtClose")
	pEvtPub    = wevt.NewProc("EvtOpenPublisherMetadata")
	pEvtFormat = wevt.NewProc("EvtFormatMessage")
)
