/*
 * ChatCLI - Scheduler: the built-in delivery sinks
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */
package sink

import (
	"bufio"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/diillson/chatcli/cli/scheduler"
)

func record() scheduler.DeliveryRecord {
	at := time.Date(2026, 12, 13, 9, 0, 0, 0, time.UTC)
	return scheduler.DeliveryRecord{
		Job: "pr-digest", JobID: "abc123", Run: "r1", Outcome: scheduler.OutcomeSuccess,
		StartedAt: at, FinishedAt: at.Add(2 * time.Second), DurationMS: 2000, Model: "CLAUDEAI:claude-sonnet-5-5",
		Result: "=2 open PRs", DeliveredAt: at.Add(3 * time.Second), Text: "[pr-digest]\n=2 open PRs",
	}
}

func TestFileSinkWritesTheShapeOfTheExtension(t *testing.T) {
	dir := t.TempDir()
	ctx := context.Background()
	deliver := func(name string) string {
		t.Helper()
		path := filepath.Join(dir, "out", name)
		for i := 0; i < 2; i++ {
			if err := (File{}).Deliver(ctx, "file:"+path, nil, record()); err != nil {
				t.Fatalf("%s: %v", name, err)
			}
		}
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if info, _ := os.Stat(path); info.Mode().Perm() != 0o600 {
			t.Errorf("%s must be owner-only, got %v", name, info.Mode().Perm())
		}
		return string(data)
	}
	lines := strings.Split(strings.TrimSpace(deliver("results.jsonl")), "\n")
	var rec scheduler.DeliveryRecord
	if len(lines) != 2 || json.Unmarshal([]byte(lines[1]), &rec) != nil || rec.Job != "pr-digest" || rec.DurationMS != 2000 {
		t.Errorf("one JSON record per line, appended: %q", lines)
	}
	csv := strings.Split(strings.TrimSpace(deliver("results.csv")), "\n")
	if len(csv) != 3 || !strings.HasPrefix(csv[0], "delivered_at,job,") || !strings.Contains(csv[1], "'=2 open PRs") {
		t.Errorf("a header once, a row per result, no cell a spreadsheet would run: %q", csv)
	}
	if latest := deliver("latest.json"); json.Unmarshal([]byte(latest), &rec) != nil || strings.Count(latest, `"job"`) != 1 {
		t.Errorf("the latest record alone: %s", latest)
	}
	if text := deliver("notes.md"); strings.Count(text, "## pr-digest · ") != 2 || !strings.Contains(text, "=2 open PRs") {
		t.Errorf("a text block per result: %s", text)
	}
}

// A job is created once and writes unattended from then on: where it may
// write is decided when it is created, and again when it writes.
func TestSinksRefuseWhereAJobMayNotWrite(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	link := filepath.Join(home, "link.jsonl")
	if err := os.Symlink(filepath.Join(home, "elsewhere"), link); err != nil {
		t.Skip("no symbolic links here")
	}
	for _, target := range []string{
		"file:relative/out.jsonl", "file:", "file:~/.ssh/authorized_keys", "file:~/.aws/credentials",
		"file:~/.chatcli/scheduler/x.jsonl", "file:/etc/cron.d/job", "file:" + link, "file:" + home,
	} {
		if _, err := (File{}).Check(target); err == nil {
			t.Errorf("%s must be refused", target)
		}
		if err := (File{}).Deliver(context.Background(), target, nil, record()); err == nil {
			t.Errorf("%s must be refused when writing too", target)
		}
	}
	if got, err := (File{}).Check("file:~/reports/out.jsonl"); err != nil || got != "file:~/reports/out.jsonl" {
		t.Errorf("a path under the home is kept as written: %q, %v", got, err)
	}
	if got, err := (File{}).Check("file:///" + strings.TrimPrefix(home, "/") + "/a.md"); err != nil || !strings.HasPrefix(got, "file:/") {
		t.Errorf("the file:/// form: %q, %v", got, err)
	}
	for _, target := range []string{"sqlite:~/.ssh/x.db", "sqlite:rel.db", "sqlite:~/ok.db#drop table", "sqlite:~/ok.db#1bad"} {
		if _, err := (SQLite{}).Check(target); err == nil {
			t.Errorf("%s must be refused", target)
		}
	}
}

