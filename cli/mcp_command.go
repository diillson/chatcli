package cli

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	prompt "github.com/c-bata/go-prompt"
	"github.com/diillson/chatcli/cli/mcp"
	"github.com/diillson/chatcli/i18n"
	"github.com/diillson/chatcli/ui/kit"
)

// translateMCPError maps the manager's sentinel errors to localized
// user-facing messages. Anything that isn't a known sentinel passes
// through with its raw text so unexpected failures still surface
// (translated only by the surrounding "%v" template) without being
// silently swallowed.
func translateMCPError(err error) string {
	switch {
	case errors.Is(err, mcp.ErrServerNotConfigured):
		// Recover the server name from the wrapped sentinel rather
		// than re-receiving it from the caller — keeps each handler
		// to a single error format string.
		name := strings.TrimSpace(strings.TrimPrefix(err.Error(), mcp.ErrServerNotConfigured.Error()+": "))
		return i18n.T("mcp.cmd.unknown_server", strings.Trim(name, `"`))
	case errors.Is(err, mcp.ErrServerAlreadyRunning):
		name := strings.TrimSpace(strings.TrimPrefix(err.Error(), mcp.ErrServerAlreadyRunning.Error()+": "))
		return i18n.T("mcp.cmd.already_running", strings.Trim(name, `"`))
	default:
		return err.Error()
	}
}

func (cli *ChatCLI) handleMCPCommand(ctx context.Context, userInput string) {
	if cli.mcpManager == nil {
		fmt.Println()
		fmt.Println(uiBox("🔌", i18n.T("mcp.cmd.box_title"), ColorPurple))
		p := uiPrefix(ColorPurple)
		fmt.Println(p + colorize(i18n.T("mcp.cmd.not_enabled"), ColorYellow))
		fmt.Println(p)
		fmt.Println(p + colorize(i18n.T("mcp.cmd.enable_hint"), ColorGray))
		fmt.Println(p)
		fmt.Println(p + colorize(`  {`, ColorGray))
		fmt.Println(p + colorize(`    "mcpServers": [{`, ColorGray))
		fmt.Println(p + colorize(`      "name": "filesystem",`, ColorGray))
		fmt.Println(p + colorize(`      "transport": "stdio",`, ColorGray))
		fmt.Println(p + colorize(`      "command": "npx",`, ColorGray))
		fmt.Println(p + colorize(`      "args": ["-y", "@modelcontextprotocol/server-filesystem", "/workspace"],`, ColorGray))
		fmt.Println(p + colorize(`      "enabled": true`, ColorGray))
		fmt.Println(p + colorize(`    }]`, ColorGray))
		fmt.Println(p + colorize(`  }`, ColorGray))
		fmt.Println(p)
		fmt.Println(uiBoxEnd(ColorPurple))
		fmt.Println()
		return
	}

	args := strings.Fields(userInput)
	subcommand := ""
	if len(args) > 1 {
		subcommand = args[1]
	}
	name := ""
	if len(args) > 2 {
		name = args[2]
	}

	switch subcommand {
	case "restart", "start", "stop", "reload", "login", "auth", "logout":
		// The MCP tool catalog is part of the stable prefix.
		defer cli.notePrefixChanged("mcp " + subcommand)
	}
	switch subcommand {
	case "", "status":
		cli.mcpShowStatus(name)
	case "tools":
		cli.mcpShowTools(name)
	case "restart":
		cli.mcpRestart(ctx, name)
	case "start":
		cli.mcpStart(name)
	case "stop":
		cli.mcpStop(name)
	case "reload":
		cli.mcpReload()
	case "logs":
		cli.mcpLogs(name)
	case "login", "auth":
		cli.mcpLogin(ctx, name)
	case "logout":
		cli.mcpLogout(ctx, name)
	default:
		fmt.Println(colorize("  "+i18n.T("mcp.cmd.usage"), ColorYellow))
	}
}

