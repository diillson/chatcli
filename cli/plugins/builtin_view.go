/*
 * ChatCLI - Command Line Interface for LLM interaction
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */

/*
 * @view — bring a local image into the model's own eyes mid-task: a
 * screenshot the @browser just captured, a design mock, a diagram, a chart.
 * The image is loaded, gated through the session's vision pipeline (native
 * multimodal when the model supports it, describe-fallback otherwise) and
 * attached to the conversation at the next turn boundary, so the model SEES
 * it instead of guessing from file names.
 *
 * Same adapter seam as the other builtins: the cli package wires the vision
 * pipeline and the agent-loop staging; the plugin stays a thin dispatcher.
 */
package plugins

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync/atomic"
)

// ViewAdapter is the surface @view needs from the live session. The returned
// string is pre-rendered, model-facing text.
type ViewAdapter interface {
	// ViewImage loads path and routes it through the vision pipeline:
	// staged as a native image attachment, or described in text when the
	// model has no vision.
	ViewImage(ctx context.Context, path string) (string, error)
}

// ViewExporter is the optional half of a ViewAdapter behind "export": it
// writes a readable copy of a saved attachment, which is encrypted on disk,
// for a program that is not ChatCLI, and returns model-facing text naming it.
type ViewExporter interface {
	ExportAttachment(ctx context.Context, path string) (string, error)
}

type viewAdapterHolder struct{ a ViewAdapter }

var viewAdapterAtom atomic.Value // viewAdapterHolder

// SetViewAdapter wires the live adapter. Called from the top-level cli
// package at startup; pass nil to detach.
func SetViewAdapter(a ViewAdapter) {
	viewAdapterAtom.Store(viewAdapterHolder{a: a})
}

func currentViewAdapter() ViewAdapter {
	v := viewAdapterAtom.Load()
	if v == nil {
		return nil
	}
	h, _ := v.(viewAdapterHolder)
	return h.a
}

// BuiltinViewPlugin is the @view tool.
type BuiltinViewPlugin struct{}

// NewBuiltinViewPlugin returns a ready-to-register plugin.
func NewBuiltinViewPlugin() *BuiltinViewPlugin { return &BuiltinViewPlugin{} }

// Name returns "@view".
func (*BuiltinViewPlugin) Name() string { return "@view" }

// Description surfaces the tool in /plugin list and the agent tool catalog.
func (*BuiltinViewPlugin) Description() string {
	return "Look at a local image or PDF with your own eyes: screenshots (pairs with @browser screenshot), design mocks, diagrams, charts, UI states, PDF reports, contracts, invoices, scanned documents. The file is attached to the conversation — natively when the model reads images/PDFs, as a text description or the PDF's extracted text otherwise. Use it whenever what a file LOOKS like or SAYS matters; reading bytes with @coder read cannot show you a picture or a PDF page."
}

// Usage explains the canonical invocation forms.
func (*BuiltinViewPlugin) Usage() string {
	return `<tool_call name="@view" args='{"cmd":"view","args":{"file":"/tmp/chatcli-browser/screenshot-1.png"}}' />

Subcommands:
  view {file}     attach a local image (png, jpeg, gif, webp) or PDF to the conversation
  export {file}   write a readable copy of a saved attachment (encrypted on disk) to the session
                  scratch directory, for a shell command that needs the bytes; to look at it yourself use view, never OCR

The file lands on the NEXT turn: request it, then analyze what it shows.
PDFs up to 50 MB; scanned PDFs work on models that read PDFs natively.`
}

// Version returns the plugin contract version.
func (*BuiltinViewPlugin) Version() string { return "1.3.0" }

// Path identifies the plugin as builtin.
func (*BuiltinViewPlugin) Path() string { return "[builtin]" }

// Schema declares the machine-readable command surface.
func (*BuiltinViewPlugin) Schema() string {
	schema := map[string]interface{}{
		"name":        "@view",
		"description": "Attach a local image or PDF to the conversation through the vision/document pipeline.",
		"argsFormat":  "JSON envelope {cmd, args} (e.g. {\"cmd\":\"view\",\"args\":{\"file\":\"shot.png\"}}); a bare path also works.",
		"subcommands": []map[string]interface{}{
			{"name": "view", "description": "attach a local image (png, jpeg, gif, webp) or PDF", "flags": []map[string]interface{}{
				{"name": "file", "type": "string", "required": true, "description": "Path of the image or PDF to attach."},
			}, "examples": []string{`{"cmd":"view","args":{"file":"shot.png"}}`, `{"cmd":"view","args":{"file":"report.pdf"}}`}},
			{"name": "export", "description": "write a readable copy of a saved attachment (encrypted on disk) to the session scratch directory, for a shell command that needs the bytes; to look at an image use view", "flags": []map[string]interface{}{
				{"name": "file", "type": "string", "required": true, "description": "Path of the saved attachment."},
			}, "examples": []string{`{"cmd":"export","args":{"file":"<saved attachment path>"}}`}},
		},
	}
	b, _ := json.MarshalIndent(schema, "", "  ")
	return string(b)
}