func TestSQLiteSinkInsertsARowPerResult(t *testing.T) {
	path := filepath.Join(t.TempDir(), "db", "bots.db")
	ctx := context.Background()
	for _, target := range []string{"sqlite:" + path, "sqlite:" + path, "sqlite:" + path + "#digests"} {
		if err := (SQLite{}).Deliver(ctx, target, nil, record()); err != nil {
			t.Fatalf("%s: %v", target, err)
		}
	}
	db, err := sql.Open("sqlite", "file:"+path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	var n int
	var job, result string
	if err := db.QueryRow(`SELECT count(*), max(job), max(result) FROM bot_results`).Scan(&n, &job, &result); err != nil || n != 2 || job != "pr-digest" || result != "=2 open PRs" {
		t.Fatalf("two rows in the default table: %d %q %q, %v", n, job, result, err)
	}
	if err := db.QueryRow(`SELECT count(*) FROM digests`).Scan(&n); err != nil || n != 1 {
		t.Fatalf("one row in the named table: %d, %v", n, err)
	}
	if got, _ := (SQLite{}).Check("sqlite:" + path + "#bot_results"); got != "sqlite:"+path {
		t.Errorf("the default table is not written out: %q", got)
	}
}

func TestHTTPSinkPostsTheRecord(t *testing.T) {
	var mu sync.Mutex
	var got scheduler.DeliveryRecord
	var auth, ctype string
	status := http.StatusAccepted
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		body, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(body, &got)
		auth, ctype = r.Header.Get("Authorization"), r.Header.Get("Content-Type")
		w.WriteHeader(status)
		_, _ = w.Write([]byte("quota   exceeded\nfor this key"))
	}))
	defer srv.Close()
	ctx := context.Background()
	if err := (HTTP{}).Deliver(ctx, srv.URL+"/ingest", []string{"Authorization: Bearer s3cret"}, record()); err != nil {
		t.Fatal(err)
	}
	if got.Job != "pr-digest" || got.Text == "" || auth != "Bearer s3cret" || ctype != "application/json" {
		t.Errorf("the record as JSON, with the headers: %+v auth=%q type=%q", got, auth, ctype)
	}
	mu.Lock()
	status = http.StatusTooManyRequests
	mu.Unlock()
	err := (HTTP{}).Deliver(ctx, srv.URL, nil, record())
	if err == nil || !strings.Contains(err.Error(), "status 429: quota exceeded for this key") {
		t.Errorf("a refusal says the status and what the server answered: %v", err)
	}
	// A failure never repeats the credentials of the address.
	err = (HTTP{}).Deliver(ctx, "http://user:hunter2@127.0.0.1:1/x", nil, record())
	if err == nil || strings.Contains(err.Error(), "hunter2") {
		t.Errorf("the error must not carry the password: %v", err)
	}
	for _, bad := range []string{"https://", "https://exa mple.com/x"} {
		if _, err := (HTTP{}).Check(bad); err == nil {
			t.Errorf("%q is not an address", bad)
		}
	}
	if _, err := (HTTP{}).Check("https://u:${CHATCLI_DELIVER_PASS}@example.com/in"); err != nil {
		t.Errorf("a secret written as a variable is a valid address: %v", err)
	}
}

// fakeRedis answers like a Redis server and records the commands it got.
func fakeRedis(t *testing.T, password string) (addr string, commands func() [][]string) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	var mu sync.Mutex
	var seen [][]string
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go func() {
				defer func() { _ = conn.Close() }()
				r := bufio.NewReader(conn)
				for {
					args, err := readRedisCommand(r)
					if err != nil {
						return
					}
					mu.Lock()
					seen = append(seen, args)
					mu.Unlock()
					switch {
					case args[0] == "AUTH" && args[len(args)-1] != password:
						_, _ = conn.Write([]byte("-WRONGPASS invalid username-password pair\r\n"))
					case args[0] == "XADD":
						_, _ = conn.Write([]byte("$3\r\n1-0\r\n"))
					case args[0] == "RPUSH" || args[0] == "PUBLISH":
						_, _ = conn.Write([]byte(":1\r\n"))
					default:
						_, _ = conn.Write([]byte("+OK\r\n"))
					}
				}
			}()
		}
	}()
	return ln.Addr().String(), func() [][]string {
		mu.Lock()
		defer mu.Unlock()
		return append([][]string(nil), seen...)
	}
}