// mcpLogin runs the interactive OAuth authorization flow for a remote MCP
// server and reconnects it. Mirrors the @mcp-login agent tool for humans.
func (cli *ChatCLI) mcpLogin(ctx context.Context, name string) {
	if strings.TrimSpace(name) == "" {
		fmt.Println(colorize("  "+i18n.T("mcp.cmd.login_usage"), ColorYellow))
		return
	}
	// Logging in starts the server: the user's earlier /mcp stop is over.
	cli.mcpUserStops.Delete(name)
	fmt.Println(colorize("  "+i18n.T("mcp.cmd.login_starting", name), ColorCyan))
	if err := cli.mcpManager.LoginOAuth(ctx, name); err != nil {
		fmt.Println(colorize("  "+i18n.T("mcp.cmd.login_failed", err), ColorRed))
		return
	}
	tools := 0
	for _, s := range cli.mcpManager.GetServerStatus() {
		if s.Name == name {
			tools = s.ToolCount
			break
		}
	}
	fmt.Println(colorize("  "+i18n.T("mcp.cmd.login_ok", name, tools), ColorGreen))
}

// mcpLogout forgets a server's stored OAuth credential and stops the server.
func (cli *ChatCLI) mcpLogout(ctx context.Context, name string) {
	if strings.TrimSpace(name) == "" {
		fmt.Println(colorize("  "+i18n.T("mcp.cmd.logout_usage"), ColorYellow))
		return
	}
	if err := cli.mcpManager.LogoutOAuth(ctx, name); err != nil {
		fmt.Println(colorize("  "+i18n.T("mcp.cmd.logout_failed", err), ColorRed))
		return
	}
	fmt.Println(colorize("  "+i18n.T("mcp.cmd.logout_ok", name), ColorGreen))
}

func (cli *ChatCLI) mcpShowStatus(filter string) {
	statuses := cli.mcpManager.GetServerStatus()
	tools := cli.mcpManager.GetTools()

	fmt.Println()
	fmt.Println(uiBox("🔌", i18n.T("mcp.cmd.box_title"), ColorCyan))
	p := uiPrefix(ColorCyan)

	cli.renderMCPConfigIssues(p)
	if len(statuses) == 0 {
		fmt.Println(p + colorize(i18n.T("mcp.cmd.no_servers"), ColorGray))
		fmt.Println(uiBoxEnd(ColorCyan))
		return
	}

	matched := 0
	for _, s := range statuses {
		if filter != "" && s.Name != filter {
			continue
		}
		matched++
		icon := "●"
		statusColor := ColorGreen
		statusText := i18n.T("mcp.cmd.status_connected")
		switch {
		case s.Connected:
			// keep green/●
		case s.Starting:
			icon = "◌"
			statusColor = ColorYellow
			statusText = i18n.T("mcp.cmd.status_starting")
		case s.AuthRequired:
			icon = kit.Plain("🔒")
			statusColor = ColorYellow
			statusText = i18n.T("mcp.cmd.status_auth_required")
		default:
			icon = "○"
			statusColor = ColorRed
			statusText = i18n.T("mcp.cmd.status_disconnected")
		}

		uptime := ""
		if s.Connected && !s.StartedAt.IsZero() {
			uptime = colorize(fmt.Sprintf(" (%s)", time.Since(s.StartedAt).Truncate(time.Second)), ColorGray)
		}

		fmt.Println(p + fmt.Sprintf("  %s%s%s %s%-15s%s %s%s%s  %s%s%s%s",
			statusColor, icon, ColorReset,
			ColorBold, s.Name, ColorReset,
			statusColor, statusText, ColorReset,
			ColorCyan, i18n.T("mcp.cmd.tools_count", s.ToolCount), ColorReset,
			uptime))

		if s.LastError != nil {
			fmt.Println(p + colorize(fmt.Sprintf("    ↳ %v", s.LastError), ColorRed))
		}
		if s.AuthRequired {
			fmt.Println(p + colorize("    ↳ "+i18n.T("mcp.cmd.auth_required_hint", s.Name), ColorYellow))
		}

		// Metadata block: description, category+tags, trust flag.
		// Every line is best-effort — we only emit it when the
		// underlying field is non-empty so an unmetada-ted server
		// renders exactly like before.
		if cfg, ok := cli.mcpManager.GetServerConfig(s.Name); ok {
			cli.renderMCPServerMetadata(p, cfg)
		}
	}

	if filter != "" && matched == 0 {
		fmt.Println(p + colorize(i18n.T("mcp.cmd.unknown_server", filter), ColorRed))
		fmt.Println(uiBoxEnd(ColorCyan))
		return
	}

	if filter == "" {
		fmt.Println(p)
		fmt.Println(p + fmt.Sprintf("  %s%s%s %s",
			ColorGray, i18n.T("mcp.cmd.total_label")+":", ColorReset,
			i18n.T("mcp.cmd.total_summary", len(statuses), fmt.Sprintf("%s%d%s", ColorLime, len(tools), ColorReset))))
	}
	fmt.Println(uiBoxEnd(ColorCyan))
	fmt.Println()
}

