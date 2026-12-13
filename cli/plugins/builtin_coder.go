package plugins

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"sync"

	"github.com/diillson/chatcli/pkg/coder/engine"
)

// BuiltinCoderPlugin adapts the engine package to the Plugin interface,
// providing @coder functionality without requiring an external binary.
type BuiltinCoderPlugin struct {
	meta   engine.Metadata
	schema string
}

// NewBuiltinCoderPlugin creates a builtin @coder plugin backed by the engine package.
func NewBuiltinCoderPlugin() *BuiltinCoderPlugin {
	return &BuiltinCoderPlugin{
		meta:   engine.GetMetadata(),
		schema: engine.GetSchema(),
	}
}

func (p *BuiltinCoderPlugin) Name() string        { return p.meta.Name }
func (p *BuiltinCoderPlugin) Description() string { return p.meta.Description }
func (p *BuiltinCoderPlugin) Usage() string       { return p.meta.Usage }
func (p *BuiltinCoderPlugin) Version() string     { return p.meta.Version }
func (p *BuiltinCoderPlugin) Path() string        { return "[builtin]" }
func (p *BuiltinCoderPlugin) Schema() string      { return p.schema }

// Execute runs without streaming — collects all output and returns.
func (p *BuiltinCoderPlugin) Execute(ctx context.Context, args []string) (string, error) {
	return p.ExecuteWithStream(ctx, args, nil)
}

// ExecuteWithStream runs the engine and streams output line-by-line via onOutput.
func (p *BuiltinCoderPlugin) ExecuteWithStream(ctx context.Context, args []string, onOutput func(string)) (string, error) {
	if len(args) == 0 {
		return "", fmt.Errorf("subcommand required")
	}

	subcmd := args[0]
	var subArgs []string
	if len(args) > 1 {
		subArgs = args[1:]
	}
	if cmd, flags, ok := coderEnvelope(args); ok {
		subcmd, subArgs = cmd, flags
	}

	var fullOutput strings.Builder
	var mu sync.Mutex

	emit := func(line string, isError bool) {
		mu.Lock()
		defer mu.Unlock()
		if onOutput != nil {
			prefix := ""
			if isError {
				prefix = "ERR: "
			}
			onOutput(prefix + line)
		}
		fullOutput.WriteString(line)
		fullOutput.WriteString("\n")
	}

	outWriter := engine.NewStreamWriter(func(line string) {
		emit(line, false)
	})
	errWriter := engine.NewStreamWriter(func(line string) {
		emit(line, true)
	})

	eng := engine.NewEngine(outWriter, errWriter, "")
	err := eng.Execute(ctx, subcmd, subArgs)

	outWriter.Flush()
	errWriter.Flush()

	output := fullOutput.String()
	if err != nil {
		return output, fmt.Errorf("plugin execution failed: %w", err)
	}
	// Post-edit diagnostics: a successful mutation immediately reports any
	// language-server findings on the touched files (see coder_autodiag.go).
	// This is the single chokepoint every surface funnels through — agent
	// loop, squad workers, MCP/ACP tool passthrough and `chatcli tool`.
	output = appendAutoDiagnostics(subcmd, subArgs, output)
	return output, nil
}

// coderEnvelope reads the JSON form every other builtin takes,
// {"cmd":"exec","args":{"cmd":"ls"}}, into the subcommand and its flags.
// That is how @coder arrives when it is called as a tool by name: from a
// job or a bot that lists it in its tools, from MCP, from `chatcli tool`.
func coderEnvelope(args []string) (string, []string, bool) {
	if len(args) != 1 || !strings.HasPrefix(strings.TrimSpace(args[0]), "{") {
		return "", nil, false
	}
	var env struct {
		Cmd  string                 `json:"cmd"`
		Args map[string]interface{} `json:"args"`
	}
	if err := json.Unmarshal([]byte(args[0]), &env); err != nil || strings.TrimSpace(env.Cmd) == "" {
		return "", nil, false
	}
	names := make([]string, 0, len(env.Args))
	for name := range env.Args {
		names = append(names, name)
	}
	sort.Strings(names)
	flags := make([]string, 0, 2*len(names))
	for _, name := range names {
		flags = append(flags, "--"+name, coderFlagValue(env.Args[name]))
	}
	return strings.TrimSpace(env.Cmd), flags, true
}

// coderFlagValue writes one argument of the envelope as a flag value: text
// as it is, a whole number without an exponent, anything structured as JSON.
func coderFlagValue(v interface{}) string {
	switch x := v.(type) {
	case string:
		return x
	case bool:
		return strconv.FormatBool(x)
	case float64:
		if x == float64(int64(x)) {
			return strconv.FormatInt(int64(x), 10)
		}
		return strconv.FormatFloat(x, 'f', -1, 64)
	case nil:
		return ""
	}
	raw, err := json.Marshal(v)
	if err != nil {
		return fmt.Sprint(v)
	}
	return string(raw)
}
