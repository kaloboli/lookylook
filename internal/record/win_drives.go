//go:build windows

package record

import (
	"fmt"
	"slices"
	"syscall"
	"time"
	"unsafe"

	"lookylook/internal/decode"
	"lookylook/internal/model"
	"lookylook/internal/win"
)

var procPowerState = win.Kernel32.NewProc("GetDevicePowerState")

const (
	askStorage  = 0x2D1400 // IOCTL_STORAGE_QUERY_PROPERTY
	askModel    = 0        // StorageDeviceProperty
	askWarmth   = 52       // StorageDeviceTemperatureProperty
	mostDrives  = 24
	driveSilent = "None of the drives says how warm it is"
)

// driveLoop asks every drive how warm it is. Drives change slowly, and a slow
// one can take its time to answer, so this is kept apart from the rest.
func (r *Recorder) driveLoop() error {
	return r.every(15*time.Second, func() error {
		old, now := r.drives.Load(), driveWarmth()
		if old == nil || !slices.Equal(*old, now) {
			r.drives.Store(&now)
		}
		if len(now) == 0 {
			r.hub.Source("drives", "Drive temperatures", 2, driveSilent)
		} else {
			r.hub.Source("drives", "Drive temperatures", 1, model.Plural(len(now), "drive", "drives")+", from their own sensors")
		}
		return nil
	})
}

func driveWarmth() []model.DriveT {
	var out []model.DriveT
	b := make([]byte, 1024)
	for i := 0; i < mostDrives; i++ {
		// Asking for no access at all is enough for these questions, and needs no rights.
		h, err := syscall.CreateFile(syscall.StringToUTF16Ptr(fmt.Sprintf(`\\.\PhysicalDrive%d`, i)), 0, syscall.FILE_SHARE_READ|syscall.FILE_SHARE_WRITE, nil, syscall.OPEN_EXISTING, 0, 0)
		if err != nil {
			continue
		}
		on := int32(1)
		procPowerState.Call(uintptr(h), uintptr(unsafe.Pointer(&on)))
		if on != 0 { // never wake a drive to ask it this
			if c := decode.DriveTemp(askDrive(h, askWarmth, b)); c > 0 {
				name := decode.DriveModel(askDrive(h, askModel, b))
				if name == "" {
					name = fmt.Sprintf("Drive %d", i)
				}
				for _, o := range out { // two of the same kind
					if o.N == name {
						name = fmt.Sprintf("%s (drive %d)", name, i)
						break
					}
				}
				out = append(out, model.DriveT{N: name, C: c})
			}
		}
		syscall.CloseHandle(h)
	}
	return out
}

func askDrive(h syscall.Handle, what uint32, b []byte) []byte {
	q := [3]uint32{what} // the property, and "tell me" as the kind of question
	var n uint32
	if syscall.DeviceIoControl(h, askStorage, (*byte)(unsafe.Pointer(&q[0])), 12, &b[0], uint32(len(b)), &n, nil) != nil {
		return nil
	}
	return b[:min(int(n), len(b))]
}
