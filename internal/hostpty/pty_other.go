//go:build !darwin && !linux

package hostpty

import (
	"os"
	"syscall"
)

// Supported reports whether the host has pseudo-terminals Open can open.
const Supported = false

// Open reports that the host has no pseudo-terminals govax can open.
func Open() (*os.File, string, error) { return nil, "", ErrUnsupported }

func setSize(*os.File, int, int) error         { return ErrUnsupported }
func sessionAttr() *syscall.SysProcAttr         { return nil }
func signalGroup(int, syscall.Signal) error     { return ErrUnsupported }
