//go:build windows

package win

import (
	"fmt"
	"syscall"
	"unsafe"
)

type Nvml struct {
	Dev                                 uintptr
	Temp, Mem, Power, Clock, Thr, name_ *syscall.LazyProc
}

func OpenNvml() (*Nvml, string, error) {
	d := Dll("nvml.dll")
	if d.Load() != nil {
		return nil, "", fmt.Errorf("no NVIDIA driver found")
	}
	if r, _, _ := d.NewProc("nvmlInit_v2").Call(); r != 0 {
		return nil, "", fmt.Errorf("nvmlInit returned %d", r)
	}
	n := &Nvml{Temp: d.NewProc("nvmlDeviceGetTemperature"), Mem: d.NewProc("nvmlDeviceGetMemoryInfo"), Power: d.NewProc("nvmlDeviceGetPowerUsage"),
		Clock: d.NewProc("nvmlDeviceGetClockInfo"), Thr: d.NewProc("nvmlDeviceGetCurrentClocksThrottleReasons"), name_: d.NewProc("nvmlDeviceGetName")}
	if r, _, _ := d.NewProc("nvmlDeviceGetHandleByIndex_v2").Call(0, uintptr(unsafe.Pointer(&n.Dev))); r != 0 {
		return nil, "", fmt.Errorf("no NVIDIA card answered (%d)", r)
	}
	b := make([]byte, 96)
	n.name_.Call(n.Dev, uintptr(unsafe.Pointer(&b[0])), 96)
	i := 0
	for i < 96 && b[i] != 0 {
		i++
	}
	return n, string(b[:i]), nil
}
