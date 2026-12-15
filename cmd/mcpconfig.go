/*
 * ChatCLI - Command Line Interface for LLM interaction
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */

/*
 * Package cmd — mcpconfig.go
 *
 * Implements `chatcli mcp {add|list|get|remove}`: shell-level management of
 * the MCP client configuration (~/.chatcli/mcp_servers.json), mirroring the
 * `claude mcp add` developer experience:
 *
 *   chatcli mcp add <name> [--env K=V]... [--cwd DIR] -- <command> [args...]
 *   chatcli mcp add --transport sse  <name> <url> [--header 'K: V']...
 *   chatcli mcp add --transport http <name> <url> [--header 'K: V']...
 *   chatcli mcp add-json <name> '<json>'
 *   chatcli mcp list
 *   chatcli mcp get <name>
 *   chatcli mcp remove <name>
 *
 * Edits go through mcp.UpsertServer and mcp.RemoveServer, which change only
 * the entry concerned: comments and unknown keys survive an add or remove.
 */
package cmd

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/diillson/chatcli/cli/mcp"
	"github.com/diillson/chatcli/i18n"
	"github.com/diillson/chatcli/utils"
)

// RunMCPConfig dispatches the `chatcli mcp <verb>` subcommands.
func RunMCPConfig(args []string) error {
	if len(args) == 0 {
		printMCPUsage()
		return nil
	}
	verb, rest := args[0], args[1:]
	switch verb {
	case "add":
		return mcpAdd(rest)
	case "add-json":
		return mcpAddJSON(rest)
	case "list", "ls":
		return mcpList()
	case "get":
		return mcpGet(rest)
	case "remove", "rm":
		return mcpRemove(rest)
	case "help", "-h", "--help":
		printMCPUsage()
		return nil
	default:
		printMCPUsage()
		return fmt.Errorf("%s", i18n.T("mcpcfg.unknown_verb", verb))
	}
}

func printMCPUsage() {
	fmt.Println(`Usage:
  chatcli mcp add <name> [flags] -- <command> [args...]   add a stdio server
  chatcli mcp add --transport sse|http <name> <url>       add a remote server
  chatcli mcp add-json <name> '<json>'                    add a server from the JSON of another MCP client
  chatcli mcp list                                        list configured servers
  chatcli mcp get <name>                                  show one server's config
  chatcli mcp remove <name>                               remove a server

Flags for add:
  --transport stdio|sse|http   transport (default: stdio)
  --env KEY=VALUE              environment variable (repeatable, stdio)
  --header 'Key: Value'        HTTP header (repeatable, sse/http)
  --cwd DIR                    working directory (stdio)
  --description TEXT           human description shown in /mcp status
  --disabled                   add the server disabled (enabled by default)
  --bearer TOKEN               typed bearer auth for sse/http; use ${VAR} to keep the secret in the shell
  --basic USER:PASS            typed basic auth for sse/http (supports ${VAR})
  --auth-header 'Name: value'  typed custom-header auth for sse/http (supports ${VAR})
  --client-id ID               pre-registered OAuth client (sse/http)
  --client-secret SECRET       OAuth client secret; use '${VAR}' to keep it in the shell
  --oauth-scope SCOPE          OAuth scope to request (repeatable)
  --oauth-resource URI         OAuth resource parameter; '' sends none
  --callback-port PORT         port of the http://localhost:PORT/callback redirect (default 8765)

Examples:
  chatcli mcp add filesystem -- npx -y @modelcontextprotocol/server-filesystem ~/Documents
  chatcli mcp add github --env GITHUB_TOKEN=ghp_xxx -- npx -y @modelcontextprotocol/server-github
  chatcli mcp add --transport sse linear https://mcp.linear.app/sse
  chatcli mcp add --transport http secure https://mcp.example.com/mcp --bearer '${MCP_TOKEN}'
  chatcli mcp add --transport http corp https://mcp.example.com/mcp --client-id abc --oauth-scope api://abc/read --oauth-resource ''
  chatcli mcp add-json corp '{"type":"http","url":"https://mcp.example.com/mcp","oauth":{"clientId":"abc"}}'
  chatcli mcp add chatcli-nested -- chatcli mcp-server`)
}

// repeatable implements flag.Value for repeatable string flags.
type repeatable []string

func (r *repeatable) String() string { return strings.Join(*r, ",") }
func (r *repeatable) Set(v string) error {
	*r = append(*r, v)
	return nil
}

