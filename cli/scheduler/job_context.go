/*
 * ChatCLI - Command Line Interface for LLM interaction
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */

package scheduler

import (
	"context"
	"errors"
	"os"
	"regexp"
	"strings"
)

// jobTagsKey scopes the tags of the firing job carried on a context.
type jobTagsKey struct{}

// WithJobTags returns ctx carrying the tags of the job whose action runs
// under it. The dispatcher installs it for every action, so what a job
// starts can recover what its creator recorded on it — a job is created
// under one context and fires, much later, under the dispatcher's.
func WithJobTags(ctx context.Context, tags map[string]string) context.Context {
	if len(tags) == 0 {
		return ctx
	}
	return context.WithValue(ctx, jobTagsKey{}, tags)
}

// JobTagsFrom returns the tags of the job firing under ctx, nil when ctx
// is not a job's. The map is the job's own copy: read it, do not write.
func JobTagsFrom(ctx context.Context) map[string]string {
	tags, _ := ctx.Value(jobTagsKey{}).(map[string]string)
	return tags
}

// tagsCopy snapshots the job's tags under its lock.
func (j *Job) tagsCopy() map[string]string {
	j.mu.Lock()
	defer j.mu.Unlock()
	if len(j.Tags) == 0 {
		return nil
	}
	out := make(map[string]string, len(j.Tags))
	for k, v := range j.Tags {
		out[k] = v
	}
	return out
}

// storedJobID is what a job id may look like before it is used as a file
// name: ids come from snapshots on disk here, not only from this process.
var storedJobID = regexp.MustCompile(`^[A-Za-z0-9._-]{1,128}$`)

// StoredJob reads a job from the store on disk, whether or not this
// process ever loaded it. The data directory is shared by every chatcli of
// the user, and each keeps in memory only what it enqueued or replayed at
// start: a job another process created is unknown to Query yet durable
// here, and fires when a scheduler next replays the store. Read-only: it
// never quarantines or rewrites a record. ErrJobNotFound means the store
// holds no such job; any other error means this process cannot tell.
func (s *Scheduler) StoredJob(id JobID) (*Job, error) {
	if s == nil || s.wal == nil {
		return nil, errors.New("scheduler: no store to read")
	}
	if !storedJobID.MatchString(string(id)) {
		return nil, ErrJobNotFound
	}
	j, err := s.wal.Read(id)
	if errors.Is(err, os.ErrNotExist) {
		return nil, ErrJobNotFound
	}
	if err != nil {
		return nil, err
	}
	return j, nil
}

// ReservedTagPrefix is the namespace of the job tags chatcli sets itself.
// They carry trust — whose state a job acts on when it fires — so no input
// may set one: not a tool call, not a --tag, in any spelling. They reach a
// job only through WithTrustedJobTags.
const ReservedTagPrefix = "chatcli."

// reservedTag reports whether key is in the reserved namespace, however
// it is cased or padded.
func reservedTag(key string) bool {
	return strings.HasPrefix(strings.ToLower(strings.TrimSpace(key)), ReservedTagPrefix)
}

// trustedTagsKey scopes the reserved tags of the job being created.
type trustedTagsKey struct{}

// WithTrustedJobTags returns ctx carrying reserved tags for the job created
// under it. Only tags in the reserved namespace are kept. The context is
// the one channel for them: a caller in this process sets it from what it
// knows about the request, never from the request's own input.
func WithTrustedJobTags(ctx context.Context, tags map[string]string) context.Context {
	added := map[string]string{}
	for k, v := range tags {
		if reservedTag(k) && v != "" {
			added[k] = v
		}
	}
	if len(added) == 0 {
		return ctx
	}
	// Tags already on ctx stay: two layers of a call each add their own
	// (which session created the job, what kind of job it is).
	for k, v := range trustedTagsFrom(ctx) {
		if _, set := added[k]; !set {
			added[k] = v
		}
	}
	return context.WithValue(ctx, trustedTagsKey{}, added)
}

// trustedTagsFrom returns the reserved tags ctx carries, nil when none.
func trustedTagsFrom(ctx context.Context) map[string]string {
	tags, _ := ctx.Value(trustedTagsKey{}).(map[string]string)
	return tags
}

// applyTrustedTags puts the reserved tags ctx carries on job.
func applyTrustedTags(ctx context.Context, job *Job) {
	for k, v := range trustedTagsFrom(ctx) {
		if job.Tags == nil {
			job.Tags = map[string]string{}
		}
		job.Tags[k] = v
	}
}

// StoredJobs returns the jobs in the store on disk that match, whether or
// not this process ever loaded them. Read-only, like StoredJob: nothing in
// the shared directory is quarantined, cleaned or restored. An error means
// the store could not be listed, and this process cannot tell what it
// holds.
func (s *Scheduler) StoredJobs(match func(*Job) bool) ([]*Job, error) {
	if s == nil || s.wal == nil {
		return nil, errors.New("scheduler: no store to read")
	}
	all, err := s.wal.scan()
	if err != nil {
		return nil, err
	}
	out := all[:0]
	for _, j := range all {
		if match == nil || match(j) {
			out = append(out, j)
		}
	}
	return out, nil
}

// PayloadTools is the action payload key carrying the session tools an
// agent run of the job may call.
const PayloadTools = "tools"

type jobToolsKey struct{}

// WithJobTools attaches the tools a job grants to its agent run: builtin
// tools ("@websearch"), MCP tools ("mcp_search_docs"), every tool of an
// MCP server ("mcp:github") or every MCP tool ("mcp"). They ride the
// context so both ways a job starts an agent — the agent_task action and
// a /run, /agent or /coder slash command — reach the run without a change
// to the bridge interface.
func WithJobTools(ctx context.Context, tools []string) context.Context {
	if len(tools) == 0 {
		return ctx
	}
	return context.WithValue(ctx, jobToolsKey{}, append([]string(nil), tools...))
}

// JobToolsFrom returns the tools the job running under ctx grants to its
// agent run, nil when it grants none.
func JobToolsFrom(ctx context.Context) []string {
	tools, _ := ctx.Value(jobToolsKey{}).([]string)
	return tools
}

// NormalizeJobTools cleans a tool grant: trimmed, comma-separated values
// split, empty entries and duplicates dropped, order kept. Names are
// resolved by the process that fires the job, against the tools it has.
func NormalizeJobTools(tools []string) []string {
	seen := make(map[string]bool, len(tools))
	var out []string
	for _, raw := range tools {
		for _, part := range strings.Split(raw, ",") {
			name := strings.TrimSpace(part)
			if name == "" || seen[strings.ToLower(name)] {
				continue
			}
			seen[strings.ToLower(name)] = true
			out = append(out, name)
		}
	}
	return out
}

type jobDeliveryKey struct{}

// withJobDelivery attaches the job's delivery to the context its action
// runs under, so an agent run knows its answer is sent to a chat.
func withJobDelivery(ctx context.Context, d *Delivery) context.Context {
	if d == nil {
		return ctx
	}
	return context.WithValue(ctx, jobDeliveryKey{}, d)
}

// JobDeliveryFrom returns the delivery of the job running under ctx, nil
// when it sends its result nowhere.
func JobDeliveryFrom(ctx context.Context) *Delivery {
	d, _ := ctx.Value(jobDeliveryKey{}).(*Delivery)
	return d.clone()
}
