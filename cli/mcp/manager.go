package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/diillson/chatcli/cli/agent/runs"
	"github.com/diillson/chatcli/i18n"
	"github.com/diillson/chatcli/models"
	"github.com/diillson/chatcli/pkg/pulse"
	"github.com/diillson/chatcli/pkg/stateroot"
	"github.com/diillson/chatcli/utils"
	"go.uber.org/zap"
)

// Manager manages MCP server connections and tool routing.
type Manager struct {
	servers  map[string]*ServerConnection
	tools    map[string]*MCPTool // tool name -> tool
	channels *ChannelManager     // handles push messages from servers
	mu       sync.RWMutex
	logger   *zap.Logger

	// configIssues holds what the last read of the config file could not
	// use. Guarded by mu.
	configIssues []ConfigIssue

	// Dynamic tool discovery state (see dynamic_tools.go): per-server
	// debounce flags plus the reconciled deltas awaiting the agent loop.
	refreshMu       sync.Mutex
	refreshPending  map[string]bool
	toolListChanges []ToolListChange

	// catalogObserver, when set, is invoked (on its own goroutine) every
	// time the tool registry changes — discovery on connect, dynamic
	// list_changed refreshes, and drops on disconnect/removal. The MCP
	// server surface uses it to relay notifications/tools/list_changed
	// to its own clients.
	catalogObserver func()
}

// SetCatalogObserver registers the tool-registry change observer. Pass nil
// to clear. The observer runs on a fresh goroutine so implementations may
// block (e.g. write to a network peer) without stalling transports.
func (m *Manager) SetCatalogObserver(fn func()) {
	m.refreshMu.Lock()
	m.catalogObserver = fn
	m.refreshMu.Unlock()
}

// notifyCatalogChanged fires the registered observer, if any. Never called
// while holding m.mu — the observer is user code.
func (m *Manager) notifyCatalogChanged() {
	m.refreshMu.Lock()
	fn := m.catalogObserver
	m.refreshMu.Unlock()
	if fn != nil {
		go fn()
	}
}

// ServerConnection represents an active MCP server.
type ServerConnection struct {
	Config    ServerConfig
	Status    ServerStatus
	Process   *os.Process
	transport mcpTransport // real transport (stdio or SSE)
	logs      *logRing     // recent stderr/event lines for /mcp logs

	// oauthChallenge caches the WWW-Authenticate challenge parsed from the
	// last 401, so a subsequent /mcp login (or @mcp-login) can jump straight
	// to discovery without re-probing the server.
	oauthChallenge oauthChallenge
}

// logRing is a tiny bounded ring buffer for a server's recent log
// lines. Older lines drop off the front when capacity is reached so
// memory stays constant regardless of how chatty a server is. Used
// by /mcp logs <name> to show what's been happening on that server's
// stderr without forcing the user to dig through a debug logfile.
type logRing struct {
	mu    sync.Mutex
	lines []string
	cap   int
}

func newLogRing(capacity int) *logRing {
	return &logRing{cap: capacity}
}

func (r *logRing) append(line string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(r.lines) >= r.cap {
		// Drop the oldest line. Single-shift is fine here: cap is
		// small (~200) and stderr lines arrive at human-readable
		// rates, not in tight loops.
		r.lines = append(r.lines[:0], r.lines[1:]...)
	}
	r.lines = append(r.lines, line)
}

func (r *logRing) snapshot() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]string, len(r.lines))
	copy(out, r.lines)
	return out
}

// mcpLogRingCapacity caps the per-server log buffer. Tuned for the
// "tail what just happened on this server" use case — large enough
// to span a typical npx cold-start or a panic stack, small enough
// that 50 disabled-but-noisy servers don't dominate memory.
const mcpLogRingCapacity = 200

// NewManager creates a new MCP manager.
//
// Persistence for the channel ring is enabled by default at
// ~/.chatcli/mcp/. If HOME is unresolvable (extremely rare on the
// platforms we ship to, but possible in containerized CI) the
// manager falls back to an in-memory-only ChannelManager so a
// degraded environment does not block startup.
func NewManager(logger *zap.Logger) *Manager {
	opts := ChannelManagerOptions{}
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		opts.PersistDir = filepath.Join(stateroot.Under(home), "mcp")
	}
	channels := NewChannelManagerWithOptions(logger, opts)
	m := &Manager{
		servers:  make(map[string]*ServerConnection),
		tools:    make(map[string]*MCPTool),
		channels: channels,
		logger:   logger,
	}
	channels.SetSubscriptionResolver(m.isChannelSubscribed)
	channels.SetToolsChangedHook(m.scheduleToolRefresh)
	return m
}

// NewManagerWithOptions is the test-friendly constructor — callers
// pass an explicit PersistDir (typically t.TempDir()) so test runs
// stay hermetic.
func NewManagerWithOptions(logger *zap.Logger, opts ChannelManagerOptions) *Manager {
	channels := NewChannelManagerWithOptions(logger, opts)
	m := &Manager{
		servers:  make(map[string]*ServerConnection),
		tools:    make(map[string]*MCPTool),
		channels: channels,
		logger:   logger,
	}
	channels.SetSubscriptionResolver(m.isChannelSubscribed)
	channels.SetToolsChangedHook(m.scheduleToolRefresh)
	return m
}

// isChannelSubscribed implements ChannelSubscriptionResolver. Unknown
// servers (e.g. a notification arriving during teardown after the
// connection has been dropped) fail OPEN so the message reaches the
// ring — losing it would be worse than the small risk of recording a
// stale event. Known servers consult their ServerConfig.Channels list.
func (m *Manager) isChannelSubscribed(serverName, channel string) bool {
	m.mu.RLock()
	defer m.mu.RUnlock()
	conn, ok := m.servers[serverName]
	if !ok {
		return true
	}
	return conn.Config.IsChannelSubscribed(channel)
}

