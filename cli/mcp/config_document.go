/*
 * ChatCLI - MCP config document
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 *
 * Reads and edits mcp_servers.json as people actually write it: with
 * comments, with the commas a commented-out entry leaves behind, and in any
 * of the container shapes MCP clients use. Two rules hold throughout:
 *
 *   - one unreadable entry never hides the others; it becomes a ConfigIssue;
 *   - an edit touches only the bytes of the entry it is about, so comments,
 *     commented-out servers and other tools' keys survive it.
 */
package mcp

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/diillson/chatcli/i18n"
)

// ConfigIssue is a problem found while reading the MCP config. Server is
// empty when the problem is in the file itself rather than in one entry.
type ConfigIssue struct {
	Server string
	Err    error
}

// ParsedConfig is the content of an MCP config file: the entries that could
// be read, in file order, and the problems of those that could not.
type ParsedConfig struct {
	Servers []ServerConfig
	Issues  []ConfigIssue
}

// ParseConfig reads an MCP config file. Servers may be listed under
// "mcpServers" (ChatCLI, Claude Code, Cursor, Devin, Gemini CLI, Cline,
// Windsurf), "servers" (VS Code) or "mcp" (opencode), or be the whole
// document, as a list of named entries or as an object keyed by name.
// It fails only when the document as a whole cannot be read.
func ParseConfig(data []byte) (*ParsedConfig, error) {
	doc, err := openConfigDocument(data)
	if err != nil {
		return nil, err
	}
	out := &ParsedConfig{}
	owner := make(map[string]int) // server name -> section that defined it
	for i, sec := range doc.sections {
		for n, e := range sec.entries {
			var cfg ServerConfig
			err := decodeServerEntry(e.key, doc.clean[e.start:e.end], sec.form, &cfg)
			name := cfg.Name
			if name == "" {
				name = e.name
			}
			if err == nil && strings.TrimSpace(name) == "" {
				err = fmt.Errorf("%s", i18n.T("mcp.config.entry_unnamed"))
			}
			if err != nil {
				if name == "" {
					name = fmt.Sprintf("#%d", n+1)
				}
				out.Issues = append(out.Issues, ConfigIssue{Server: name, Err: err})
				continue
			}
			// The first container to name a server wins over the others.
			if first, seen := owner[name]; seen && first != i {
				continue
			}
			owner[name] = i
			out.Servers = append(out.Servers, cfg)
		}
	}
	return out, nil
}

// UpsertServer returns data with cfg written as the entry of its name,
// replacing the existing entry or adding one in the form the file already
// uses. Everything else in the file is kept as is.
func UpsertServer(data []byte, cfg ServerConfig) (updated []byte, replaced bool, err error) {
	if len(bytes.TrimSpace(data)) == 0 {
		data = []byte("{}\n")
	}
	doc, err := openConfigDocument(data)
	if err != nil {
		return nil, false, err
	}
	var last *configEntry
	found := doc.find(cfg.Name)
	for i := len(found) - 1; i >= 0; i-- {
		e := found[i]
		if i > 0 { // a duplicate: keep one entry per name
			data = doc.cut(data, e)
			continue
		}
		text, err := entryText(cfg, e.form, lineIndent(data, e.keyStart))
		if err != nil {
			return nil, false, err
		}
		return splice(data, e.start, e.end, text), true, nil
	}

	if len(doc.sections) == 0 {
		text, err := entryText(cfg, listForm, "    ")
		if err != nil {
			return nil, false, err
		}
		block := "\n  \"mcpServers\": [\n    " + text + "\n  ]"
		if doc.rootHasKeys {
			block += ","
		} else {
			block += "\n"
		}
		return splice(data, doc.rootOpen+1, doc.rootOpen+1, block), false, nil
	}

	sec := doc.sections[0]
	if n := len(sec.entries); n > 0 {
		last = &sec.entries[n-1]
	}
	indent := lineIndent(data, sec.open) + "  "
	if last != nil {
		indent = lineIndent(data, last.keyStart)
	}
	text, err := entryText(cfg, sec.form, indent)
	if err != nil {
		return nil, false, err
	}
	if sec.form == mapForm {
		key, kerr := json.Marshal(cfg.Name)
		if kerr != nil {
			return nil, false, kerr
		}
		text = string(key) + ": " + text
	}
	if last != nil {
		return splice(data, last.end, last.end, ",\n"+indent+text), false, nil
	}
	closing := ""
	if !bytes.ContainsRune(data[sec.open:sec.close], '\n') {
		closing = "\n" + lineIndent(data, sec.open)
	}
	return splice(data, sec.open+1, sec.open+1, "\n"+indent+text+closing), false, nil
}

