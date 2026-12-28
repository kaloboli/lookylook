//go:build !windows

package app

import "lookylook/internal/devices"

func tuneIO(func() (*devices.Hardware, error)) TuneIO { return nil }