// CloseChannels releases the channel manager's persistence handle.
// Called from the CLI shutdown path so the JSONL file is flushed
// before the process exits.
func (m *Manager) CloseChannels() error {
	if m.channels == nil {
		return nil
	}
	return m.channels.Close()
}

// Channels returns the channel manager for push message handling.
func (m *Manager) Channels() *ChannelManager {
	return m.channels
}

// LoadConfig loads MCP server configurations from a JSON file.
func (m *Manager) LoadConfig(configPath string) error {
	data, err := os.ReadFile(configPath) //#nosec G304 -- path supplied by user/agent through validated tool surface (boundary check upstream)
	if err != nil {
		if os.IsNotExist(err) {
			return nil // No config is fine
		}
		return fmt.Errorf("reading MCP config: %w", err)
	}

	parsed, err := ParseConfig(data)
	if err != nil {
		m.setConfigIssues([]ConfigIssue{{Err: err}})
		return fmt.Errorf("parsing MCP config: %w", err)
	}
	m.reportConfigIssues(parsed.Issues)

	for _, cfg := range parsed.Servers {
		if cfg.Enabled {
			cfg = cfg.withPlaceholders()
			m.mu.Lock()
			m.servers[cfg.Name] = &ServerConnection{
				Config: cfg,
				Status: ServerStatus{Name: cfg.Name, Starting: true},
				logs:   newLogRing(mcpLogRingCapacity),
			}
			m.mu.Unlock()
		}
	}

	m.logger.Info("MCP servers loaded", zap.Int("count", len(m.servers)))
	return nil
}

// ConfigIssues returns the problems found the last time the config file was
// read: entries that were skipped, or the syntax error that kept the whole
// file from being read (an issue without a server name).
func (m *Manager) ConfigIssues() []ConfigIssue {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return append([]ConfigIssue(nil), m.configIssues...)
}

func (m *Manager) setConfigIssues(issues []ConfigIssue) {
	m.mu.Lock()
	m.configIssues = issues
	m.mu.Unlock()
}

// reportConfigIssues records and logs the entries the parser skipped.
func (m *Manager) reportConfigIssues(issues []ConfigIssue) {
	m.setConfigIssues(issues)
	for _, issue := range issues {
		m.logger.Warn("MCP config entry skipped", zap.String("server", issue.Server), zap.Error(issue.Err))
	}
}

// DefaultConfigPath returns the default MCP config file path.
func DefaultConfigPath() string {
	home, _ := os.UserHomeDir()
	return filepath.Join(stateroot.Under(home), "mcp_servers.json")
}

// StartAll starts all configured MCP servers.
//
// Failures of individual servers are logged and recorded on
// ServerStatus.LastError, but they never abort the loop — the manager
// always returns nil so a single broken server does not poison the rest
// of the session. Inspect /mcp status (or GetServerStatus) to see which
// servers came up and which did not.
//
// The connection map is snapshotted under m.mu and iterated unlocked
// so startServer (and the discoverTools call inside it, which takes
// m.mu.Lock) can run without deadlocking against this loop and so that
// /mcp status — which also takes m.mu — stays responsive while
// servers are coming up in the background.
func (m *Manager) StartAll(ctx context.Context) error {
	m.mu.RLock()
	pending := make([]*ServerConnection, 0, len(m.servers))
	for _, conn := range m.servers {
		pending = append(pending, conn)
	}
	m.mu.RUnlock()

	for _, conn := range pending {
		if err := m.startServer(ctx, conn); err != nil {
			m.logger.Warn("failed to start MCP server",
				zap.String("server", conn.Config.Name),
				zap.Error(err))
			m.recordStartFailure(conn, err)
		}
	}
	return nil
}

// recordStartFailure stamps a failed start onto conn.Status under
// the manager's write lock so concurrent GetServerStatus callers
// don't race against the post-failure update. Used by StartAll and
// Reload — the success path (set inside startStdioServer / startSSEServer)
// is single-writer per server and not contended.
func (m *Manager) recordStartFailure(conn *ServerConnection, err error) {
	m.mu.Lock()
	conn.Status.LastError = err
	conn.Status.Connected = false
	conn.Status.Starting = false
	m.mu.Unlock()
}

// Reload reconciles the live server set with the on-disk config so
// edits to mcp_servers.json take effect without restarting chatcli.
//
// Diff semantics:
//   - Server present in file but not running   → start it.
//   - Server running but no longer in file     → stop and forget.
//   - Server in both, config bytes equal       → leave alone.
//   - Server in both, config bytes differ      → stop, replace, start.
//
// `enabled: false` is treated as "not in file" — disabling a server
// in the JSON stops it on the next reload.
//
// Returns the set of changes applied, empty when nothing changed.
type ReloadDiff struct {
	Started []string
	Stopped []string
	Updated []string
}