// RemoveServer returns data without the entry called name, and whether there
// was one. Everything else in the file is kept as is.
func RemoveServer(data []byte, name string) (updated []byte, removed bool, err error) {
	doc, err := openConfigDocument(data)
	if err != nil {
		return nil, false, err
	}
	found := doc.find(name)
	// Back to front, so the offsets of the entries still to cut hold.
	for i := len(found) - 1; i >= 0; i-- {
		data = doc.cut(data, found[i])
	}
	return data, len(found) > 0, nil
}

// configDocument locates the server entries of a config file. Offsets are
// valid in both the original bytes and clean, which have the same length.
type configDocument struct {
	clean       []byte // the document as strict JSON
	sections    []configSection
	rootOpen    int
	rootHasKeys bool
}

type configSection struct {
	form        entryForm
	open, close int // offsets of the container's brackets
	entries     []configEntry
}

type configEntry struct {
	key        string // the key of a name-keyed object, else empty
	name       string
	form       entryForm
	keyStart   int // where the entry begins, key included
	start, end int // the value
}

// serverContainers are the root keys servers may be listed under, in order
// of precedence.
var serverContainers = []string{"mcpServers", "mcp_servers", "servers", "mcp"}

func openConfigDocument(data []byte) (*configDocument, error) {
	doc := &configDocument{clean: strictJSON(data)}
	var probe json.RawMessage
	if err := json.Unmarshal(doc.clean, &probe); err != nil {
		return nil, syntaxError(data, err)
	}
	doc.rootOpen = skipSpace(doc.clean, 0)
	if doc.clean[doc.rootOpen] == '[' {
		return doc, doc.addSection(doc.rootOpen, false)
	}
	if doc.clean[doc.rootOpen] != '{' {
		return nil, fmt.Errorf("%s", i18n.T("mcp.config.bad_root"))
	}
	root, _, err := scanContainer(doc.clean, doc.rootOpen)
	if err != nil {
		return nil, err
	}
	doc.rootHasKeys = len(root) > 0

	known := false
	for _, key := range serverContainers {
		for _, member := range root {
			if member.key != key || string(doc.clean[member.start:member.end]) == "null" {
				continue
			}
			known = true
			start, mixed := member.start, key == "mcp"
			if mixed {
				// opencode nests the servers one level deeper in newer
				// versions: {"mcp": {"servers": {...}}}.
				start, mixed = nestedServers(doc.clean, start)
			}
			if err := doc.addSection(start, mixed); err != nil {
				return nil, fmt.Errorf("%s: %w", key, err)
			}
		}
	}
	if known {
		return doc, nil
	}
	// No container key: the document may be the name-keyed object itself.
	for _, member := range root {
		if looksLikeServer(doc.clean[member.start:member.end]) {
			return doc, doc.addSection(doc.rootOpen, true)
		}
	}
	return doc, nil
}

func nestedServers(clean []byte, start int) (int, bool) {
	if clean[start] == '{' {
		if members, _, err := scanContainer(clean, start); err == nil {
			for _, m := range members {
				if m.key == "servers" && !looksLikeServer(clean[m.start:m.end]) {
					return m.start, false
				}
			}
		}
	}
	return start, true
}

