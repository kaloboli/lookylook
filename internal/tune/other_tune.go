//go:build !windows

package tune

import "lookylook/internal/devices"

func System(func() (*devices.Hardware, error)) IO { return nil }