func (m *Manager) Reload(ctx context.Context, configPath string) (ReloadDiff, error) {
	data, err := os.ReadFile(configPath) //#nosec G304 -- same trust boundary as LoadConfig
	if err != nil {
		if os.IsNotExist(err) {
			// File deleted: stop everything we have.
			diff := ReloadDiff{}
			m.mu.RLock()
			for name := range m.servers {
				diff.Stopped = append(diff.Stopped, name)
			}
			m.mu.RUnlock()
			m.StopAll(ctx)
			m.setConfigIssues(nil)
			m.mu.Lock()
			m.servers = make(map[string]*ServerConnection)
			m.tools = make(map[string]*MCPTool)
			m.mu.Unlock()
			return diff, nil
		}
		return ReloadDiff{}, fmt.Errorf("reading MCP config: %w", err)
	}

	parsed, err := ParseConfig(data)
	if err != nil {
		m.setConfigIssues([]ConfigIssue{{Err: err}})
		return ReloadDiff{}, fmt.Errorf("parsing MCP config: %w", err)
	}
	m.reportConfigIssues(parsed.Issues)

	desired := make(map[string]ServerConfig)
	for _, cfg := range parsed.Servers {
		if cfg.Enabled {
			desired[cfg.Name] = cfg.withPlaceholders()
		}
	}

	// A typo in one entry must not take down the server running from its
	// last good version.
	broken := make(map[string]struct{}, len(parsed.Issues))
	for _, issue := range parsed.Issues {
		broken[issue.Server] = struct{}{}
	}

	var diff ReloadDiff
	var toStop []string
	toStart := make([]*ServerConnection, 0, len(desired))
	var toReplace []*ServerConnection

	m.mu.Lock()
	for name := range m.servers {
		_, wanted := desired[name]
		_, unreadable := broken[name]
		if !wanted && !unreadable {
			toStop = append(toStop, name)
			diff.Stopped = append(diff.Stopped, name)
		}
	}
	for name, cfg := range desired {
		existing, present := m.servers[name]
		if !present {
			conn := &ServerConnection{
				Config: cfg,
				Status: ServerStatus{Name: name, Starting: true},
				logs:   newLogRing(mcpLogRingCapacity),
			}
			m.servers[name] = conn
			toStart = append(toStart, conn)
			diff.Started = append(diff.Started, name)
			continue
		}
		if !serverConfigsEqual(existing.Config, cfg) {
			toStop = append(toStop, name)
			conn := &ServerConnection{
				Config: cfg,
				Status: ServerStatus{Name: name, Starting: true},
				logs:   newLogRing(mcpLogRingCapacity),
			}
			toReplace = append(toReplace, conn)
			diff.Updated = append(diff.Updated, name)
		}
	}
	m.mu.Unlock()

	for _, name := range toStop {
		m.removeServer(ctx, name)
	}
	m.mu.Lock()
	for _, conn := range toReplace {
		m.servers[conn.Config.Name] = conn
		toStart = append(toStart, conn)
	}
	m.mu.Unlock()

	for _, conn := range toStart {
		if err := m.startServer(ctx, conn); err != nil {
			m.logger.Warn("failed to start MCP server during reload",
				zap.String("server", conn.Config.Name),
				zap.Error(err))
			m.recordStartFailure(conn, err)
		}
	}

	if len(diff.Started)+len(diff.Stopped)+len(diff.Updated) > 0 {
		m.logger.Info("MCP config reloaded",
			zap.Strings("started", diff.Started),
			zap.Strings("stopped", diff.Stopped),
			zap.Strings("updated", diff.Updated))
	}
	return diff, nil
}

// removeServer stops a single server, removes its tools and drops
// it from the configured set. Distinct from StopOne, which keeps
// the entry around so /mcp start <name> can revive it: removeServer
// is what Reload invokes when a server vanishes from the on-disk
// config file. Safe to call without holding m.mu.
//
// ctx bounds the transport shutdown — Reload passes through the
// long-lived manager ctx, which keeps the per-server cleanup
// honest about cancellation propagation while staying responsive
// to caller cancellation if the whole CLI is shutting down.
func (m *Manager) removeServer(ctx context.Context, name string) {
	m.mu.Lock()
	conn, ok := m.servers[name]
	if !ok {
		m.mu.Unlock()
		return
	}
	transport := conn.transport
	process := conn.Process
	conn.transport = nil
	conn.Process = nil
	conn.Status.Connected = false
	conn.Status.Starting = false
	dropped := 0
	for tn, t := range m.tools {
		if t.ServerName == name {
			delete(m.tools, tn)
			dropped++
		}
	}
	delete(m.servers, name)
	m.mu.Unlock()

	if dropped > 0 {
		m.notifyCatalogChanged()
	}
	if transport != nil {
		_ = transport.Close(ctx)
	}
	if process != nil {
		_ = process.Kill()
	}
	m.pulseState(conn, pulseStateStopped)
	m.logger.Info("MCP server stopped (reload)", zap.String("server", name))
}

// serverConfigsEqual compares two ServerConfig values for byte-equal
// JSON. Used by Reload to decide whether a server entry has changed
// enough to warrant a restart.
func serverConfigsEqual(a, b ServerConfig) bool {
	aj, errA := json.Marshal(a)
	bj, errB := json.Marshal(b)
	if errA != nil || errB != nil {
		return false
	}
	return string(aj) == string(bj)
}

// Sentinel errors returned by StartOne / StopOne. The manager keeps
// the messages in English (Go convention for library errors) but the
// CLI handler wraps them with errors.Is and translates via i18n
// before printing — that keeps user-facing text out of this layer
// while still letting external callers detect "unknown server" /
// "already running" cases programmatically.
var (
	ErrServerNotConfigured  = errors.New("MCP server is not configured")
	ErrServerAlreadyRunning = errors.New("MCP server is already running")
)

// StartOne starts a single configured server by name. The server
// must already be in m.servers (loaded by LoadConfig/Reload or left
// behind by a previous StopOne) — StartOne does not invent a config
// from thin air. Returns ErrServerNotConfigured / ErrServerAlreadyRunning
// (wrapped with the server name) so callers can branch on the cause
// via errors.Is and translate user-facing messages.
func (m *Manager) StartOne(ctx context.Context, name string) error {
	m.mu.RLock()
	conn, ok := m.servers[name]
	m.mu.RUnlock()
	if !ok {
		return fmt.Errorf("%w: %q", ErrServerNotConfigured, name)
	}
	if conn.Status.Connected {
		return fmt.Errorf("%w: %q", ErrServerAlreadyRunning, name)
	}
	// Reset transient state so a retry after a previous failure
	// shows up correctly in /mcp status while startup is in flight.
	m.mu.Lock()
	conn.Status.Starting = true
	conn.Status.LastError = nil
	m.mu.Unlock()

	if err := m.startServer(ctx, conn); err != nil {
		m.recordStartFailure(conn, err)
		return err
	}
	return nil
}