func mcpAdd(args []string) error {
	// Everything after a literal "--" is the stdio command line and must
	// not be parsed as flags (mirrors `claude mcp add`).
	var cmdline []string
	for i, a := range args {
		if a == "--" {
			cmdline = args[i+1:]
			args = args[:i]
			break
		}
	}

	fs := flag.NewFlagSet("mcp add", flag.ContinueOnError)
	transport := fs.String("transport", "stdio", "transport: stdio|sse|http")
	cwd := fs.String("cwd", "", "working directory (stdio)")
	description := fs.String("description", "", "human description")
	disabled := fs.Bool("disabled", false, "add the server disabled")
	bearer := fs.String("bearer", "", "bearer token for sse/http (supports ${VAR} expansion at request time)")
	basic := fs.String("basic", "", "user:pass basic auth for sse/http (supports ${VAR})")
	authHeader := fs.String("auth-header", "", "'Header-Name: value' typed auth for sse/http (supports ${VAR})")
	var oauth oauthFlags
	oauth.register(fs)
	var envs, headers repeatable
	fs.Var(&envs, "env", "KEY=VALUE (repeatable)")
	fs.Var(&headers, "header", "'Key: Value' (repeatable)")
	// Iterative parse so flags may appear before or after positionals
	// (stdlib flag stops at the first non-flag token, but the natural CLI
	// shape is `mcp add <name> --env K=V -- cmd`).
	var pos []string
	for {
		if err := fs.Parse(args); err != nil {
			return err
		}
		rest := fs.Args()
		if len(rest) == 0 {
			break
		}
		pos = append(pos, rest[0])
		args = rest[1:]
	}
	if len(pos) < 1 {
		return fmt.Errorf("%s", i18n.T("mcpcfg.add.name_required"))
	}
	name := pos[0]

	cfg := mcp.ServerConfig{
		Name:        name,
		Enabled:     !*disabled,
		Description: *description,
	}

	switch strings.ToLower(*transport) {
	case "stdio", "":
		cfg.Transport = mcp.TransportStdio
		if len(cmdline) == 0 {
			return fmt.Errorf("%s", i18n.T("mcpcfg.add.command_required"))
		}
		cfg.Command = cmdline[0]
		cfg.Args = cmdline[1:]
		cfg.Cwd = *cwd
		if len(envs) > 0 {
			cfg.Env = map[string]string{}
			for _, kv := range envs {
				k, v, ok := strings.Cut(kv, "=")
				if !ok || k == "" {
					return fmt.Errorf("%s", i18n.T("mcpcfg.add.bad_env", kv))
				}
				cfg.Env[k] = v
			}
		}
	case "sse", "http":
		if err := fillRemoteConfig(&cfg, *transport, pos, headers); err != nil {
			return err
		}
		auth, err := buildTypedAuth(*bearer, *basic, *authHeader)
		if err != nil {
			return err
		}
		cfg.Auth = auth
		cfg.OAuth = oauth.config(fs)
	default:
		return fmt.Errorf("%s", i18n.T("mcpcfg.add.bad_transport", *transport))
	}

	return storeMCPServers(cfg)
}

// oauthFlags are the `mcp add` flags of a pre-registered OAuth client.
type oauthFlags struct {
	clientID, clientSecret, resource *string
	callbackPort                     *int
	scopes                           repeatable
}

func (o *oauthFlags) register(fs *flag.FlagSet) {
	o.clientID = fs.String("client-id", "", "pre-registered OAuth client id (sse/http)")
	o.clientSecret = fs.String("client-secret", "", "OAuth client secret (supports ${VAR})")
	o.resource = fs.String("oauth-resource", "", "OAuth resource parameter; empty sends none")
	o.callbackPort = fs.Int("callback-port", 0, "port of the http://localhost:PORT/callback redirect")
	fs.Var(&o.scopes, "oauth-scope", "OAuth scope to request (repeatable)")
}

// config returns the settings given, or nil when there are none. An explicit
// empty --oauth-resource counts: it asks for no resource parameter.
func (o *oauthFlags) config(fs *flag.FlagSet) *mcp.OAuthConfig {
	cfg := &mcp.OAuthConfig{
		ClientID: *o.clientID, ClientSecret: *o.clientSecret,
		Scopes: o.scopes, CallbackPort: *o.callbackPort,
	}
	given := false
	fs.Visit(func(f *flag.Flag) {
		switch f.Name {
		case "oauth-resource":
			cfg.Resource = o.resource
			given = true
		case "client-id", "client-secret", "callback-port", "oauth-scope":
			given = true
		}
	})
	if !given {
		return nil
	}
	return cfg
}

