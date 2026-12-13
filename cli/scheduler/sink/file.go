/*
 * ChatCLI - Scheduler sinks: a file
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */
package sink

import (
	"context"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/diillson/chatcli/cli/scheduler"
)

// File writes each result to a file. The extension picks the shape:
//
//	.jsonl .ndjson   one JSON record per line, appended
//	.csv             one row per result, appended (header on a new file)
//	.json            the latest record alone, replacing the file
//	anything else    a text block per result, appended
type File struct{}

// Schemes implements scheduler.Sink.
func (File) Schemes() []string { return []string{"file"} }

// filePath is the path of a file target: "file:~/x", "file:/x" or
// "file:///x".
func filePath(target string) string {
	p := strings.TrimPrefix(strings.TrimSpace(target), "file:")
	if strings.HasPrefix(p, "///") {
		p = p[2:]
	}
	return p
}

// Check implements scheduler.Sink.
func (File) Check(target string) (string, error) {
	p := filePath(target)
	if _, err := resolvePath(p); err != nil {
		return "", err
	}
	return "file:" + p, nil
}

// Deliver implements scheduler.Sink.
func (File) Deliver(_ context.Context, target string, _ []string, rec scheduler.DeliveryRecord) error {
	path, err := resolvePath(filePath(target))
	if err != nil {
		return err
	}
	switch strings.ToLower(filepath.Ext(path)) {
	case ".jsonl", ".ndjson":
		line, err := json.Marshal(rec)
		if err != nil {
			return err
		}
		return appendBytes(path, append(line, '\n'))
	case ".csv":
		return appendCSV(path, rec)
	case ".json":
		return replaceJSON(path, rec)
	}
	return appendBytes(path, []byte(textBlock(rec)))
}

func appendBytes(path string, data []byte) error {
	f, err := openAppend(path)
	if err != nil {
		return err
	}
	if _, err := f.Write(data); err != nil {
		_ = f.Close()
		return err
	}
	return f.Close()
}

// textBlock is one result as text: a heading, then the result.
func textBlock(rec scheduler.DeliveryRecord) string {
	body := rec.Result
	if rec.Outcome != scheduler.OutcomeSuccess && rec.Error != "" {
		body = rec.Error
	}
	return fmt.Sprintf("## %s · %s · %s\n\n%s\n\n", rec.Job, rec.FinishedAt.Local().Format(time.RFC3339), rec.Outcome, strings.TrimSpace(body))
}

var csvHeader = []string{"delivered_at", "job", "job_id", "run", "outcome", "started_at", "finished_at", "duration_ms", "model", "result", "error"}

// csvCell keeps a spreadsheet from running a cell as a formula.
func csvCell(s string) string {
	if s != "" && strings.ContainsRune("=+-@\t\r", rune(s[0])) {
		return "'" + s
	}
	return s
}

func appendCSV(path string, rec scheduler.DeliveryRecord) error {
	info, statErr := os.Stat(path)
	fresh := statErr != nil || info.Size() == 0
	f, err := openAppend(path)
	if err != nil {
		return err
	}
	w := csv.NewWriter(f)
	if fresh {
		_ = w.Write(csvHeader)
	}
	_ = w.Write([]string{
		rec.DeliveredAt.UTC().Format(time.RFC3339), csvCell(rec.Job), string(rec.JobID), rec.Run, string(rec.Outcome),
		rec.StartedAt.UTC().Format(time.RFC3339), rec.FinishedAt.UTC().Format(time.RFC3339),
		strconv.FormatInt(rec.DurationMS, 10), csvCell(rec.Model), csvCell(rec.Result), csvCell(rec.Error),
	})
	w.Flush()
	if err := w.Error(); err != nil {
		_ = f.Close()
		return err
	}
	return f.Close()
}

// replaceJSON writes the record as the whole file, through a temporary
// file so a reader never sees half of it.
func replaceJSON(path string, rec scheduler.DeliveryRecord) error {
	data, err := json.MarshalIndent(rec, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, append(data, '\n'), 0o600); err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}