// addSection records the container at start. With mixed set the container
// also holds settings that are not servers, which are passed over.
func (d *configDocument) addSection(start int, mixed bool) error {
	sec := configSection{open: start}
	switch d.clean[start] {
	case '{':
		sec.form = mapForm
	case '[':
		sec.form = listForm
	default:
		return fmt.Errorf("%s", i18n.T("mcp.config.bad_container"))
	}
	members, closing, err := scanContainer(d.clean, start)
	if err != nil {
		return err
	}
	sec.close = closing
	for _, e := range members {
		value := d.clean[e.start:e.end]
		// A key starting with // or # is how strict JSON gets commented out.
		if strings.HasPrefix(e.key, "//") || strings.HasPrefix(e.key, "#") || e.key == "$schema" ||
			(mixed && !looksLikeServer(value)) {
			continue
		}
		e.form, e.name = sec.form, e.key
		if sec.form == listForm {
			var named struct {
				Name string `json:"name"`
			}
			_ = json.Unmarshal(value, &named)
			e.name = named.Name
		}
		sec.entries = append(sec.entries, e)
	}
	d.sections = append(d.sections, sec)
	return nil
}

func looksLikeServer(value []byte) bool {
	var raw rawEntry
	if json.Unmarshal(value, &raw) != nil {
		return false
	}
	for _, key := range []string{"command", "url", "httpUrl", "serverUrl"} {
		if _, ok := raw[key]; ok {
			return true
		}
	}
	return false
}

// find returns every entry called name, in file order.
func (d *configDocument) find(name string) []configEntry {
	var out []configEntry
	for _, sec := range d.sections {
		for _, e := range sec.entries {
			if e.name == name {
				out = append(out, e)
			}
		}
	}
	// Sections come in precedence order, which may not be file order.
	slices.SortFunc(out, func(a, b configEntry) int { return a.keyStart - b.keyStart })
	return out
}

// cut removes an entry with its separating comma and its line. data must
// match the document up to the end of the entry.
func (d *configDocument) cut(data []byte, e configEntry) []byte {
	from, to := e.keyStart, e.end
	if next := skipSpace(d.clean, to); next < len(d.clean) && d.clean[next] == ',' &&
		len(bytes.TrimSpace(data[to:next])) == 0 {
		to = next + 1
	} else if prev := skipSpaceBack(d.clean, from); prev >= 0 && d.clean[prev] == ',' && data[prev] == ',' {
		data = splice(data, prev, prev+1, "")
		from, to = from-1, to-1
	}
	for from > 0 && (data[from-1] == ' ' || data[from-1] == '\t') {
		from--
	}
	if from > 0 && data[from-1] == '\n' {
		from--
		if from > 0 && data[from-1] == '\r' {
			from--
		}
	}
	return splice(data, from, to, "")
}

// scanContainer lists the members of the object or array that starts at
// open, with their offsets, and returns the offset of its closing bracket.
func scanContainer(clean []byte, open int) ([]configEntry, int, error) {
	dec := json.NewDecoder(bytes.NewReader(clean[open:]))
	if _, err := dec.Token(); err != nil {
		return nil, 0, err
	}
	var out []configEntry
	for dec.More() {
		var e configEntry
		e.keyStart = skipSpace(clean, open+int(dec.InputOffset()))
		if clean[e.keyStart] == ',' {
			e.keyStart = skipSpace(clean, e.keyStart+1)
		}
		e.start = e.keyStart
		if clean[open] == '{' {
			token, err := dec.Token()
			if err != nil {
				return nil, 0, err
			}
			e.key, _ = token.(string)
			e.start = skipSpace(clean, skipSpace(clean, open+int(dec.InputOffset()))+1)
		}
		var value json.RawMessage
		if err := dec.Decode(&value); err != nil {
			return nil, 0, err
		}
		e.end = e.start + len(value)
		out = append(out, e)
	}
	if _, err := dec.Token(); err != nil {
		return nil, 0, err
	}
	return out, open + int(dec.InputOffset()) - 1, nil
}

