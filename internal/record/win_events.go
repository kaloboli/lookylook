//go:build windows

package record

import (
	"encoding/xml"
	"fmt"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"lookylook/internal/model"
	"lookylook/internal/win"
)

type evXML struct {
	System struct {
		Provider struct {
			Name   string `xml:"Name,attr"`
			Source string `xml:"EventSourceName,attr"`
		} `xml:"Provider"`
		EventID     int `xml:"EventID"`
		Level       int `xml:"Level"`
		TimeCreated struct {
			At string `xml:"SystemTime,attr"`
		} `xml:"TimeCreated"`
		Record uint64 `xml:"EventRecordID"`
	} `xml:"System"`
	EventData struct {
		Data []struct {
			Name string `xml:"Name,attr"`
			V    string `xml:",chardata"`
		} `xml:"Data"`
	} `xml:"EventData"`
	UserData struct {
		Inner string `xml:",innerxml"`
	} `xml:"UserData"`
}

type evReader struct {
	pubs map[string]uintptr
	last map[string]uint64
	buf  []uint16
}

func newEvReader() *evReader {
	return &evReader{pubs: map[string]uintptr{}, last: map[string]uint64{}, buf: make([]uint16, 64<<10)}
}

// Which entries to read from each log: problems, plus the few routine ones that explain lag or matter for security.
var evChannels = []struct{ name, filter string }{
	{"System", `(Level=1 or Level=2 or Level=3 or EventID=7045 or EventID=1074 or EventID=104 or EventID=19 or EventID=43 or EventID=42 or EventID=107)`},
	{"Application", `(Level=1 or Level=2 or Level=3)`},
	{"Security", `(EventID=4625 or EventID=4720 or EventID=4732 or EventID=1102)`},
	{"Microsoft-Windows-Windows Defender/Operational", `(Level=1 or Level=2 or Level=3 or EventID=1000 or EventID=1001 or EventID=1002 or EventID=5007)`},
	{"Microsoft-Windows-WindowsUpdateClient/Operational", `(Level=1 or Level=2 or Level=3 or EventID=44)`},
}

func (r *evReader) message(prov string, ev uintptr) string {
	pm, ok := r.pubs[prov]
	if !ok {
		pm, _, _ = pEvtPub.Call(0, win.At(win.UTF16(prov)), 0, 0, 0)
		r.pubs[prov] = pm
	}
	if pm == 0 {
		return ""
	}
	var used uint32
	ok1, _, _ := pEvtFormat.Call(pm, ev, 0, 0, 0, 1, uintptr(len(r.buf)), uintptr(unsafe.Pointer(&r.buf[0])), uintptr(unsafe.Pointer(&used)))
	if ok1 == 0 {
		return ""
	}
	return strings.TrimSpace(syscall.UTF16ToString(r.buf[:min(int(used), len(r.buf))]))
}

// Read returns what is new in one log since the last call.
func (r *evReader) Read(ch, filter string, days int) ([]model.RawEvent, error) {
	q := fmt.Sprintf(`*[System[%s and TimeCreated[timediff(@SystemTime) <= %d]]]`, filter, int64(days)*86400_000)
	if l := r.last[ch]; l > 0 {
		q = fmt.Sprintf(`*[System[%s and EventRecordID > %d]]`, filter, l)
	}
	h, _, e := pEvtQuery.Call(0, win.At(win.UTF16(ch)), win.At(win.UTF16(q)), 1)
	if h == 0 {
		return nil, fmt.Errorf("%s: %v", ch, e)
	}
	defer pEvtClose.Call(h)
	var out []model.RawEvent
	var hs [32]uintptr
	for len(out) < 20000 {
		var n uint32
		ok, _, _ := pEvtNext.Call(h, 32, uintptr(unsafe.Pointer(&hs[0])), 2000, 0, uintptr(unsafe.Pointer(&n)))
		if ok == 0 || n == 0 {
			break
		}
		for _, ev := range hs[:n] {
			var used, props uint32
			ok, _, _ := pEvtRender.Call(0, ev, 1, uintptr(len(r.buf)*2), uintptr(unsafe.Pointer(&r.buf[0])), uintptr(unsafe.Pointer(&used)), uintptr(unsafe.Pointer(&props)))
			if ok != 0 {
				var x evXML
				if xml.Unmarshal([]byte(syscall.UTF16ToString(r.buf[:min(int(used/2), len(r.buf))])), &x) == nil {
					t, _ := time.Parse(time.RFC3339Nano, x.System.TimeCreated.At)
					re := model.RawEvent{Chan: ch, Prov: x.System.Provider.Name, ID: x.System.EventID, Level: x.System.Level, T: t.UnixMilli(), Rec: x.System.Record, Data: map[string]string{}}
					for i, d := range x.EventData.Data {
						k := d.Name
						if k == "" {
							k = fmt.Sprintf("#%d", i)
						}
						re.Data[k] = strings.TrimSpace(d.V)
					}
					if len(re.Data) == 0 {
						flatten(x.UserData.Inner, re.Data)
					}
					re.Msg = r.message(re.Prov, ev)
					if re.Msg == "" {
						var p []string
						for _, d := range x.EventData.Data {
							if v := strings.TrimSpace(d.V); v != "" {
								p = append(p, v)
							}
						}
						re.Msg = strings.Join(p, "  ")
					}
					if x.System.Provider.Source != "" && strings.EqualFold(re.Prov, "Microsoft-Windows-Service Control Manager") {
						re.Prov = "Service Control Manager"
					}
					r.last[ch] = max(r.last[ch], re.Rec)
					out = append(out, re)
				}
			}
			pEvtClose.Call(ev)
		}
	}
	return out, nil
}

func flatten(s string, into map[string]string) {
	d := xml.NewDecoder(strings.NewReader(s))
	name := ""
	for {
		t, err := d.Token()
		if err != nil {
			return
		}
		switch v := t.(type) {
		case xml.StartElement:
			name = v.Name.Local
		case xml.CharData:
			if x := strings.TrimSpace(string(v)); x != "" && name != "" {
				into[name] = x
			}
		}
	}
}