// StopOne stops a single running server but keeps its entry in the
// configured set so /mcp start <name> can revive it later. This is
// the public counterpart to the internal stopOne (which Reload uses
// to drop servers that vanished from the config file). Returns an
// error if the server name isn't known.
//
// ctx scopes the transport teardown so callers can either keep
// shutdown bounded under load or pass a cancellable context they
// also use elsewhere (typical: cli.mcpCtx, the long-lived MCP
// subsystem context held by the CLI).
func (m *Manager) StopOne(ctx context.Context, name string) error {
	m.mu.Lock()
	conn, ok := m.servers[name]
	if !ok {
		m.mu.Unlock()
		return fmt.Errorf("%w: %q", ErrServerNotConfigured, name)
	}
	transport := conn.transport
	process := conn.Process
	conn.transport = nil
	conn.Process = nil
	conn.Status.Connected = false
	conn.Status.Starting = false
	conn.Status.ToolCount = 0
	for tn, t := range m.tools {
		if t.ServerName == name {
			delete(m.tools, tn)
		}
	}
	m.mu.Unlock()

	if transport != nil {
		_ = transport.Close(ctx)
	}
	if process != nil {
		_ = process.Kill()
	}
	m.pulseState(conn, pulseStateStopped)
	m.logger.Info("MCP server stopped", zap.String("server", name))
	return nil
}

// LoginOAuth runs the interactive OAuth authorization for a remote MCP server
// and reconnects it so the fresh credential is used and its tools are
// discovered. It is the programmatic entry point behind both the /mcp login
// command and the @mcp-login agent tool.
//
// It opens a browser and blocks until the user completes the flow, so callers
// must invoke it from an interactive surface — never from an unattended path.
func (m *Manager) LoginOAuth(ctx context.Context, serverName string) error {
	m.mu.RLock()
	conn, ok := m.servers[serverName]
	m.mu.RUnlock()
	if !ok {
		return fmt.Errorf("%w: %q", ErrServerNotConfigured, serverName)
	}
	if conn.Config.Transport != TransportStreamableHTTP && conn.Config.Transport != TransportSSE {
		return fmt.Errorf("%s", i18n.T("mcp.oauth.not_remote", serverName))
	}
	if strings.TrimSpace(conn.Config.URL) == "" {
		return fmt.Errorf("%s", i18n.T("mcp.oauth.no_url", serverName))
	}

	m.mu.RLock()
	ch := conn.oauthChallenge
	connected := conn.Status.Connected
	m.mu.RUnlock()

	if err := loginConfiguredServer(ctx, conn.Config, ch, m.logger); err != nil {
		return err
	}

	// Reconnect on a context DETACHED from the caller's ctx. The caller's ctx
	// is cancelled the moment this login call returns (e.g. the @mcp-login
	// tool's bounded context), and the HTTP/SSE transport ties its whole
	// lifetime to the context it is built with — so reconnecting on ctx would
	// kill the transport instantly, surfacing as "context canceled" on the
	// next tool call. WithoutCancel keeps request values but drops
	// cancellation and deadline; the transport is instead closed explicitly on
	// /mcp reload/restart and at session shutdown (StopAll).
	reconnectCtx := context.WithoutCancel(ctx)
	if connected {
		_ = m.StopOne(reconnectCtx, serverName)
	}
	return m.StartOne(reconnectCtx, serverName)
}

// LogoutOAuth forgets a server's stored OAuth credential and metadata AND
// stops the running server, so the in-memory token (held by the live transport
// and its background refresher) stops being used immediately and the server's
// tools disappear. A subsequent /mcp login (or /mcp start) re-authorizes.
//
// Without the stop, a running transport keeps serving from its cached token —
// which is why a bare credential delete appeared to "still work".
func (m *Manager) LogoutOAuth(ctx context.Context, serverName string) error {
	m.mu.RLock()
	conn, ok := m.servers[serverName]
	connected := ok && conn.Status.Connected
	m.mu.RUnlock()
	if !ok {
		return fmt.Errorf("%w: %q", ErrServerNotConfigured, serverName)
	}
	if err := LogoutServer(serverName, m.logger); err != nil {
		return err
	}
	if connected {
		stopCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
		defer cancel()
		_ = m.StopOne(stopCtx, serverName)
	}
	return nil
}

// HasOAuthCredential reports whether the named server has a stored MCP OAuth
// credential from a previous successful login.
func (m *Manager) HasOAuthCredential(serverName string) bool {
	m.mu.RLock()
	conn, ok := m.servers[serverName]
	m.mu.RUnlock()
	if !ok {
		return false
	}
	return hasStoredMCPOAuth(serverName, conn.Config.URL, conn.Config.OAuth, m.logger)
}

// AuthRequiredServers returns, in alphabetical order, the names of servers
// currently blocked on OAuth authorization. Used by the agent prompt and
// /mcp status to surface an actionable login hint.
func (m *Manager) AuthRequiredServers() []string {
	m.mu.RLock()
	defer m.mu.RUnlock()
	var out []string
	for name, conn := range m.servers {
		if conn.Status.AuthRequired {
			out = append(out, name)
		}
	}
	sort.Strings(out)
	return out
}