// strictJSON blanks out of data everything strict JSON has no room for:
// a byte order mark, comments (//, /* */, #) and the surplus commas a
// commented-out entry leaves. It also restores the comma missing between an
// entry and the next. The result has the same length and line breaks, so an
// offset means the same place in both.
func strictJSON(data []byte) []byte {
	out := bytes.Clone(data)
	if bytes.HasPrefix(out, []byte("\xef\xbb\xbf")) {
		copy(out, "   ")
	}
	prev := -1 // last significant byte outside strings
	for i := 0; i < len(out); i++ {
		switch c := out[i]; {
		case c == ' ' || c == '\t' || c == '\n' || c == '\r':
			continue
		case c == '#', c == '/' && i+1 < len(out) && (out[i+1] == '/' || out[i+1] == '*'):
			i = blankComment(out, i) - 1
			continue
		case c == ',':
			if prev < 0 || out[prev] == ',' || out[prev] == '{' || out[prev] == '[' {
				out[i] = ' '
				continue
			}
		case (c == '}' || c == ']') && prev >= 0 && out[prev] == ',':
			out[prev] = ' '
		case c == '{' || c == '"':
			if prev >= 0 && out[prev] == '}' && prev+1 < i {
				out[prev+1] = ','
			}
			if c == '"' {
				i = stringEnd(out, i)
			}
		}
		prev = i
	}
	return out
}

// blankComment overwrites the comment at i with spaces, keeping its line
// breaks, and returns the offset after it.
func blankComment(b []byte, i int) int {
	end := len(b)
	if b[i] == '/' && b[i+1] == '*' {
		if n := bytes.Index(b[i+2:], []byte("*/")); n >= 0 {
			end = i + 2 + n + 2
		}
	} else if n := bytes.IndexByte(b[i:], '\n'); n >= 0 {
		end = i + n
	}
	for j := i; j < end; j++ {
		if b[j] != '\n' && b[j] != '\r' {
			b[j] = ' '
		}
	}
	return end
}

// stringEnd returns the offset of the quote closing the string at i, or the
// last offset when it is never closed.
func stringEnd(b []byte, i int) int {
	for j := i + 1; j < len(b); j++ {
		switch b[j] {
		case '\\':
			j++
		case '"':
			return j
		}
	}
	return len(b) - 1
}

// syntaxError adds the line and column to a JSON syntax error.
func syntaxError(data []byte, err error) error {
	var se *json.SyntaxError
	if !errors.As(err, &se) {
		return err
	}
	at := min(max(int(se.Offset)-1, 0), len(data))
	line := 1 + bytes.Count(data[:at], []byte("\n"))
	column := at - bytes.LastIndexByte(data[:at], '\n')
	return fmt.Errorf("%s: %w", i18n.T("mcp.config.syntax_at", line, column), err)
}

// entryText renders cfg as an entry of the given form. The name of a
// name-keyed entry is its key, so it is left out of the value.
func entryText(cfg ServerConfig, form entryForm, indent string) (string, error) {
	var value any = cfg
	if form == mapForm {
		data, err := json.Marshal(cfg)
		if err != nil {
			return "", err
		}
		var raw rawEntry
		if err := json.Unmarshal(data, &raw); err != nil {
			return "", err
		}
		delete(raw, "name")
		if cfg.Command == "" {
			delete(raw, "command")
		}
		value = raw
	}
	data, err := json.MarshalIndent(value, indent, "  ")
	return string(data), err
}

// lineIndent returns the whitespace that starts the line holding offset at.
func lineIndent(data []byte, at int) string {
	start := bytes.LastIndexByte(data[:at], '\n') + 1
	end := start
	for end < at && (data[end] == ' ' || data[end] == '\t') {
		end++
	}
	return string(data[start:end])
}

func splice(data []byte, from, to int, text string) []byte {
	out := make([]byte, 0, len(data)-(to-from)+len(text))
	out = append(out, data[:from]...)
	out = append(out, text...)
	return append(out, data[to:]...)
}

func skipSpace(b []byte, i int) int {
	for i < len(b) && (b[i] == ' ' || b[i] == '\t' || b[i] == '\n' || b[i] == '\r') {
		i++
	}
	return i
}

// skipSpaceBack returns the offset of the last byte before i that is not
// whitespace, or -1.
func skipSpaceBack(b []byte, i int) int {
	return len(bytes.TrimRight(b[:i], " \t\r\n")) - 1
}
