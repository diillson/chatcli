/*
 * ChatCLI - Scheduler: who runs the jobs of a data directory
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */

/*
 * Every chatcli of a user shares one scheduler data directory. A session
 * with no daemon around runs the jobs itself; a daemon runs them for every
 * session. The two must never run the same store at once, or a job fires
 * twice.
 *
 * This file is the hand-over between them. Each process that runs jobs
 * leaves a record under <data dir>/executors/. A daemon that starts leaves
 * its own record first — that is its claim — and waits until the sessions'
 * records are gone; a session that sees a daemon's record stops running
 * jobs, removes its own and becomes a client of the daemon.
 *
 * A record names a process id, and a record whose process is gone is
 * ignored and removed: a chatcli that was killed cannot hold the store.
 */
package scheduler

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Executor kinds written to an ExecutorRecord.
const (
	// ExecutorSession is a chatcli that runs the jobs inside its own
	// process (the interactive terminal, the gateway).
	ExecutorSession = "session"
	// ExecutorDaemon is the detached scheduler daemon.
	ExecutorDaemon = "daemon"
)

// executorsDirName is the folder of executor records inside the data dir.
const executorsDirName = "executors"

// ExecutorRecord says which process runs (or is about to run) the jobs of
// a data directory.
type ExecutorRecord struct {
	PID       int       `json:"pid"`
	Kind      string    `json:"kind"`
	StartedAt time.Time `json:"started_at"`
}

func executorPath(dataDir string, pid int) string {
	return filepath.Join(dataDir, executorsDirName, strconv.Itoa(pid)+".json")
}

// RegisterExecutor records this process as one that runs the jobs of
// dataDir. The returned function removes the record; it is safe to call
// more than once.
func RegisterExecutor(dataDir, kind string) (release func(), err error) {
	dir := filepath.Join(dataDir, executorsDirName)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, fmt.Errorf("scheduler: executors dir: %w", err)
	}
	rec := ExecutorRecord{PID: os.Getpid(), Kind: kind, StartedAt: time.Now()}
	data, err := json.Marshal(rec)
	if err != nil {
		return nil, fmt.Errorf("scheduler: executor record: %w", err)
	}
	path := executorPath(dataDir, rec.PID)
	// Written whole under another name and renamed: a reader never sees
	// half a record.
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return nil, fmt.Errorf("scheduler: executor record: %w", err)
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return nil, fmt.Errorf("scheduler: executor record: %w", err)
	}
	return func() { _ = os.Remove(path) }, nil
}

// LiveExecutors lists the processes recorded as running the jobs of
// dataDir that are still alive, oldest first. Records of processes that
// are gone, and records that cannot be read, are removed on the way.
func LiveExecutors(dataDir string) []ExecutorRecord {
	dir := filepath.Join(dataDir, executorsDirName)
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var out []ExecutorRecord
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() || !strings.HasSuffix(name, ".json") {
			continue
		}
		path := filepath.Join(dir, name)
		data, err := os.ReadFile(path) // #nosec G304 -- a file of the scheduler's own data dir
		if err != nil {
			continue
		}
		var rec ExecutorRecord
		// The file name is the truth about the pid: a record copied or
		// edited to name another process is not believed.
		if json.Unmarshal(data, &rec) != nil || strconv.Itoa(rec.PID)+".json" != name || !processAlive(rec.PID) {
			_ = os.Remove(path)
			continue
		}
		out = append(out, rec)
	}
	sort.Slice(out, func(i, k int) bool { return out[i].StartedAt.Before(out[k].StartedAt) })
	return out
}

// ClaimingDaemon returns the live daemon that runs, or is taking over, the
// jobs of dataDir.
func ClaimingDaemon(dataDir string) (ExecutorRecord, bool) {
	for _, rec := range LiveExecutors(dataDir) {
		if rec.Kind == ExecutorDaemon {
			return rec, true
		}
	}
	return ExecutorRecord{}, false
}

// otherExecutors lists the live executors that are not this process.
func otherExecutors(dataDir string) []ExecutorRecord {
	self := os.Getpid()
	var out []ExecutorRecord
	for _, rec := range LiveExecutors(dataDir) {
		if rec.PID != self {
			out = append(out, rec)
		}
	}
	return out
}

// AwaitSoleExecutor blocks until this process is the only one recorded as
// running the jobs of dataDir, checking every poll. When ctx ends first it
// returns the executors still standing, so the caller can name them.
func AwaitSoleExecutor(ctx context.Context, dataDir string, poll time.Duration) ([]ExecutorRecord, error) {
	if poll <= 0 {
		poll = 250 * time.Millisecond
	}
	ticker := time.NewTicker(poll)
	defer ticker.Stop()
	for {
		others := otherExecutors(dataDir)
		if len(others) == 0 {
			return nil, nil
		}
		select {
		case <-ctx.Done():
			return others, ctx.Err()
		case <-ticker.C:
		}
	}
}