func (cli *ChatCLI) mcpShowTools(filter string) {
	tools := cli.mcpManager.GetTools()

	fmt.Println()
	fmt.Println(uiBox("🔧", i18n.T("mcp.cmd.box_tools_title"), ColorCyan))
	p := uiPrefix(ColorCyan)

	if filter != "" && !cli.mcpServerExists(filter) {
		fmt.Println(p + colorize(i18n.T("mcp.cmd.unknown_server", filter), ColorRed))
		fmt.Println(uiBoxEnd(ColorCyan))
		return
	}

	if len(tools) == 0 {
		fmt.Println(p + colorize(i18n.T("mcp.cmd.no_tools"), ColorGray))
		fmt.Println(uiBoxEnd(ColorCyan))
		return
	}

	wantPrefix := ""
	if filter != "" {
		wantPrefix = fmt.Sprintf("[MCP:%s]", filter)
	}

	shown := 0
	for _, t := range tools {
		if wantPrefix != "" && !strings.HasPrefix(t.Function.Description, wantPrefix) {
			continue
		}
		shown++
		fmt.Println(p + fmt.Sprintf("  %s%s%s", ColorLime, t.Function.Name, ColorReset))
		fmt.Println(p + fmt.Sprintf("  %s%s%s", ColorGray, t.Function.Description, ColorReset))
		if t.Function.Parameters != nil {
			if props, ok := t.Function.Parameters["properties"].(map[string]interface{}); ok {
				for pname := range props {
					fmt.Println(p + fmt.Sprintf("    %s·%s %s", ColorPurple, ColorReset, pname))
				}
			}
		}
		fmt.Println(p)
	}
	if filter != "" && shown == 0 {
		fmt.Println(p + colorize(i18n.T("mcp.cmd.no_tools_for_server", filter), ColorGray))
	}
	fmt.Println(uiBoxEnd(ColorCyan))
	fmt.Println()
}

func (cli *ChatCLI) mcpRestart(ctx context.Context, name string) {
	if name != "" {
		cli.mcpRestartOne(name)
		return
	}

	fmt.Println()
	fmt.Println(uiBox("🔄", i18n.T("mcp.cmd.box_restart_title"), ColorYellow))
	p := uiPrefix(ColorYellow)
	fmt.Println(p + colorize(i18n.T("mcp.cmd.restarting"), ColorGray))

	stopCtx, cancelStop := context.WithTimeout(ctx, 5*time.Second)
	cli.mcpManager.StopAll(stopCtx)
	cancelStop()
	if cli.mcpCancel != nil {
		cli.mcpCancel()
	}

	cli.mcpUserStops.Clear()
	mcpCtx, cancel := context.WithCancel(ctx)
	if err := cli.mcpManager.StartAll(mcpCtx); err != nil {
		fmt.Println(p + colorize(i18n.T("mcp.cmd.restart_error", err), ColorRed))
		fmt.Println(uiBoxEnd(ColorYellow))
		cancel()
		return
	}

	cli.mcpCtxMu.Lock()
	cli.mcpCtx = mcpCtx
	cli.mcpCancel = cancel
	cli.mcpCtxMu.Unlock()
	statuses := cli.mcpManager.GetServerStatus()
	tools := cli.mcpManager.GetTools()
	fmt.Println(p + fmt.Sprintf("%s✓%s %s",
		ColorGreen, ColorReset,
		i18n.T("mcp.cmd.restart_success", len(statuses), len(tools))))
	fmt.Println(uiBoxEnd(ColorYellow))
	fmt.Println()
}

