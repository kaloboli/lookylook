//go:build !windows

package app

import (
	"context"
	"errors"
)

func readHardware() (*Hardware, error) { return nil, errors.New("Only on Windows") }

func windowsOffers(context.Context) ([]offered, error) { return nil, errors.New("only on Windows") }
