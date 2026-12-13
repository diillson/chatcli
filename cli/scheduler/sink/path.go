/*
 * ChatCLI - Scheduler sinks: where a job may write on disk
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */
package sink

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/diillson/chatcli/pkg/stateroot"
	"github.com/diillson/chatcli/utils"
)

// systemRoots are directories no job writes under.
var systemRoots = []string{"/etc", "/bin", "/sbin", "/usr", "/boot", "/dev", "/proc", "/sys", "/System", "/Library", "/private/etc"}

// resolvePath turns the path of a target into the file to write, or says
// why a job may not write there. A job is created once and runs
// unattended from then on, by a process whose working directory is not
// the one the job was created in: the path must be absolute (or start
// with ~), and it may not be a credential, a file of chatcli's own state
// or a system file.
func resolvePath(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", errors.New("a path is required")
	}
	expanded, err := utils.ExpandPath(raw)
	if err != nil {
		return "", err
	}
	if !filepath.IsAbs(expanded) {
		return "", fmt.Errorf("%q must be an absolute path or start with ~/", raw)
	}
	path := filepath.Clean(expanded)
	if utils.IsSensitivePath(path) {
		return "", fmt.Errorf("%q is a credential location: a job does not write there", raw)
	}
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		if within(path, stateroot.Under(home)) {
			return "", fmt.Errorf("%q is inside chatcli's own state: a job does not write there", raw)
		}
	}
	if runtime.GOOS != "windows" {
		for _, root := range systemRoots {
			if within(path, root) {
				return "", fmt.Errorf("%q is a system location: a job does not write there", raw)
			}
		}
	}
	if info, err := os.Lstat(path); err == nil {
		if info.Mode()&os.ModeSymlink != 0 {
			return "", fmt.Errorf("%q is a symbolic link: name the file itself", raw)
		}
		if !info.Mode().IsRegular() {
			return "", fmt.Errorf("%q is not a regular file", raw)
		}
	}
	return path, nil
}

// within reports whether path is dir or a path under it.
func within(path, dir string) bool {
	rel, err := filepath.Rel(dir, path)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

// openAppend opens path for appending, creating it owner-only with its
// directory when missing.
func openAppend(path string) (*os.File, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, err
	}
	return os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600) // #nosec G304 -- path validated by resolvePath
}
