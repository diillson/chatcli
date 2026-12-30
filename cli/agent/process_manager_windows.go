//go:build windows

package agent

import (
	"fmt"
	"os/exec"
	"strconv"
	"time"
)

func (pm *ProcessManager) terminateProcessTreeImpl(cmd *exec.Cmd, timeout time.Duration) error {
	pid := cmd.Process.Pid

	// On Windows, use taskkill /T (tree kill) with /F (force) after timeout
	// First try graceful termination
	graceful := exec.Command("taskkill", "/PID", strconv.Itoa(pid), "/T")
	if err := graceful.Run(); err != nil {
		pm.logger.Debug("graceful taskkill failed, process may have already exited")
	}

	// Wait for graceful shutdown
	done := make(chan error, 1)
	go func() {
		done <- cmd.Wait()
	}()

	select {
	case <-done:
		return nil
	case <-time.After(timeout):
		pm.logger.Warn("process did not exit after taskkill, using /F flag")
		force := exec.Command("taskkill", "/PID", strconv.Itoa(pid), "/T", "/F")
		if err := force.Run(); err != nil {
			return fmt.Errorf("force taskkill failed: %w", err)
		}
		<-done
		return nil
	}
}

// SetProcessGroup is a no-op on Windows (process groups work differently).
func SetProcessGroup(cmd *exec.Cmd) {
	// On Windows, CREATE_NEW_PROCESS_GROUP is handled differently.
	// taskkill /T handles the tree kill.
}

// KillProcessTree force-kills the command and every process it started.
// Safe to call when the process never started or already exited.
func KillProcessTree(cmd *exec.Cmd) {
	if cmd == nil || cmd.Process == nil {
		return
	}
	kill := exec.Command("taskkill", "/PID", strconv.Itoa(cmd.Process.Pid), "/T", "/F") //#nosec G204 -- fixed binary, numeric pid
	if err := kill.Run(); err != nil {
		_ = cmd.Process.Kill()
	}
}