func (cli *ChatCLI) mcpRestartOne(name string) {
	if !cli.mcpServerExists(name) {
		fmt.Println(colorize("  "+i18n.T("mcp.cmd.unknown_server", name), ColorRed))
		return
	}
	fmt.Println()
	fmt.Println(uiBox("🔄", i18n.T("mcp.cmd.box_restart_title"), ColorYellow))
	p := uiPrefix(ColorYellow)
	fmt.Println(p + colorize(i18n.T("mcp.cmd.restarting_one", name), ColorGray))

	cli.mcpUserStops.Delete(name)
	if err := cli.mcpRestartServer(name); err != nil {
		fmt.Println(p + colorize(i18n.T("mcp.cmd.restart_error", translateMCPError(err)), ColorRed))
		fmt.Println(uiBoxEnd(ColorYellow))
		return
	}
	fmt.Println(p + fmt.Sprintf("%s✓%s %s", ColorGreen, ColorReset, i18n.T("mcp.cmd.restart_one_success", name)))
	fmt.Println(uiBoxEnd(ColorYellow))
	fmt.Println()
}

// mcpRestartServer stops and starts one configured server on the
// long-lived MCP context: the body of /mcp restart <name> and of the
// @mcp-login restart verb.
//
// Stop and start are one unit per server: two interleaved restarts would
// each start a process and the manager would keep only the second.
func (cli *ChatCLI) mcpRestartServer(name string) error {
	mu := cli.mcpServerLock(name)
	mu.Lock()
	defer mu.Unlock()
	// Read under the lock /mcp restart swaps it under. Inline on purpose: a
	// helper returning it makes contextcheck demand ctx from every caller.
	cli.mcpCtxMu.Lock()
	ctx := cli.mcpCtx
	cli.mcpCtxMu.Unlock()
	if err := cli.mcpManager.StopOne(ctx, name); err != nil {
		return err
	}
	return cli.mcpManager.StartOne(ctx, name)
}

// mcpServerLock returns the mutex that serializes stop/start of one server.
func (cli *ChatCLI) mcpServerLock(name string) *sync.Mutex {
	mu, _ := cli.mcpServerLocks.LoadOrStore(name, &sync.Mutex{})
	return mu.(*sync.Mutex)
}

// mcpStoppedByUser reports whether the user stopped this server and it is
// still down: what every path by which the model could start a server asks.
// A mark on a server that runs again or left the config is stale: dropped.
func (cli *ChatCLI) mcpStoppedByUser(name string) bool {
	if _, marked := cli.mcpUserStops.Load(name); !marked {
		return false
	}
	for _, s := range cli.mcpManager.GetServerStatus() {
		if s.Name == name && !s.Connected && !s.Starting {
			return true
		}
	}
	cli.mcpUserStops.Delete(name)
	return false
}

// mcpForgetUserStops drops the marks a configuration reload made moot:
// servers it started or restarted (the user's edit) and servers it removed.
func (cli *ChatCLI) mcpForgetUserStops(diff mcp.ReloadDiff) {
	for _, names := range [][]string{diff.Started, diff.Updated, diff.Stopped} {
		for _, name := range names {
			cli.mcpUserStops.Delete(name)
		}
	}
}

