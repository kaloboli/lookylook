//go:build !windows

package devices

import (
	"context"
	"errors"
)

func ReadHardware() (*Hardware, error) { return nil, errors.New("Only on Windows") }

func windowsOffers(context.Context) ([]offered, error) { return nil, errors.New("only on Windows") }
