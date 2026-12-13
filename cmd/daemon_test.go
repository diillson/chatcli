/*
 * ChatCLI - Command Line Interface for LLM interaction
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */

package cmd

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/diillson/chatcli/llm/manager"
	"go.uber.org/zap"
)

// Only the foreground `start` boots the providers. Asking a daemon for its
// status, or stopping it, must stay as light as it was.
func TestDaemonSubcommandsBootTheProvidersOnlyToStart(t *testing.T) {
	sockDir, err := os.MkdirTemp("", "cs")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(sockDir) })
	socket := filepath.Join(sockDir, "s.sock")
	t.Setenv("CHATCLI_SCHEDULER_DATA_DIR", t.TempDir())

	booted := 0
	bootErr := errors.New("providers not configured")
	newManager := func() (manager.LLMManager, error) {
		booted++
		return nil, bootErr
	}
	ctx := context.Background()
	logger := zap.NewNop()

	for _, args := range [][]string{
		{"status", "--socket", socket},
		{"ping", "--socket", socket},
		{"stop", "--socket", socket},
		{"install"},
		{"help"},
		{"nonsense"},
	} {
		_ = RunDaemonWith(ctx, args, logger, newManager)
		if booted != 0 {
			t.Fatalf("daemon %s booted the providers", args[0])
		}
	}

	// The foreground start does boot them, and reports why it cannot.
	err = RunDaemonWith(ctx, []string{"start", "--socket", socket}, logger, newManager)
	if booted != 1 || !errors.Is(err, bootErr) {
		t.Fatalf("start must boot the providers once and surface the failure, booted=%d err=%v", booted, err)
	}
}

func TestLastLogLineIsTheReasonADaemonGave(t *testing.T) {
	path := filepath.Join(t.TempDir(), "daemon.log")
	if err := os.WriteFile(path, []byte("booting\n\nError: no provider configured\n\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := lastLogLine(path); got != "Error: no provider configured" {
		t.Fatalf("got %q", got)
	}
	if got := lastLogLine(filepath.Join(t.TempDir(), "missing.log")); got == "" {
		t.Fatal("a missing log must be reported, not answered with nothing")
	}
}

func TestDaemonUnitTemplateFitsThePlatform(t *testing.T) {
	launchd := daemonUnitTemplate("darwin", "/usr/local/bin/chatcli", "/tmp/s.sock", "ana")
	for _, want := range []string{"<plist", "LaunchAgents", "<string>/usr/local/bin/chatcli</string>", "<string>/tmp/s.sock</string>", "KeepAlive"} {
		if !strings.Contains(launchd, want) {
			t.Errorf("launchd template misses %q", want)
		}
	}
	systemd := daemonUnitTemplate("linux", "/usr/local/bin/chatcli", "/tmp/s.sock", "ana")
	for _, want := range []string{"[Service]", "ExecStart=/usr/local/bin/chatcli daemon start --socket /tmp/s.sock", "systemctl --user", "Restart=on-failure"} {
		if !strings.Contains(systemd, want) {
			t.Errorf("systemd template misses %q", want)
		}
	}
	if strings.Contains(systemd, "<plist") || strings.Contains(launchd, "[Service]") {
		t.Error("each platform gets its own init system's unit")
	}
	windows := daemonUnitTemplate("windows", `C:\chatcli.exe`, `C:\s.sock`, "ana")
	if !strings.Contains(windows, "schtasks") {
		t.Errorf("windows gets a scheduled task, got:\n%s", windows)
	}
}
