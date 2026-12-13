//go:build !windows

/*
 * ChatCLI - Scheduler: process liveness (Unix)
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */

package scheduler

import (
	"errors"
	"os"
	"syscall"
)

// processAlive reports whether pid names a running process. A process of
// another user answers EPERM to the probe: it exists.
func processAlive(pid int) bool {
	if pid <= 0 {
		return false
	}
	proc, err := os.FindProcess(pid)
	if err != nil {
		return false
	}
	err = proc.Signal(syscall.Signal(0))
	return err == nil || errors.Is(err, syscall.EPERM)
}