func readRedisCommand(r *bufio.Reader) ([]string, error) {
	head, err := r.ReadString('\n')
	if err != nil {
		return nil, err
	}
	var n int
	if _, err := fmt.Sscan(strings.TrimSpace(head[1:]), &n); err != nil {
		return nil, err
	}
	args := make([]string, 0, n)
	for i := 0; i < n; i++ {
		size, err := r.ReadString('\n')
		if err != nil {
			return nil, err
		}
		var l int
		if _, err := fmt.Sscan(strings.TrimSpace(size[1:]), &l); err != nil {
			return nil, err
		}
		buf := make([]byte, l+2)
		if _, err := io.ReadFull(r, buf); err != nil {
			return nil, err
		}
		args = append(args, string(buf[:l]))
	}
	return args, nil
}

func TestRedisSinkSpeaksToTheServer(t *testing.T) {
	addr, commands := fakeRedis(t, "hunter2")
	ctx := context.Background()
	for _, target := range []string{
		"redis://:hunter2@" + addr,
		"redis://app:hunter2@" + addr + "/3#stream:digests",
		"redis://:hunter2@" + addr + "#channel:live",
		"redis://:hunter2@" + addr + "#key:latest",
		"redis://:hunter2@" + addr + "#plain-list",
	} {
		if err := (Redis{}).Deliver(ctx, target, nil, record()); err != nil {
			t.Fatalf("%s: %v", target, err)
		}
	}
	var verbs []string
	for _, c := range commands() {
		verbs = append(verbs, c[0])
	}
	want := "AUTH RPUSH AUTH SELECT XADD AUTH PUBLISH AUTH SET AUTH RPUSH"
	if got := strings.Join(verbs, " "); got != want {
		t.Fatalf("commands:\n got %s\nwant %s", got, want)
	}
	all := commands()
	if all[1][1] != "chatcli:results:pr-digest" || !strings.Contains(all[1][2], `"job":"pr-digest"`) {
		t.Errorf("with no key the result goes to the job's list, as JSON: %v", all[1])
	}
	if all[2][1] != "app" || all[3][1] != "3" || all[4][1] != "digests" || all[4][3] != "record" || all[10][1] != "plain-list" {
		t.Errorf("user, database, stream and bare key: %v %v %v %v", all[2], all[3], all[4], all[10])
	}
	if err := (Redis{}).Deliver(ctx, "redis://:wrong@"+addr, nil, record()); err == nil || !strings.Contains(err.Error(), "WRONGPASS") {
		t.Errorf("a refused password is the error: %v", err)
	}
	for _, bad := range []string{"redis://", "redis://host/notanumber", "redis://host#queue:key", "redis://host#list:"} {
		if _, err := (Redis{}).Check(bad); err == nil {
			t.Errorf("%q must be refused", bad)
		}
	}
	if _, err := (Redis{}).Check("rediss://:${CHATCLI_DELIVER_REDIS}@cache.example.com:6380/0#list:k"); err != nil {
		t.Errorf("a password written as a variable: %v", err)
	}
	if refuseLinkLocal("tcp", "169.254.169.254:6379", nil) == nil || refuseLinkLocal("tcp", "127.0.0.1:6379", nil) != nil {
		t.Error("the metadata address is refused, a local server is not")
	}
	if got := strings.Join(scheduler.SinkSchemes(), " "); got != "dynamodb file http https mongodb mongodb+srv redis rediss sqlite" {
		t.Errorf("the registered sinks: %s", got)
	}
}
