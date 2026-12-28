//go:build !windows

package main

func tuneIO(func() (*Hardware, error)) TuneIO { return nil }