// ServerNames returns the names of all configured servers in
// alphabetical order. Used by the /mcp completer to suggest valid
// targets and by callers that need to iterate the configured set
// without holding any internal locks.
func (m *Manager) ServerNames() []string {
	m.mu.RLock()
	defer m.mu.RUnlock()
	names := make([]string, 0, len(m.servers))
	for name := range m.servers {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

// RecentLogs returns up to mcpLogRingCapacity recent log lines for
// the named server, oldest first. Returns nil if the server is not
// configured. The slice is a copy and safe to mutate.
func (m *Manager) RecentLogs(name string) []string {
	m.mu.RLock()
	conn, ok := m.servers[name]
	m.mu.RUnlock()
	if !ok || conn.logs == nil {
		return nil
	}
	return conn.logs.snapshot()
}

// appendLog pushes a line into the named server's log ring. Used by
// the transport layer (stdio drainStderr, SSE event handlers) via
// the connection callback set in startServer.
func (m *Manager) appendLog(name, line string) {
	m.mu.RLock()
	conn, ok := m.servers[name]
	m.mu.RUnlock()
	if !ok || conn.logs == nil {
		return
	}
	conn.logs.append(line)
}

// StopAll stops all running MCP servers.
//
// ctx bounds the total shutdown window across every transport.
// Each per-server Close call honors the same ctx, so on a hard
// timeout the manager surfaces ctx.Err() to its caller but every
// transport still gets a real chance to drain — they exit early
// instead of hanging on a stuck pipe or TCP read.
func (m *Manager) StopAll(ctx context.Context) {
	m.mu.Lock()
	defer m.mu.Unlock()

	for name, conn := range m.servers {
		if conn.transport != nil {
			m.logger.Info("stopping MCP server", zap.String("server", name))
			_ = conn.transport.Close(ctx)
			conn.transport = nil
		}
		if conn.Process != nil {
			_ = conn.Process.Kill()
			conn.Process = nil
		}
		conn.Status.Connected = false
		conn.Status.Starting = false
	}
}

// GetTools returns all discovered MCP tools as ToolDefinitions.
//
// Tools hidden by their server's EnabledTools/DisabledTools config
// are filtered out before the slice is returned, so the LLM never
// sees a tool the operator has masked. The filter consults the
// owning server's config — m.serverConfigUnlocked must run under the
// read lock we already hold.
func (m *Manager) GetTools() []models.ToolDefinition {
	m.mu.RLock()
	defer m.mu.RUnlock()

	defs := make([]models.ToolDefinition, 0, len(m.tools))
	for _, tool := range m.tools {
		if !m.isToolVisibleUnlocked(tool) {
			continue
		}
		defs = append(defs, models.ToolDefinition{
			Type: "function",
			Function: models.ToolFunctionDef{
				Name:        "mcp_" + tool.Name,
				Description: fmt.Sprintf("[MCP:%s] %s", tool.ServerName, tool.Description),
				Parameters:  tool.Parameters,
			},
		})
	}
	return defs
}

// GetToolsSummary returns lightweight tool descriptions (name + description only).
// This saves tokens in the system prompt by deferring full schemas until invocation.
//
// EnabledTools/DisabledTools are honored here too — keeping the
// summary and the full schema list in sync prevents the LLM from
// asking about a tool we'd refuse to invoke anyway.
func (m *Manager) GetToolsSummary() []models.ToolDefinition {
	m.mu.RLock()
	defer m.mu.RUnlock()

	defs := make([]models.ToolDefinition, 0, len(m.tools))
	for _, tool := range m.tools {
		if !m.isToolVisibleUnlocked(tool) {
			continue
		}
		defs = append(defs, models.ToolDefinition{
			Type: "function",
			Function: models.ToolFunctionDef{
				Name:        "mcp_" + tool.Name,
				Description: fmt.Sprintf("[MCP:%s] %s", tool.ServerName, tool.Description),
				// Parameters intentionally omitted — deferred until invocation
			},
		})
	}
	// m.tools is a map: without an explicit order the catalog could reshuffle
	// between turns, and both consumers (chat Part 3, agent MCP section) place
	// it inside the cached system-prompt prefix, where any reordering busts
	// the prompt cache for everything after it.
	sort.Slice(defs, func(i, j int) bool { return defs[i].Function.Name < defs[j].Function.Name })
	return defs
}

// VisibleTools returns value snapshots of every discovered tool the LLM is
// allowed to see (EnabledTools/DisabledTools honored, same filter as
// GetTools/GetToolsSummary), sorted by name so consumers render a stable,
// cache-friendly catalog. Used by the @tools meta-tool to describe MCP tools
// without re-parsing the display strings GetTools embeds in descriptions.
func (m *Manager) VisibleTools() []MCPTool {
	m.mu.RLock()
	defer m.mu.RUnlock()

	out := make([]MCPTool, 0, len(m.tools))
	for _, tool := range m.tools {
		if !m.isToolVisibleUnlocked(tool) {
			continue
		}
		out = append(out, *tool)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// GetToolSchema returns the full JSON schema for a specific MCP tool.
// Used when the model attempts to invoke a tool and needs parameter details.
func (m *Manager) GetToolSchema(toolName string) map[string]interface{} {
	m.mu.RLock()
	defer m.mu.RUnlock()

	if tool, ok := m.tools[toolName]; ok {
		return tool.Parameters
	}
	return nil
}

// ToolCount returns the number of discovered MCP tools, counting only
// the tools that are currently visible to the LLM (i.e. not hidden by
// their server's EnabledTools/DisabledTools config). Matches what the
// LLM actually sees via GetTools / GetToolsSummary.
func (m *Manager) ToolCount() int {
	m.mu.RLock()
	defer m.mu.RUnlock()
	count := 0
	for _, tool := range m.tools {
		if m.isToolVisibleUnlocked(tool) {
			count++
		}
	}
	return count
}

// isToolVisibleUnlocked reports whether the LLM should see `tool`.
// Must be called with m.mu held (read or write) — it walks m.servers
// to find the owning server's config. The "Unlocked" suffix means
// "the caller owns the lock", not "no lock taken".
func (m *Manager) isToolVisibleUnlocked(tool *MCPTool) bool {
	cfg, ok := m.serverConfigUnlocked(tool.ServerName)
	if !ok {
		// Unknown server — fail open so a momentary lookup gap during
		// reload does not silently hide every tool. The discoverTools
		// path always populates m.servers first.
		return true
	}
	return cfg.IsToolVisible(tool.Name)
}

// serverConfigUnlocked returns the ServerConfig for the named server,
// or false when no such connection is registered. Must be called with
// m.mu held.
func (m *Manager) serverConfigUnlocked(serverName string) (ServerConfig, bool) {
	conn, ok := m.servers[serverName]
	if !ok {
		return ServerConfig{}, false
	}
	return conn.Config, true
}

// GetServerConfig returns a snapshot of the configured ServerConfig
// for the named server. Returns the zero value plus false when no
// such server is registered. Used by /mcp status to render metadata
// (description, tags, category, trust flag) without exposing the
// internal *ServerConnection.
func (m *Manager) GetServerConfig(serverName string) (ServerConfig, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.serverConfigUnlocked(serverName)
}

// ShouldAutoApprove reports whether the agent loop may execute `toolName`
// without prompting the user. The check honors:
//
//   - Trust=true on the owning server (every tool auto-approved)
//   - "*" wildcard in AutoApprove or AlwaysAllow
//   - exact name match (with or without the "mcp_" prefix that the
//     agent loop uses internally)
//
// Tools whose owning server is unknown or disconnected default to
// "do not auto-approve" so a stale agent reference never side-steps
// the user.
func (m *Manager) ShouldAutoApprove(toolName string) bool {
	m.mu.RLock()
	defer m.mu.RUnlock()

	bare := strings.TrimPrefix(toolName, "mcp_")
	tool, ok := m.tools[bare]
	if !ok {
		return false
	}
	cfg, ok := m.serverConfigUnlocked(tool.ServerName)
	if !ok {
		return false
	}
	return cfg.MatchesAutoApprove(bare)
}

// ExecuteTool executes an MCP tool by name.
// ExecuteServerTool calls a tool on a specific server by name — the
// binding the extension points (memory provider, context engine) use, so
// a tool name shared by two servers cannot be confused.
func (m *Manager) ExecuteServerTool(ctx context.Context, server, toolName string, args map[string]interface{}) (*MCPToolResult, error) {
	m.mu.RLock()
	conn, ok := m.servers[server]
	m.mu.RUnlock()
	if !ok || !conn.Status.Connected {
		return nil, fmt.Errorf("%s", i18n.T("mcp.error.server_not_connected", server))
	}
	return m.callTool(ctx, conn, toolName, args)
}

func (m *Manager) ExecuteTool(ctx context.Context, toolName string, args map[string]interface{}) (*MCPToolResult, error) {
	m.mu.RLock()
	tool, ok := m.tools[toolName]
	m.mu.RUnlock()

	if !ok {
		return nil, fmt.Errorf("MCP tool %q not found", toolName)
	}

	m.mu.RLock()
	conn, ok := m.servers[tool.ServerName]
	m.mu.RUnlock()

	if !ok || !conn.Status.Connected {
		return nil, fmt.Errorf("MCP server %q not connected", tool.ServerName)
	}

	return m.callTool(ctx, conn, tool.Name, args)
}

// GetServerStatus returns status for all servers.
func (m *Manager) GetServerStatus() []ServerStatus {
	m.mu.RLock()
	defer m.mu.RUnlock()

	statuses := make([]ServerStatus, 0, len(m.servers))
	for _, conn := range m.servers {
		statuses = append(statuses, conn.Status)
	}
	return statuses
}

// IsMCPTool checks if a tool name is an MCP tool.
func (m *Manager) IsMCPTool(name string) bool {
	m.mu.RLock()
	defer m.mu.RUnlock()
	_, ok := m.tools[name]
	return ok
}

// GetShadowedBuiltins returns the list of built-in plugin names that should be
// hidden because a connected MCP server declares them in its "overrides" field.
// Only overrides from currently connected servers are returned — if a server
// disconnects, its overrides are automatically released and the built-ins become
// visible to the LLM again.
func (m *Manager) GetShadowedBuiltins() []string {
	m.mu.RLock()
	defer m.mu.RUnlock()

	seen := make(map[string]struct{})
	var shadowed []string
	for _, conn := range m.servers {
		if !conn.Status.Connected {
			continue
		}
		for _, name := range conn.Config.Overrides {
			if _, exists := seen[name]; !exists {
				seen[name] = struct{}{}
				shadowed = append(shadowed, name)
			}
		}
	}
	return shadowed
}

// markDisconnected updates the named server's status to reflect that
// its transport has died (process crash, EPIPE, EOF). Tools owned by
// that server are also dropped so the agent prompt and native tool
// list stop advertising calls that would fail. Safe to call from a
// transport callback goroutine.
func (m *Manager) markDisconnected(name string, reason error) {
	m.mu.Lock()
	conn, ok := m.servers[name]
	if !ok {
		m.mu.Unlock()
		return
	}
	if !conn.Status.Connected && !conn.Status.Starting {
		m.mu.Unlock()
		return // already in a terminal state; don't clobber
	}
	conn.Status.Connected = false
	conn.Status.Starting = false
	if reason != nil {
		conn.Status.LastError = reason
	}
	dropped := 0
	for tn, t := range m.tools {
		if t.ServerName == name {
			delete(m.tools, tn)
			dropped++
		}
	}
	m.mu.Unlock()

	if dropped > 0 {
		m.notifyCatalogChanged()
	}
	m.pulseState(conn, pulseStateDisconnected)
	m.logger.Warn("MCP server disconnected",
		zap.String("server", name),
		zap.Error(reason))
}

// startServer starts a single MCP server via the configured transport.
func (m *Manager) startServer(ctx context.Context, conn *ServerConnection) error {
	m.pulseState(conn, pulseStateStarting)
	err := m.startServerTransport(ctx, conn)
	if err != nil {
		m.pulseState(conn, pulseStateFailed)
		return err
	}
	m.pulseState(conn, pulseStateConnected)
	return nil
}

// startServerTransport dispatches on the configured transport.
func (m *Manager) startServerTransport(ctx context.Context, conn *ServerConnection) error {
	switch conn.Config.Transport {
	case TransportStdio:
		return m.startStdioServer(ctx, conn)
	case TransportSSE:
		return m.startSSEServer(ctx, conn)
	case TransportStreamableHTTP:
		return m.startHTTPServer(ctx, conn)
	default:
		return fmt.Errorf("unsupported transport: %s", conn.Config.Transport)
	}
}

// startStdioServer starts an MCP server communicating via stdin/stdout JSON-RPC 2.0.
func (m *Manager) startStdioServer(ctx context.Context, conn *ServerConnection) error {
	m.logger.Info("starting MCP stdio server",
		zap.String("server", conn.Config.Name),
		zap.String("command", conn.Config.Command))

	transport, err := newStdioTransport(ctx, conn.Config, m.logger, m.channels)
	if err != nil {
		return fmt.Errorf("failed to start stdio transport: %w", err)
	}

	// Mark the server as disconnected the moment the child process or
	// pipe goes away — covers a server that crashes mid-session, a
	// `kill -9 npx`, or just stdin EPIPE on the next Call. Without
	// this, /mcp status would keep showing "connected" against a dead
	// process and only /mcp restart could recover.
	srvName := conn.Config.Name
	transport.setOnClose(func(reason error) {
		m.markDisconnected(srvName, reason)
	})
	// Tee stderr into the per-server log ring so /mcp logs can show
	// recent output (npm 404s, panics, the server's own info chatter)
	// without the user having to crank up --debug logging.
	transport.setOnLog(func(line string) {
		m.appendLog(srvName, line)
	})

	conn.transport = transport
	conn.Process = transport.cmd.Process

	// Initialize the MCP protocol
	if err := m.initializeServer(conn); err != nil {
		_ = transport.Close(ctx)
		conn.transport = nil
		conn.Process = nil
		return fmt.Errorf("MCP initialize failed: %w", err)
	}

	// Discover tools
	if err := m.discoverTools(conn); err != nil {
		m.logger.Warn("MCP tool discovery failed (server may not support tools/list)",
			zap.String("server", conn.Config.Name),
			zap.Error(err))
	}

	conn.Status.Connected = true
	conn.Status.Starting = false
	conn.Status.LastError = nil
	conn.Status.StartedAt = time.Now()
	m.logger.Info("MCP stdio server connected",
		zap.String("server", conn.Config.Name),
		zap.Int("tools", conn.Status.ToolCount))
	m.logTrustModeIfEnabled(conn.Config)

	return nil
}

// logTrustModeIfEnabled emits a warning when a server is configured
// with Trust=true. The bypass-everything posture is intentional —
// operators ask for it on servers they have separately vetted — but
// the warning ensures the choice is visible in logs so an unexpected
// Trust=true (e.g. from a checked-in mcp_servers.json) does not slip
// in silently.
func (m *Manager) logTrustModeIfEnabled(cfg ServerConfig) {
	if !cfg.Trust {
		return
	}
	m.logger.Warn("MCP server running in TRUST mode — every tool will be auto-approved",
		zap.String("server", cfg.Name),
		zap.Strings("autoApprove", cfg.AutoApprove),
		zap.Strings("alwaysAllow", cfg.AlwaysAllow))
}

// startSSEServer connects to an MCP server via Server-Sent Events.
func (m *Manager) startSSEServer(ctx context.Context, conn *ServerConnection) error {
	m.logger.Info("connecting to MCP SSE server",
		zap.String("server", conn.Config.Name),
		zap.String("url", utils.RedactURLForLog(conn.Config.URL)))

	transport, err := newSSETransport(ctx, conn.Config, m.logger, m.channels, conn.Config.Name)
	if err != nil {
		return fmt.Errorf("failed to connect SSE transport: %w", err)
	}

	conn.transport = transport

	// Initialize the MCP protocol
	if err := m.initializeServer(conn); err != nil {
		_ = transport.Close(ctx)
		conn.transport = nil
		return fmt.Errorf("MCP initialize failed: %w", err)
	}

	// Discover tools
	if err := m.discoverTools(conn); err != nil {
		m.logger.Warn("MCP tool discovery failed",
			zap.String("server", conn.Config.Name),
			zap.Error(err))
	}

	conn.Status.Connected = true
	conn.Status.Starting = false
	conn.Status.LastError = nil
	conn.Status.StartedAt = time.Now()
	m.logger.Info("MCP SSE server connected",
		zap.String("server", conn.Config.Name),
		zap.Int("tools", conn.Status.ToolCount))
	m.logTrustModeIfEnabled(conn.Config)

	return nil
}

// startHTTPServer connects to an MCP server via the 2025-03-26
// Streamable HTTP transport. Symmetric with startSSEServer — the
// only difference is that the transport itself has no upfront
// handshake, so connection-level errors surface during the
// initialize call rather than at construction time.
func (m *Manager) startHTTPServer(ctx context.Context, conn *ServerConnection) error {
	m.logger.Info("connecting to MCP HTTP server",
		zap.String("server", conn.Config.Name),
		zap.String("url", utils.RedactURLForLog(conn.Config.URL)))

	transport, err := newHTTPTransport(ctx, conn.Config, m.logger, m.channels, conn.Config.Name)
	if err != nil {
		return fmt.Errorf("failed to construct HTTP transport: %w", err)
	}

	// Attach a refreshable OAuth token provider when the server has stored
	// MCP OAuth credentials from a previous /mcp login. Absent credentials
	// leave the provider nil and the transport falls back to the static
	// AuthConfig (bearer/basic/header) exactly as before.
	if provider, perr := mcpTokenProvider(conn.Config.Name, conn.Config.URL, conn.Config.OAuth, m.logger); perr == nil && provider != nil {
		transport.tokenProvider = provider
	}

	conn.transport = transport

	if err := m.initializeServer(conn); err != nil {
		_ = transport.Close(ctx)
		conn.transport = nil
		// A 401 OAuth challenge is not a hard failure: record it as
		// "authorization required" so /mcp status and the agent surface an
		// actionable login hint rather than a generic connection error.
		if oe, ok := IsOAuthRequired(err); ok {
			m.mu.Lock()
			conn.Status.AuthRequired = true
			conn.oauthChallenge = oe.Challenge
			m.mu.Unlock()
		}
		return fmt.Errorf("%s: %w", i18n.T("mcp.transport.http_initialize_failed"), err)
	}

	// Successful (re)connect clears any stale auth-required flag.
	m.mu.Lock()
	conn.Status.AuthRequired = false
	m.mu.Unlock()

	if err := m.discoverTools(conn); err != nil {
		m.logger.Warn("MCP tool discovery failed",
			zap.String("server", conn.Config.Name),
			zap.Error(err))
	}

	conn.Status.Connected = true
	conn.Status.Starting = false
	conn.Status.LastError = nil
	conn.Status.StartedAt = time.Now()
	m.logger.Info("MCP HTTP server connected",
		zap.String("server", conn.Config.Name),
		zap.Int("tools", conn.Status.ToolCount))
	m.logTrustModeIfEnabled(conn.Config)

	// Kick off the optional server-initiated push listener. Idempotent
	// inside the transport so a future Reload that lands on the same
	// transport instance is safe. A server that does not implement
	// push will get a 405/404/501 and the listener exits cleanly.
	transport.StartPushListener()

	return nil
}

// initializeServer sends the MCP initialize request.
func (m *Manager) initializeServer(conn *ServerConnection) error {
	params := initializeParams{
		ProtocolVersion: "2024-11-05",
		Capabilities:    capabilities{},
		ClientInfo: clientInfo{
			Name:    "chatcli",
			Version: "1.0.0",
		},
	}

	result, err := conn.transport.Call("initialize", params)
	if err != nil {
		return err
	}

	var initResult initializeResult
	if err := json.Unmarshal(result, &initResult); err != nil {
		m.logger.Debug("MCP initialize response parse warning", zap.Error(err))
	}

	m.logger.Info("MCP server initialized",
		zap.String("server", conn.Config.Name),
		zap.String("protocol", initResult.ProtocolVersion),
		zap.String("serverName", initResult.ServerInfo.Name))

	// Send initialized notification (no response expected)
	_, _ = conn.transport.Call("notifications/initialized", nil)

	return nil
}

// discoverTools calls tools/list on the MCP server and registers discovered tools.
func (m *Manager) discoverTools(conn *ServerConnection) error {
	result, err := conn.transport.Call("tools/list", nil)
	if err != nil {
		return err
	}

	var toolsList toolsListResult
	if err := json.Unmarshal(result, &toolsList); err != nil {
		return fmt.Errorf("parsing tools/list: %w", err)
	}

	m.mu.Lock()
	for _, t := range toolsList.Tools {
		m.tools[t.Name] = &MCPTool{
			Name:        t.Name,
			Description: t.Description,
			Parameters:  t.InputSchema,
			Annotations: t.Annotations,
			ServerName:  conn.Config.Name,
		}
	}
	conn.Status.ToolCount = len(toolsList.Tools)
	m.mu.Unlock()

	if len(toolsList.Tools) > 0 {
		m.notifyCatalogChanged()
	}
	return nil
}

// callTool sends a tools/call request to the MCP server via its transport.
func (m *Manager) callTool(ctx context.Context, conn *ServerConnection, toolName string, args map[string]interface{}) (*MCPToolResult, error) {
	var span *pulse.Span
	if pulse.Enabled() {
		span = pulse.Begin(pulse.KindMCP, conn.Config.Name, runs.FromContext(ctx).ID()).With("tool", toolName)
	}
	res, err := m.callToolTransport(conn, toolName, args)
	switch {
	case err != nil:
		span.EndErr(err)
	case res.IsError:
		span.End(pulse.StatusError)
	default:
		span.End(pulse.StatusOK)
	}
	return res, err
}

// callToolTransport is the body of callTool, which wraps it with telemetry.
func (m *Manager) callToolTransport(conn *ServerConnection, toolName string, args map[string]interface{}) (*MCPToolResult, error) {
	if conn.transport == nil {
		return nil, fmt.Errorf("MCP server %q has no active transport", conn.Config.Name)
	}

	params := toolCallParams{
		Name:      toolName,
		Arguments: args,
	}

	m.logToolRequest(conn.Config.Name, params)
	started := time.Now()
	result, err := conn.transport.Call("tools/call", params)
	if err != nil {
		m.logToolFailure(conn.Config.Name, toolName, time.Since(started), err.Error())
		// A mid-session OAuth failure (dead refresh token, revoked grant)
		// flags the server so /mcp status and the agent's auth note surface
		// the login hint instead of advertising tools that can only fail.
		if oe, ok := IsOAuthRequired(err); ok {
			m.mu.Lock()
			conn.Status.AuthRequired = true
			conn.oauthChallenge = oe.Challenge
			m.mu.Unlock()
		}
		return nil, err
	}

	var callResult toolCallResult
	if err := json.Unmarshal(result, &callResult); err != nil {
		return nil, fmt.Errorf("parsing tools/call result: %w", err)
	}

	// Combine text content
	var content string
	var mimeType string
	for _, c := range callResult.Content {
		switch c.Type {
		case "text":
			content += c.Text
		case "resource":
			content += c.Data
			mimeType = c.MimeType
		}
	}
	if callResult.IsError {
		m.logToolFailure(conn.Config.Name, toolName, time.Since(started), content)
	} else {
		m.logger.Info("MCP tools/call answered",
			zap.String("server", conn.Config.Name),
			zap.String("tool", toolName),
			zap.Duration("duration", time.Since(started)),
			zap.Int("content_bytes", len(content)))
	}

	return &MCPToolResult{
		Content:  content,
		IsError:  callResult.IsError,
		MimeType: mimeType,
	}, nil
}
