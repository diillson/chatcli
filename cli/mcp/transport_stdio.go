package mcp

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"github.com/diillson/chatcli/utils"
	"io"
	"os"
	"os/exec"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/diillson/chatcli/i18n"
	"go.uber.org/zap"
)

// stdioTransport implements mcpTransport over stdin/stdout using
// newline-delimited JSON-RPC 2.0, as required by the MCP stdio
// transport spec. Each JSON message is written and read as a single
// line terminated by '\n' — no LSP-style Content-Length headers.
type stdioTransport struct {
	cmd         *exec.Cmd
	stdin       io.WriteCloser
	stdout      *bufio.Reader
	mu          sync.Mutex // protects stdin writes
	nextID      int64
	pending     map[int64]chan *jsonRPCResponse
	pendMu      sync.Mutex
	logger      *zap.Logger
	done        chan struct{}
	callTimeout time.Duration // resolved from ServerConfig.RequestTimeout()
	// channelMgr receives server-initiated notifications — JSON-RPC
	// messages without an `id` field, which the spec reserves for
	// "we want to tell the client something" pushes. nil-safe because
	// the transport is exercised by unit tests without a manager.
	channelMgr *ChannelManager
	// serverName is captured for channel routing so notifications
	// stay attributable when the user has multiple stdio servers
	// connected at once.
	serverName string
	// onClose fires exactly once when the transport's read loop or
	// stdin write detects the process has gone away (EOF, EPIPE,
	// killed). The Manager registers it to flip Status.Connected back
	// to false so /mcp status reflects the real state without the
	// user having to /mcp restart.
	//
	// The read loop starts inside newStdioTransport, before the caller
	// can register anything, so the hooks are set and read under hookMu
	// and a close that happened first is kept and delivered on
	// registration. Use setOnClose and setOnLog, never the fields.
	hookMu      sync.Mutex
	onClose     func(error)
	closed      bool
	closeReason error
	// onLog forwards each stderr line into the per-server log ring
	// so /mcp logs <name> can show recent output without tailing the
	// debug log. Optional — left nil when no consumer is interested.
	onLog func(string)
}

// newStdioTransport spawns the MCP server process and starts the read loop.
//
// channelMgr is optional — pass nil from tests that do not care about
// server-initiated notifications. The transport routes every
// notification (JSON-RPC message without an id) to channelMgr if
// non-nil; otherwise the notification is logged at debug and dropped.
func newStdioTransport(ctx context.Context, cfg ServerConfig, logger *zap.Logger, channelMgr *ChannelManager) (*stdioTransport, error) {
	args := cfg.Args
	cmd := exec.CommandContext(ctx, cfg.Command, args...) //#nosec G204 -- agent/CLI tool execution; commands validated by command_validator + policy_manager upstream

	// Working directory: when Cwd is set, expand env / leading ~ and
	// fail closed if the resolved path does not exist as a directory.
	// Unset Cwd leaves cmd.Dir empty, which makes the child inherit
	// the parent's working directory — matching prior behavior.
	if cwd := cfg.ResolveCwd(); cwd != "" {
		info, err := os.Stat(cwd)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", i18n.T("mcp.transport.cwd_invalid", cwd), err)
		}
		if !info.IsDir() {
			return nil, fmt.Errorf("%s", i18n.T("mcp.transport.cwd_not_directory", cwd))
		}
		cmd.Dir = cwd
	}

	// Inherit the parent environment (PATH, HOME, npm cache, etc.) so
	// launchers like `npx`, `uvx` and `docker` can find their binaries
	// and caches, then layer the user-configured Env on top. Values
	// support ${VAR}/$VAR expansion against the parent environment so
	// users can keep secrets in shell env (or a sourced .env) instead
	// of plaintext in mcp_servers.json.
	cmd.Env = buildProcessEnv(os.Environ(), cfg.Env)

	stdinPipe, err := cmd.StdinPipe()
	if err != nil {
		return nil, fmt.Errorf("stdin pipe: %w", err)
	}

	stdoutPipe, err := cmd.StdoutPipe()
	if err != nil {
		return nil, fmt.Errorf("stdout pipe: %w", err)
	}

	// Capture stderr instead of discarding it so failures like "npm
	// 404", missing executable, or a server panic surface in the debug
	// log instead of vanishing.
	stderrPipe, err := cmd.StderrPipe()
	if err != nil {
		return nil, fmt.Errorf("stderr pipe: %w", err)
	}

	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("start MCP server %q: %w", cfg.Command, err)
	}

	t := &stdioTransport{
		cmd:         cmd,
		stdin:       stdinPipe,
		stdout:      bufio.NewReaderSize(stdoutPipe, 64*1024),
		pending:     make(map[int64]chan *jsonRPCResponse),
		logger:      logger,
		done:        make(chan struct{}),
		callTimeout: cfg.RequestTimeout(),
		channelMgr:  channelMgr,
		serverName:  cfg.Name,
	}

	go t.readLoop()
	go t.drainStderr(cfg.Name, stderrPipe)

	return t, nil
}