// Execute dispatches a @view invocation.
func (p *BuiltinViewPlugin) Execute(ctx context.Context, args []string) (string, error) {
	return p.ExecuteWithStream(ctx, args, nil)
}

// ExecuteWithStream dispatches a @view invocation (no streaming).
func (p *BuiltinViewPlugin) ExecuteWithStream(ctx context.Context, args []string, _ func(string)) (string, error) {
	adapter := currentViewAdapter()
	if adapter == nil {
		return "", errors.New("@view: no vision adapter wired in this session")
	}
	path, err := parseViewInvocation(args)
	if err != nil {
		return "", err
	}
	run := adapter.ViewImage
	if isViewExport(args) {
		exporter, ok := adapter.(ViewExporter)
		if !ok {
			return "", errors.New("@view: export is not available in this session")
		}
		run = exporter.ExportAttachment
	}
	out, err := run(ctx, path)
	if err != nil {
		return "", fmt.Errorf("@view: %w", err)
	}
	return out, nil
}

// isViewExport reports whether the invocation names the export subcommand,
// in the JSON envelope or as the first argument.
func isViewExport(args []string) bool {
	payload := strings.TrimSpace(strings.Join(args, " "))
	if strings.HasPrefix(payload, "{") {
		var env struct {
			Cmd string `json:"cmd"`
		}
		return json.Unmarshal([]byte(payload), &env) == nil && strings.EqualFold(strings.TrimSpace(env.Cmd), "export")
	}
	return len(args) > 1 && strings.EqualFold(args[0], "export")
}

// parseViewInvocation accepts the JSON envelope, "view <path>" and a bare
// path — lenient like every other builtin.
func parseViewInvocation(args []string) (string, error) {
	if len(args) == 0 {
		return "", errors.New(`@view: empty args. Example: <tool_call name="@view" args='{"cmd":"view","args":{"file":"shot.png"}}' />`)
	}
	payload := strings.TrimSpace(strings.Join(args, " "))
	if strings.HasPrefix(payload, "{") {
		var raw map[string]json.RawMessage
		if err := json.Unmarshal([]byte(payload), &raw); err != nil {
			return "", fmt.Errorf(`@view: parse envelope: %w. Expected {"cmd":"view","args":{"file":"..."}}`, err)
		}
		inner := raw
		if ra, ok := raw["args"]; ok && len(ra) > 0 && strings.TrimSpace(string(ra)) != "null" {
			var nested map[string]json.RawMessage
			if err := json.Unmarshal(ra, &nested); err == nil {
				inner = nested
			}
		}
		for _, key := range []string{"file", "path", "image"} {
			if v, ok := inner[key]; ok {
				var s string
				if json.Unmarshal(v, &s) == nil && strings.TrimSpace(s) != "" {
					return strings.TrimSpace(s), nil
				}
			}
		}
		return "", errors.New(`@view: missing file. Example: {"cmd":"view","args":{"file":"shot.png"}}`)
	}
	rest := args
	if strings.EqualFold(args[0], "view") || isViewExport(args) {
		rest = args[1:]
	}
	// The agent loop flattens {"cmd":"view","args":{"file":X}} into argv
	// ["view","--file",X]; pull the value out of the --file/--path/--image
	// flag so it is not mistaken for a literal path like "--file X".
	for i := 0; i < len(rest); i++ {
		a := rest[i]
		for _, fl := range []string{"--file", "--path", "--image"} {
			if a == fl && i+1 < len(rest) {
				return strings.TrimSpace(rest[i+1]), nil
			}
			if v, ok := strings.CutPrefix(a, fl+"="); ok && strings.TrimSpace(v) != "" {
				return strings.TrimSpace(v), nil
			}
		}
	}
	if len(rest) == 0 || strings.TrimSpace(rest[0]) == "" || strings.HasPrefix(rest[0], "--") {
		return "", errors.New("@view: missing file path")
	}
	return strings.TrimSpace(strings.Join(rest, " ")), nil
}
