/*
 * ChatCLI - Scheduler sinks: a SQLite database
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */
package sink

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/diillson/chatcli/cli/scheduler"
	"github.com/diillson/chatcli/utils"
	_ "modernc.org/sqlite" // the driver
)

// SQLite inserts each result as a row of a table it creates when missing:
// "sqlite:~/bots.db" (table bot_results) or "sqlite:~/bots.db#my_table".
type SQLite struct{}

// Schemes implements scheduler.Sink.
func (SQLite) Schemes() []string { return []string{"sqlite"} }

const sqliteDefaultTable = "bot_results"

var sqliteTable = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]{0,62}$`)

func sqliteParts(target string) (path, table string, err error) {
	rest := strings.TrimPrefix(strings.TrimSpace(target), "sqlite:")
	rest = strings.TrimPrefix(rest, "//")
	path, table, _ = strings.Cut(rest, "#")
	if table == "" {
		table = sqliteDefaultTable
	}
	if !sqliteTable.MatchString(table) {
		return "", "", fmt.Errorf("%q is not a table name (letters, digits and _)", table)
	}
	return path, table, nil
}

// Check implements scheduler.Sink.
func (SQLite) Check(target string) (string, error) {
	path, table, err := sqliteParts(target)
	if err != nil {
		return "", err
	}
	if _, err := resolvePath(path); err != nil {
		return "", err
	}
	if table == sqliteDefaultTable {
		return "sqlite:" + path, nil
	}
	return "sqlite:" + path + "#" + table, nil
}

// Deliver implements scheduler.Sink.
func (SQLite) Deliver(ctx context.Context, target string, _ []string, rec scheduler.DeliveryRecord) error {
	raw, table, err := sqliteParts(target)
	if err != nil {
		return err
	}
	path, err := resolvePath(raw)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	if err := utils.RestrictSQLiteFiles(path); err != nil {
		return err
	}
	db, err := sql.Open("sqlite", "file:"+path+"?_pragma=busy_timeout(5000)")
	if err != nil {
		return err
	}
	defer func() { _ = db.Close() }()
	// The table name passed sqliteTable: it holds nothing to escape.
	create := `CREATE TABLE IF NOT EXISTS "` + table + `" (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		delivered_at TEXT NOT NULL, job TEXT NOT NULL, job_id TEXT NOT NULL, run TEXT NOT NULL,
		outcome TEXT NOT NULL, started_at TEXT NOT NULL, finished_at TEXT NOT NULL,
		duration_ms INTEGER NOT NULL, model TEXT, result TEXT, error TEXT)` // #nosec G202 -- the table name matched sqliteTable (letters, digits, underscore); a table name cannot be a bound parameter
	if _, err := db.ExecContext(ctx, create); err != nil {
		return err
	}
	insert := `INSERT INTO "` + table + `" (delivered_at, job, job_id, run, outcome, started_at, finished_at, duration_ms, model, result, error)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)` // #nosec G202 -- the table name is validated, every value is bound
	_, err = db.ExecContext(ctx, insert,
		rec.DeliveredAt.UTC().Format(time.RFC3339), rec.Job, string(rec.JobID), rec.Run, string(rec.Outcome),
		rec.StartedAt.UTC().Format(time.RFC3339), rec.FinishedAt.UTC().Format(time.RFC3339),
		rec.DurationMS, rec.Model, rec.Result, rec.Error)
	return err
}