// Call sends a JSON-RPC request and waits for the response.
func (t *stdioTransport) Call(method string, params interface{}) (json.RawMessage, error) {
	id := atomic.AddInt64(&t.nextID, 1)

	req := jsonRPCRequest{
		JSONRPC: "2.0",
		ID:      id,
		Method:  method,
		Params:  params,
	}

	respCh := make(chan *jsonRPCResponse, 1)
	t.pendMu.Lock()
	t.pending[id] = respCh
	t.pendMu.Unlock()

	defer func() {
		t.pendMu.Lock()
		delete(t.pending, id)
		t.pendMu.Unlock()
	}()

	if err := t.send(req); err != nil {
		return nil, err
	}

	// Wait for response with timeout
	select {
	case resp := <-respCh:
		if resp.Error != nil {
			return nil, fmt.Errorf("MCP error %d: %s", resp.Error.Code, resp.Error.Message)
		}
		return resp.Result, nil
	case <-time.After(t.callTimeout):
		return nil, fmt.Errorf("%s", i18n.T("mcp.transport.call_timeout", method, t.callTimeout))
	case <-t.done:
		return nil, fmt.Errorf("MCP transport closed")
	}
}

// send writes a JSON-RPC message as a single newline-terminated line,
// the framing required by the MCP stdio transport spec. The trailing
// '\n' is appended in-buffer so the entire frame goes out in one Write
// — splitting it lets a slow consumer interleave with another sender's
// Write under stdin contention.
//
// A failed write (typically EPIPE because the child process died)
// fires the onClose callback so the manager can mark the server as
// disconnected and surface the error in /mcp status.
func (t *stdioTransport) send(req jsonRPCRequest) error {
	data, err := json.Marshal(req)
	if err != nil {
		return err
	}
	frame := append(data, '\n')

	t.mu.Lock()
	defer t.mu.Unlock()

	if _, err := t.stdin.Write(frame); err != nil {
		t.fireClose(fmt.Errorf("stdin write failed: %w", err))
		return err
	}
	return nil
}

// fireClose invokes the onClose callback at most once. Only the first
// reason counts. With no callback registered yet the reason is kept
// for setOnClose to deliver.
func (t *stdioTransport) fireClose(reason error) {
	t.hookMu.Lock()
	if t.closed {
		t.hookMu.Unlock()
		return
	}
	t.closed = true
	t.closeReason = reason
	cb := t.onClose
	t.hookMu.Unlock()
	if cb != nil {
		cb(reason)
	}
}

// setOnClose registers the close callback. A process that died before
// the registration is reported right away, so a server that exits at
// startup is never left looking connected.
func (t *stdioTransport) setOnClose(cb func(error)) {
	t.hookMu.Lock()
	t.onClose = cb
	closed, reason := t.closed, t.closeReason
	t.hookMu.Unlock()
	if closed && cb != nil {
		cb(reason)
	}
}

// setOnLog registers the consumer of the server's stderr lines.
func (t *stdioTransport) setOnLog(cb func(string)) {
	t.hookMu.Lock()
	t.onLog = cb
	t.hookMu.Unlock()
}

// logHook returns the current stderr consumer, or nil.
func (t *stdioTransport) logHook() func(string) {
	t.hookMu.Lock()
	defer t.hookMu.Unlock()
	return t.onLog
}

// readLoop reads newline-delimited JSON-RPC responses from stdout and
// dispatches them. Lines that don't parse as a JSON-RPC response are
// logged at debug and skipped — some servers print human-readable
// banners or warnings to stdout before the protocol stream begins.
//
// When the loop exits — typically on EOF because the child process
// died — it fires the onClose callback so the manager can mark the
// server as disconnected.
func (t *stdioTransport) readLoop() {
	var exitErr error
	defer func() {
		close(t.done)
		if exitErr == nil {
			exitErr = io.EOF
		}
		t.fireClose(exitErr)
	}()

	for {
		line, err := t.stdout.ReadString('\n')
		if err != nil {
			if err != io.EOF {
				t.logger.Debug("MCP read loop error", zap.Error(err))
				exitErr = err
			}
			// Drain any final, unterminated line.
			if trimmed := strings.TrimSpace(line); trimmed != "" {
				t.tryDispatch(trimmed)
			}
			return
		}
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}
		t.tryDispatch(trimmed)
	}
}

