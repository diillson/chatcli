/*
 * ChatCLI - Command Line Interface for LLM interaction
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */

package pulse

import (
	"encoding/json"
	"os"
	"path/filepath"
	"time"
)

// The lease is how a dashboard asks every chatcli process on the machine to
// start recording, including the ones with no prompt to type into (ACP in an
// IDE, the MCP server, the gateway daemon). Whoever serves a dashboard keeps
// <root>/lease.json renewed; every process polls it and records only while
// it is unexpired. When the last dashboard goes away the lease runs out and
// all of them go quiet again on their own — nothing stays on by accident.

// DefaultLeaseTTL is how long one renewal keeps recording on.
const DefaultLeaseTTL = 30 * time.Second

type leaseFile struct {
	ExpiresAt time.Time `json:"expires_at"`
	Holder    string    `json:"holder,omitempty"`
	// ContentUntil is set by a viewer that asked for the model's reasoning
	// (see AreaThought). It is its own deadline, not a flag, because the
	// lease is one file renewed by every open viewer: a dashboard that did
	// not ask must be able to renew recording without either granting or
	// revoking what another viewer asked for.
	ContentUntil time.Time `json:"content_until,omitempty"`
}

// RenewLease extends recording for ttl from now, on behalf of holder.
func RenewLease(root, holder string, ttl time.Duration) error {
	return writeLease(root, holder, ttl, false)
}

// RenewLeaseWithContent extends recording like RenewLease and, for the same
// ttl, asks the recording processes to include the model's reasoning text.
// Only a viewer the user explicitly opened that way calls it.
func RenewLeaseWithContent(root, holder string, ttl time.Duration) error {
	return writeLease(root, holder, ttl, true)
}

func writeLease(root, holder string, ttl time.Duration, content bool) error {
	if ttl <= 0 {
		ttl = DefaultLeaseTTL
	}
	if err := os.MkdirAll(root, dirPerm); err != nil {
		return err
	}
	now := time.Now()
	next := leaseFile{ExpiresAt: now.Add(ttl), Holder: holder}
	if content {
		next.ContentUntil = next.ExpiresAt
	} else if prev, ok := readLease(root); ok && now.Before(prev.ContentUntil) {
		next.ContentUntil = prev.ContentUntil
	}
	data, err := json.Marshal(next)
	if err != nil {
		return err
	}
	return atomicWrite(filepath.Join(root, leaseFileName), data)
}

// ReleaseLease ends recording now instead of waiting for the TTL.
func ReleaseLease(root string) {
	_ = os.Remove(filepath.Join(root, leaseFileName))
}

// LeaseActive reports whether an unexpired lease exists. A missing or
// unreadable file is simply "no lease".
func LeaseActive(root string, now time.Time) bool {
	l, ok := readLease(root)
	return ok && now.Before(l.ExpiresAt)
}

// LeaseContent reports whether a live lease currently asks for the model's
// reasoning text. It is never true without an active lease.
func LeaseContent(root string, now time.Time) bool {
	l, ok := readLease(root)
	return ok && now.Before(l.ExpiresAt) && now.Before(l.ContentUntil)
}

func readLease(root string) (leaseFile, bool) {
	// #nosec G304 -- fixed file name under the pulse root
	data, err := os.ReadFile(filepath.Join(root, leaseFileName))
	if err != nil {
		return leaseFile{}, false
	}
	var l leaseFile
	if json.Unmarshal(data, &l) != nil {
		return leaseFile{}, false
	}
	return l, true
}