// mcpAddJSON adds servers from the JSON of any MCP client: one entry with
// the name given, or a whole document, whose servers bring their own names.
func mcpAddJSON(args []string) error {
	if len(args) == 0 || len(args) > 2 {
		return fmt.Errorf("%s", i18n.T("mcpcfg.addjson.usage"))
	}
	doc := []byte(args[len(args)-1])
	if len(args) == 2 {
		name, err := json.Marshal(args[0])
		if err != nil {
			return err
		}
		// The line break ends a trailing // comment in the argument.
		doc = []byte(`{"mcpServers":{` + string(name) + `:` + args[1] + "\n}}")
	}
	parsed, err := mcp.ParseConfig(doc)
	if err != nil {
		return fmt.Errorf("%s: %w", i18n.T("mcpcfg.addjson.invalid"), err)
	}
	if len(parsed.Issues) > 0 {
		issue := parsed.Issues[0]
		return fmt.Errorf("%s", i18n.T("mcp.config.issue_server", issue.Server, issue.Err))
	}
	if len(parsed.Servers) == 0 {
		return fmt.Errorf("%s", i18n.T("mcpcfg.addjson.usage"))
	}
	for _, s := range parsed.Servers {
		if s.Transport == "" {
			return fmt.Errorf("%s", i18n.T("mcpcfg.addjson.no_target", s.Name))
		}
	}
	return storeMCPServers(parsed.Servers...)
}

// storeMCPServers writes the servers to the config file, each replacing the
// entry of the same name if there is one.
func storeMCPServers(servers ...mcp.ServerConfig) error {
	path := mcp.DefaultConfigPath()
	data, err := readMCPConfigFile()
	if err != nil {
		return err
	}
	messages := make([]string, 0, len(servers))
	for _, cfg := range servers {
		updated, replaced, err := mcp.UpsertServer(data, cfg)
		if err != nil {
			return fmt.Errorf("%s: %w", i18n.T("mcpcfg.parse_failed", path), err)
		}
		data = updated
		if replaced {
			messages = append(messages, i18n.T("mcpcfg.add.updated", cfg.Name, path))
		} else {
			messages = append(messages, i18n.T("mcpcfg.add.added", cfg.Name, path))
		}
	}
	if err := saveMCPConfigFile(data); err != nil {
		return err
	}
	fmt.Println(strings.Join(messages, "\n"))
	return nil
}

// fillRemoteConfig populates the sse/http fields: URL positional and raw
// headers (the Claude Code-compatible --header "Authorization: Bearer x").
func fillRemoteConfig(cfg *mcp.ServerConfig, transport string, pos []string, headers repeatable) error {
	if strings.ToLower(transport) == "sse" {
		cfg.Transport = mcp.TransportSSE
	} else {
		cfg.Transport = mcp.TransportStreamableHTTP
	}
	if len(pos) < 2 || !strings.HasPrefix(pos[1], "http") {
		return fmt.Errorf("%s", i18n.T("mcpcfg.add.url_required", transport))
	}
	cfg.URL = pos[1]
	if len(headers) == 0 {
		return nil
	}
	cfg.Headers = map[string]string{}
	for _, h := range headers {
		k, v, ok := strings.Cut(h, ":")
		if !ok || strings.TrimSpace(k) == "" {
			return fmt.Errorf("%s", i18n.T("mcpcfg.add.bad_header", h))
		}
		cfg.Headers[strings.TrimSpace(k)] = strings.TrimSpace(v)
	}
	return nil
}

