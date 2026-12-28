//go:build !windows

package app

func tuneIO(func() (*Hardware, error)) TuneIO { return nil }