// mcpSetRunning starts or stops one configured MCP server: the single
// code path behind /mcp start, /mcp stop and the web UI's toggle. It also
// records the user's stop, which the model's restart verb must respect.
func (cli *ChatCLI) mcpSetRunning(name string, on bool) error {
	mu := cli.mcpServerLock(name)
	mu.Lock()
	defer mu.Unlock()
	cli.mcpCtxMu.Lock()
	ctx := cli.mcpCtx
	cli.mcpCtxMu.Unlock()
	if on {
		cli.mcpUserStops.Delete(name)
		return cli.mcpManager.StartOne(ctx, name)
	}
	err := cli.mcpManager.StopOne(ctx, name)
	if err == nil {
		cli.mcpUserStops.Store(name, true)
	}
	return err
}

func (cli *ChatCLI) mcpStart(name string) {
	if name == "" {
		fmt.Println(colorize("  "+i18n.T("mcp.cmd.usage_start"), ColorYellow))
		return
	}
	if err := cli.mcpSetRunning(name, true); err != nil {
		fmt.Println(colorize("  "+i18n.T("mcp.cmd.start_error", translateMCPError(err)), ColorRed))
		return
	}
	fmt.Println(colorize("  "+i18n.T("mcp.cmd.start_success", name), ColorGreen))
}

func (cli *ChatCLI) mcpStop(name string) {
	if name == "" {
		fmt.Println(colorize("  "+i18n.T("mcp.cmd.usage_stop"), ColorYellow))
		return
	}
	if err := cli.mcpSetRunning(name, false); err != nil {
		fmt.Println(colorize("  "+i18n.T("mcp.cmd.stop_error", translateMCPError(err)), ColorRed))
		return
	}
	fmt.Println(colorize("  "+i18n.T("mcp.cmd.stop_success", name), ColorGreen))
}

func (cli *ChatCLI) mcpReload() {
	if cli.mcpConfigPath == "" {
		fmt.Println(colorize("  "+i18n.T("mcp.cmd.reload_no_path"), ColorYellow))
		return
	}
	diff, err := cli.mcpManager.Reload(cli.mcpCtx, cli.mcpConfigPath)
	if err != nil {
		fmt.Println(colorize("  "+i18n.T("mcp.cmd.reload_error", err), ColorRed))
		return
	}
	cli.mcpForgetUserStops(diff)
	cli.renderMCPConfigIssues("  ")
	total := len(diff.Started) + len(diff.Stopped) + len(diff.Updated)
	if total == 0 {
		fmt.Println(colorize("  "+i18n.T("mcp.cmd.reload_no_changes"), ColorGray))
		return
	}
	fmt.Println(colorize(
		fmt.Sprintf("  ✓ %s",
			i18n.T("mcp.cmd.reload_summary",
				len(diff.Started), len(diff.Stopped), len(diff.Updated))),
		ColorGreen))
	if len(diff.Started) > 0 {
		fmt.Println(colorize("    + "+strings.Join(diff.Started, ", "), ColorLime))
	}
	if len(diff.Stopped) > 0 {
		fmt.Println(colorize("    - "+strings.Join(diff.Stopped, ", "), ColorRed))
	}
	if len(diff.Updated) > 0 {
		fmt.Println(colorize("    ~ "+strings.Join(diff.Updated, ", "), ColorYellow))
	}
}

func (cli *ChatCLI) mcpLogs(name string) {
	if name == "" {
		fmt.Println(colorize("  "+i18n.T("mcp.cmd.usage_logs"), ColorYellow))
		return
	}
	if !cli.mcpServerExists(name) {
		fmt.Println(colorize("  "+i18n.T("mcp.cmd.unknown_server", name), ColorRed))
		return
	}
	lines := cli.mcpManager.RecentLogs(name)
	fmt.Println()
	fmt.Println(uiBox("📜", i18n.T("mcp.cmd.box_logs_title", name), ColorCyan))
	p := uiPrefix(ColorCyan)
	if len(lines) == 0 {
		fmt.Println(p + colorize(i18n.T("mcp.cmd.no_logs"), ColorGray))
		fmt.Println(uiBoxEnd(ColorCyan))
		return
	}
	for _, line := range lines {
		fmt.Println(p + "  " + line)
	}
	fmt.Println(uiBoxEnd(ColorCyan))
	fmt.Println()
}