// tryDispatch attempts to parse a line as a JSON-RPC envelope and
// route it. Three cases:
//
//  1. Response (has id, no method) → match to a pending Call.
//  2. Notification (has method, no id) → forward to channelMgr.
//  3. Unparseable / unrecognized → log at debug and drop.
//
// The two-pass decode (try response, then peek at method) keeps the
// hot path — every Call's response — a single unmarshal. Only when
// the response is unrouteable do we re-examine the line.
func (t *stdioTransport) tryDispatch(line string) {
	var resp jsonRPCResponse
	if err := json.Unmarshal([]byte(line), &resp); err != nil {
		t.logger.Debug("MCP non-JSON line on stdout",
			zap.String("line", line),
			zap.Error(err))
		return
	}

	// Notification: messages without an id are routed by method
	// name (see ChannelManager.ProcessSSENotification). Spec §
	// "Notifications" — clients MUST NOT respond.
	if resp.ID == 0 {
		if t.channelMgr != nil {
			t.channelMgr.ProcessSSENotification(t.serverName, []byte(line))
		} else {
			t.logger.Debug("MCP stdio notification dropped (no channel manager)",
				zap.String("server", t.serverName),
				zap.String("line", line))
		}
		return
	}

	t.pendMu.Lock()
	ch, ok := t.pending[resp.ID]
	t.pendMu.Unlock()

	if ok {
		ch <- &resp
	}
}

// drainStderr forwards the server's stderr to the debug log so
// failures like "npm 404", missing executable or a panic are visible
// when the user runs with --debug, and tees each line into the
// per-server log ring (via onLog) so /mcp logs <name> can show the
// same content without forcing the user to enable debug logging.
func (t *stdioTransport) drainStderr(name string, r io.ReadCloser) {
	scanner := bufio.NewScanner(r)
	scanner.Buffer(make([]byte, 0, 4096), 1<<20)
	for scanner.Scan() {
		line := scanner.Text()
		t.logger.Debug("MCP stderr",
			zap.String("server", name),
			zap.String("line", line))
		if cb := t.logHook(); cb != nil {
			cb(line)
		}
	}
}

// buildProcessEnv merges the parent process environment with the
// user-configured overrides. Override values are expanded against the
// parent environment so a config like {"GITHUB_TOKEN": "${GH_TOKEN}"}
// resolves at spawn time. If the same key appears in both, the
// override wins (last assignment in cmd.Env takes precedence on Unix
// and Windows).
func buildProcessEnv(parent []string, overrides map[string]string) []string {
	// ChatCLI's own secrets (encryption key, JWT secret, auth dir, audit
	// path) never cross into a server unless its env map names them.
	parent = utils.ScrubSecretEnv(parent, overrides)
	if len(overrides) == 0 {
		// Return the parent slice as-is — exec.Cmd treats nil as
		// "inherit", but we want explicit inheritance regardless of
		// whether overrides exist.
		out := make([]string, len(parent))
		copy(out, parent)
		return out
	}

	lookup := func(key string) (string, bool) {
		needle := key + "="
		for i := len(parent) - 1; i >= 0; i-- {
			if strings.HasPrefix(parent[i], needle) {
				return parent[i][len(needle):], true
			}
		}
		return "", false
	}

	out := make([]string, 0, len(parent)+len(overrides))
	out = append(out, parent...)
	for k, v := range overrides {
		expanded := expandValueWith(v, lookup)
		out = append(out, fmt.Sprintf("%s=%s", k, expanded))
	}
	return out
}

// Close kills the MCP server process and cleans up.
//
// ctx bounds the shutdown window: after Kill we wait for the
// process to reap, but if ctx fires first we return — the process
// is already terminated, so the only thing we'd be waiting on is
// the OS-level reaper draining the exit status, and dragging the
// whole CLI shutdown for a uncooperative child isn't worth it.
func (t *stdioTransport) Close(ctx context.Context) error {
	t.mu.Lock()
	_ = t.stdin.Close()
	t.mu.Unlock()

	if t.cmd.Process != nil {
		_ = t.cmd.Process.Kill()
	}

	waitDone := make(chan struct{})
	go func() {
		_ = t.cmd.Wait()
		close(waitDone)
	}()

	select {
	case <-waitDone:
		return nil
	case <-ctx.Done():
		t.logger.Warn("MCP stdio Close: ctx fired before child process reaped",
			zap.Error(ctx.Err()))
		return ctx.Err()
	}
}
