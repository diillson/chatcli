/*
 * ChatCLI - Scheduler sinks: Redis
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */
package sink

import (
	"bufio"
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/url"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/diillson/chatcli/cli/scheduler"
)

// Redis sends each result, as JSON, to a Redis-compatible server:
//
//	redis://host:6379/0#list:my-key      RPUSH (the default shape)
//	redis://host:6379/0#stream:my-key    XADD, one field "record"
//	redis://host:6379/0#channel:my-key   PUBLISH
//	redis://host:6379/0#key:my-key       SET: the latest result alone
//
// "rediss://" speaks TLS. With no fragment the result is pushed to the
// list "chatcli:results:<job>". A password goes in the URL, best as a
// variable: redis://:${CHATCLI_DELIVER_REDIS_PASSWORD}@host:6379.
type Redis struct{}

// Schemes implements scheduler.Sink.
func (Redis) Schemes() []string { return []string{"redis", "rediss"} }

type redisTarget struct {
	addr, host     string
	tls            bool
	user, password string
	db             int
	mode, key      string
}

func parseRedis(target string) (redisTarget, error) {
	u, err := url.Parse(strings.TrimSpace(target))
	if err != nil || u.Hostname() == "" {
		return redisTarget{}, errors.New("not a redis URL (use redis://host:6379/0#list:key)")
	}
	t := redisTarget{host: u.Hostname(), tls: strings.EqualFold(u.Scheme, "rediss"), mode: "list"}
	port := u.Port()
	if port == "" {
		port = "6379"
	}
	t.addr = net.JoinHostPort(t.host, port)
	if u.User != nil {
		t.user = u.User.Username()
		t.password, _ = u.User.Password()
	}
	if db := strings.Trim(u.Path, "/"); db != "" {
		if t.db, err = strconv.Atoi(db); err != nil || t.db < 0 {
			return redisTarget{}, fmt.Errorf("%q is not a database number", db)
		}
	}
	if frag := u.Fragment; frag != "" {
		mode, key, hasKey := strings.Cut(frag, ":")
		if !hasKey {
			mode, key = "list", frag
		}
		switch mode {
		case "list", "stream", "channel", "key":
		default:
			return redisTarget{}, fmt.Errorf("%q is not one of list, stream, channel, key", mode)
		}
		if key == "" {
			return redisTarget{}, errors.New("the key after # is empty")
		}
		t.mode, t.key = mode, key
	}
	return t, nil
}

// Check implements scheduler.Sink.
func (Redis) Check(target string) (string, error) {
	target = strings.TrimSpace(target)
	if _, err := parseRedis(scheduler.FillDeliveryVars(target, "x")); err != nil {
		return "", err
	}
	return target, nil
}

// refuseLinkLocal keeps a stored address from reaching the cloud metadata
// service, whatever name it resolved from.
func refuseLinkLocal(_, address string, _ syscall.RawConn) error {
	host, _, err := net.SplitHostPort(address)
	if err != nil {
		host = address
	}
	if ip := net.ParseIP(host); ip != nil && (ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast()) {
		return fmt.Errorf("refusing to connect to the link-local address %s", ip)
	}
	return nil
}

const redisTimeout = 15 * time.Second

// Deliver implements scheduler.Sink.
func (Redis) Deliver(ctx context.Context, target string, _ []string, rec scheduler.DeliveryRecord) error {
	t, err := parseRedis(target)
	if err != nil {
		return err
	}
	if t.key == "" {
		t.key = "chatcli:results:" + rec.Job
	}
	payload, err := json.Marshal(rec)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, redisTimeout)
	defer cancel()
	dialer := &net.Dialer{Control: refuseLinkLocal}
	var conn net.Conn
	if t.tls {
		conn, err = (&tls.Dialer{NetDialer: dialer, Config: &tls.Config{ServerName: t.host, MinVersion: tls.VersionTLS12}}).DialContext(ctx, "tcp", t.addr)
	} else {
		conn, err = dialer.DialContext(ctx, "tcp", t.addr)
	}
	if err != nil {
		return err
	}
	defer func() { _ = conn.Close() }()
	if deadline, ok := ctx.Deadline(); ok {
		_ = conn.SetDeadline(deadline)
	}
	c := &redisConn{conn: conn, r: bufio.NewReader(conn)}
	if t.password != "" {
		auth := []string{"AUTH", t.password}
		if t.user != "" {
			auth = []string{"AUTH", t.user, t.password}
		}
		if err := c.do(auth...); err != nil {
			return fmt.Errorf("auth: %w", err)
		}
	}
	if t.db > 0 {
		if err := c.do("SELECT", strconv.Itoa(t.db)); err != nil {
			return err
		}
	}
	switch t.mode {
	case "stream":
		return c.do("XADD", t.key, "*", "record", string(payload))
	case "channel":
		return c.do("PUBLISH", t.key, string(payload))
	case "key":
		return c.do("SET", t.key, string(payload))
	}
	return c.do("RPUSH", t.key, string(payload))
}

// redisConn speaks as much of the Redis protocol as sending a command
// and learning whether it was accepted takes.
type redisConn struct {
	conn net.Conn
	r    *bufio.Reader
}

// do sends one command and reads its reply; an error reply is the error.
func (c *redisConn) do(args ...string) error {
	var b strings.Builder
	fmt.Fprintf(&b, "*%d\r\n", len(args))
	for _, a := range args {
		fmt.Fprintf(&b, "$%d\r\n%s\r\n", len(a), a)
	}
	if _, err := c.conn.Write([]byte(b.String())); err != nil {
		return err
	}
	line, err := c.r.ReadString('\n')
	if err != nil {
		return err
	}
	line = strings.TrimRight(line, "\r\n")
	if line == "" {
		return errors.New("empty reply")
	}
	switch line[0] {
	case '-':
		return errors.New(line[1:])
	case '$':
		// A bulk reply (the id XADD returns): read it out of the way.
		n, convErr := strconv.Atoi(line[1:])
		if convErr == nil && n >= 0 {
			_, err = c.r.Discard(n + 2)
		}
		return err
	}
	return nil
}