// mcpServerExists returns true when the named server is currently
// configured (either running or stopped-but-known). Used to give a
// crisp "unknown server" message instead of a confusing pass-through.
func (cli *ChatCLI) mcpServerExists(name string) bool {
	for _, s := range cli.mcpManager.GetServerStatus() {
		if s.Name == name {
			return true
		}
	}
	return false
}

// getMCPSuggestions powers /mcp completion. Two completion phases:
//
//  1. Right after `/mcp ` — suggest the subcommand list.
//  2. After a subcommand that takes a server name — suggest the names
//     of currently configured servers. This makes start/stop/restart/
//     logs/status/tools self-discoverable; the user does not need to
//     remember the exact server name they chose in mcp_servers.json.
func (cli *ChatCLI) getMCPSuggestions(d prompt.Document) []prompt.Suggest {
	subcommands := []prompt.Suggest{
		{Text: "status", Description: i18n.T("mcp.cmd.sug_status")},
		{Text: "tools", Description: i18n.T("mcp.cmd.sug_tools")},
		{Text: "restart", Description: i18n.T("mcp.cmd.sug_restart")},
		{Text: "start", Description: i18n.T("mcp.cmd.sug_start")},
		{Text: "stop", Description: i18n.T("mcp.cmd.sug_stop")},
		{Text: "reload", Description: i18n.T("mcp.cmd.sug_reload")},
		{Text: "logs", Description: i18n.T("mcp.cmd.sug_logs")},
		{Text: "login", Description: i18n.T("mcp.cmd.sug_login")},
		{Text: "logout", Description: i18n.T("mcp.cmd.sug_logout")},
	}

	// Tokenize what the user has typed so far (excluding the leading
	// "/mcp"). Position 0 = subcommand, position 1 = server name.
	text := d.TextBeforeCursor()
	fields := strings.Fields(text)
	// Strip the leading "/mcp" token if present so the index lines up
	// with subcommand/argument positions regardless of trailing space.
	if len(fields) > 0 && fields[0] == "/mcp" {
		fields = fields[1:]
	}
	endsWithSpace := strings.HasSuffix(text, " ")

	switch {
	case len(fields) == 0, len(fields) == 1 && !endsWithSpace:
		return prompt.FilterHasPrefix(subcommands, d.GetWordBeforeCursor(), true)
	case (len(fields) == 1 && endsWithSpace) || (len(fields) == 2 && !endsWithSpace):
		// Second position: only some subcommands take a server name.
		sub := fields[0]
		if !mcpSubcommandTakesServerName(sub) {
			return nil
		}
		if cli.mcpManager == nil {
			return nil
		}
		names := cli.mcpManager.ServerNames()
		out := make([]prompt.Suggest, 0, len(names))
		for _, n := range names {
			out = append(out, prompt.Suggest{Text: n})
		}
		return prompt.FilterHasPrefix(out, d.GetWordBeforeCursor(), true)
	}
	return nil
}

func mcpSubcommandTakesServerName(sub string) bool {
	switch sub {
	case "start", "stop", "restart", "logs", "status", "tools", "login", "logout", "auth":
		return true
	}
	return false
}