// buildTypedAuth converts at most one of --bearer/--basic/--auth-header into
// the typed AuthConfig (applied per request with ${VAR} expansion, so the
// secret can stay in the environment instead of the config file).
func buildTypedAuth(bearer, basic, authHeader string) (*mcp.AuthConfig, error) {
	set := 0
	for _, v := range []string{bearer, basic, authHeader} {
		if v != "" {
			set++
		}
	}
	if set > 1 {
		return nil, fmt.Errorf("%s", i18n.T("mcpcfg.add.auth_conflict"))
	}
	switch {
	case bearer != "":
		return &mcp.AuthConfig{Type: "bearer", Token: bearer}, nil
	case basic != "":
		user, pass, ok := strings.Cut(basic, ":")
		if !ok || user == "" {
			return nil, fmt.Errorf("%s", i18n.T("mcpcfg.add.bad_basic", basic))
		}
		return &mcp.AuthConfig{Type: "basic", Username: user, Password: pass}, nil
	case authHeader != "":
		k, v, ok := strings.Cut(authHeader, ":")
		if !ok || strings.TrimSpace(k) == "" || strings.TrimSpace(v) == "" {
			return nil, fmt.Errorf("%s", i18n.T("mcpcfg.add.bad_header", authHeader))
		}
		return &mcp.AuthConfig{Type: "header", Header: strings.TrimSpace(k), Token: strings.TrimSpace(v)}, nil
	}
	return nil, nil
}

func mcpList() error {
	file, err := loadMCPConfigFile()
	if err != nil {
		return err
	}
	if len(file.Servers) == 0 {
		fmt.Println(i18n.T("mcpcfg.list.empty"))
		return nil
	}
	for _, s := range file.Servers {
		state := "enabled"
		if !s.Enabled {
			state = "disabled"
		}
		target := s.Command
		if s.URL != "" {
			target = s.URL
		}
		if len(s.Args) > 0 {
			target += " " + strings.Join(s.Args, " ")
		}
		fmt.Printf("%-20s %-6s %-8s %s\n", s.Name, s.Transport, state, target)
	}
	return nil
}

func mcpGet(args []string) error {
	if len(args) < 1 {
		return fmt.Errorf("%s", i18n.T("mcpcfg.add.name_required"))
	}
	file, err := loadMCPConfigFile()
	if err != nil {
		return err
	}
	for _, s := range file.Servers {
		if s.Name == args[0] {
			out, merr := json.MarshalIndent(s, "", "  ")
			if merr != nil {
				return merr
			}
			fmt.Println(string(out))
			return nil
		}
	}
	return fmt.Errorf("%s", i18n.T("mcpcfg.not_found", args[0]))
}

func mcpRemove(args []string) error {
	if len(args) < 1 {
		return fmt.Errorf("%s", i18n.T("mcpcfg.add.name_required"))
	}
	data, err := readMCPConfigFile()
	if err != nil {
		return err
	}
	if len(data) == 0 {
		return fmt.Errorf("%s", i18n.T("mcpcfg.not_found", args[0]))
	}
	updated, removed, err := mcp.RemoveServer(data, args[0])
	if err != nil {
		return fmt.Errorf("%s: %w", i18n.T("mcpcfg.parse_failed", mcp.DefaultConfigPath()), err)
	}
	if !removed {
		return fmt.Errorf("%s", i18n.T("mcpcfg.not_found", args[0]))
	}
	if err := saveMCPConfigFile(updated); err != nil {
		return err
	}
	fmt.Println(i18n.T("mcpcfg.removed", args[0]))
	return nil
}

// readMCPConfigFile returns the config file as written; a missing file is
// empty.
func readMCPConfigFile() ([]byte, error) {
	path := mcp.DefaultConfigPath()
	data, err := os.ReadFile(path) //#nosec G304 -- fixed, user-owned config path
	if err != nil && !os.IsNotExist(err) {
		return nil, fmt.Errorf("%s: %w", i18n.T("mcpcfg.read_failed", path), err)
	}
	return data, nil
}

// loadMCPConfigFile parses the config file, warning about the entries that
// cannot be read.
func loadMCPConfigFile() (*mcp.ParsedConfig, error) {
	data, err := readMCPConfigFile()
	if err != nil || len(data) == 0 {
		return &mcp.ParsedConfig{}, err
	}
	parsed, err := mcp.ParseConfig(data)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", i18n.T("mcpcfg.parse_failed", mcp.DefaultConfigPath()), err)
	}
	for _, issue := range parsed.Issues {
		fmt.Fprintln(os.Stderr, i18n.T("mcp.config.issue_server", issue.Server, issue.Err))
	}
	return parsed, nil
}

// saveMCPConfigFile writes atomically, so a crash mid-write never truncates
// the user's MCP configuration.
func saveMCPConfigFile(data []byte) error {
	path := mcp.DefaultConfigPath()
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		return err
	}
	if !bytes.HasSuffix(data, []byte("\n")) {
		data = append(data, '\n')
	}
	return utils.AtomicWriteFile(path, data, 0o600)
}