// renderMCPServerMetadata appends the optional metadata block under
// the main status line for a server. Each row is emitted only when
// its source field is populated, so a config with none of these
// extras renders exactly like the legacy single-line format.
//
// Layout (each line conditionally present):
//
//   - description text wrapped to one line
//   - [category]  #tag1 #tag2 ...
//   - ⚠ TRUST mode active — every tool auto-approved
//   - auto-approve: N tools
//   - hidden tools: N
func (cli *ChatCLI) renderMCPServerMetadata(prefix string, cfg mcp.ServerConfig) {
	if desc := strings.TrimSpace(cfg.Description); desc != "" {
		fmt.Println(prefix + fmt.Sprintf("    %s%s%s", ColorGray, desc, ColorReset))
	}
	if line := mcpCategoryTagsLine(cfg); line != "" {
		fmt.Println(prefix + "    " + line)
	}
	if cfg.Trust {
		fmt.Println(prefix + fmt.Sprintf("    %s%s %s%s",
			ColorYellow, kit.Plain("⚠"), i18n.T("mcp.cmd.trust_mode_active"), ColorReset))
	}
	if autoCount := len(cfg.AutoApproveSet()); autoCount > 0 && !cfg.Trust {
		fmt.Println(prefix + fmt.Sprintf("    %s%s%s",
			ColorGray, i18n.T("mcp.cmd.auto_approve_count", autoCount), ColorReset))
	}
	if hidden := mcpHiddenToolCount(cfg); hidden > 0 {
		fmt.Println(prefix + fmt.Sprintf("    %s%s%s",
			ColorGray, i18n.T("mcp.cmd.hidden_tools_count", hidden), ColorReset))
	}
}

// renderMCPConfigIssues prints what the last read of the MCP config could not
// use: one line per skipped entry, or the syntax error of the whole file.
func (cli *ChatCLI) renderMCPConfigIssues(prefix string) {
	for _, issue := range cli.mcpManager.ConfigIssues() {
		fmt.Println(prefix + colorize(kit.Plain("⚠")+" "+mcpConfigIssueText(issue), ColorYellow))
	}
}

func mcpConfigIssueText(issue mcp.ConfigIssue) string {
	if issue.Server == "" {
		return i18n.T("mcp.config.issue_file", issue.Err)
	}
	return i18n.T("mcp.config.issue_server", issue.Server, issue.Err)
}

// mcpCategoryTagsLine builds the "[category]  #tag1 #tag2" string,
// returning empty when neither field carries content. Kept separate
// so the rendering side reads as a series of one-liners.
func mcpCategoryTagsLine(cfg mcp.ServerConfig) string {
	cat := strings.TrimSpace(cfg.Category)
	tags := make([]string, 0, len(cfg.Tags))
	for _, tag := range cfg.Tags {
		if t := strings.TrimSpace(tag); t != "" {
			tags = append(tags, "#"+t)
		}
	}
	if cat == "" && len(tags) == 0 {
		return ""
	}
	var parts []string
	if cat != "" {
		parts = append(parts, fmt.Sprintf("%s[%s]%s", ColorCyan, cat, ColorReset))
	}
	if len(tags) > 0 {
		parts = append(parts, fmt.Sprintf("%s%s%s", ColorPurple, strings.Join(tags, " "), ColorReset))
	}
	return strings.Join(parts, "  ")
}

// mcpHiddenToolCount returns the count of tools the operator has
// explicitly hidden via EnabledTools (allowlist) or DisabledTools
// (blocklist). The exact "wildcard hides everything" case is treated
// as zero hidden tools because there is no concrete count to show —
// the empty tool list speaks for itself.
func mcpHiddenToolCount(cfg mcp.ServerConfig) int {
	if len(cfg.EnabledTools) > 0 {
		// We can't know the total tool count for the server without
		// asking the manager — the bare-list view in /mcp status is
		// not the place for that lookup, so we just surface the size
		// of the allowlist as "N tools allowed" via the enabledTools
		// field on the metadata line below. Hidden count: 0 here.
		return 0
	}
	hidden := 0
	for _, t := range cfg.DisabledTools {
		if strings.TrimSpace(t) != "" {
			hidden++
		}
	}
	return hidden
}
