/*
 * ChatCLI - Paste Detection
 * cli/paste/detector.go
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */
package paste

import (
	"bytes"
	"fmt"
	"os"
	"runtime"
	"strings"
	"sync"

	prompt "github.com/c-bata/go-prompt"
)

var (
	pasteStartSeq = []byte{0x1b, '[', '2', '0', '0', '~'} // ESC[200~
	pasteEndSeq   = []byte{0x1b, '[', '2', '0', '1', '~'} // ESC[201~
	enableBP      = "\x1b[?2004h"
	disableBP     = "\x1b[?2004l"
)

// PasteDisplayThreshold is the maximum number of characters that will be
// rendered directly in the go-prompt input line. Pastes larger than this
// are replaced by a compact placeholder to avoid terminal corruption.
const PasteDisplayThreshold = 150

// PlaceholderPrefix is the sentinel used to identify paste placeholders
// in the go-prompt buffer so the executor can swap them for real content.
const PlaceholderPrefix = "\u00ab" // «
const PlaceholderSuffix = "\u00bb" // »

// MakePlaceholder builds the placeholder string shown in the prompt input
// line for large pastes (e.g., «1234 chars | 5 lines»).
func MakePlaceholder(charCount, lineCount int) string {
	if lineCount > 1 {
		return fmt.Sprintf("%s%d chars | %d lines%s", PlaceholderPrefix, charCount, lineCount, PlaceholderSuffix)
	}
	return fmt.Sprintf("%s%d chars%s", PlaceholderPrefix, charCount, PlaceholderSuffix)
}

// IsPlaceholder checks if a string contains a paste placeholder.
func IsPlaceholder(s string) bool {
	return strings.Contains(s, PlaceholderPrefix) && strings.Contains(s, PlaceholderSuffix)
}

// Info holds metadata about a detected paste operation.
type Info struct {
	Content     string
	CharCount   int
	LineCount   int
	Placeholder string // non-empty when a placeholder was injected into go-prompt
}

// BracketedPasteParser wraps a ConsoleParser to detect bracketed paste sequences.
// It implements go-prompt's ConsoleParser interface.
type BracketedPasteParser struct {
	inner   prompt.ConsoleParser
	onPaste func(Info)

	mu       sync.Mutex
	pasting  bool
	pasteBuf bytes.Buffer
	pending  []byte // data remaining after processing
	held     []byte // trailing bytes that may be the start of a paste marker
	minHeld  int    // shortest marker prefix worth holding back
	enabled  bool   // whether bracketed paste was actually enabled
}

// NewBracketedPasteParser creates a new parser that wraps an existing ConsoleParser.
// The onPaste callback is invoked when a paste operation is detected.
func NewBracketedPasteParser(inner prompt.ConsoleParser, onPaste func(Info)) *BracketedPasteParser {
	return &BracketedPasteParser{
		inner:   inner,
		onPaste: onPaste,
		minHeld: minHeldMarkerPrefix(runtime.GOOS),
	}
}

// Setup initializes the parser and enables bracketed paste mode.
func (p *BracketedPasteParser) Setup() error {
	if err := p.inner.Setup(); err != nil {
		return err
	}

	// Skip bracketed paste on old Windows terminals (cmd.exe, PowerShell without WT)
	if runtime.GOOS == "windows" && os.Getenv("WT_SESSION") == "" {
		p.enabled = false
		return nil
	}

	p.enabled = true
	_, _ = os.Stdout.WriteString(enableBP)
	return nil
}

// TearDown disables bracketed paste mode and cleans up.
func (p *BracketedPasteParser) TearDown() error {
	if p.enabled {
		_, _ = os.Stdout.WriteString(disableBP)
	}
	return p.inner.TearDown()
}

// GetWinSize returns the terminal window size.
func (p *BracketedPasteParser) GetWinSize() *prompt.WinSize {
	return p.inner.GetWinSize()
}

// Read reads bytes from the inner parser and processes bracketed paste sequences.
func (p *BracketedPasteParser) Read() ([]byte, error) {
	if !p.enabled {
		return p.inner.Read()
	}

	// Input that followed a paste in the same read is delivered on its own
	// (go-prompt only recognizes a key such as Enter when it is a whole
	// read), and goes through the detector again: it may hold another paste.
	p.mu.Lock()
	pending := p.pending
	p.pending = nil
	p.mu.Unlock()
	if len(pending) > 0 {
		return p.processData(pending), nil
	}

	data, err := p.inner.Read()
	if err != nil || len(data) == 0 {
		// Nothing more arrived: bytes held back as a possible marker prefix
		// were ordinary input after all.
		if held := p.takeHeld(); len(held) > 0 {
			return held, nil
		}
		return data, err
	}

	return p.processData(data), nil
}

// takeHeld hands over (and clears) the bytes held back as a possible start
// of a paste marker.
func (p *BracketedPasteParser) takeHeld() []byte {
	p.mu.Lock()
	defer p.mu.Unlock()
	held := p.held
	p.held = nil
	return held
}

// normalizeNewlines turns the line breaks of pasted text into "\n". A
// terminal sends each line break of a paste as a carriage return, the same
// byte the Enter key produces, so without this a pasted block reaches the
// model as one long line.
func normalizeNewlines(s string) string {
	if !strings.Contains(s, "\r") {
		return s
	}
	s = strings.ReplaceAll(s, "\r\n", "\n")
	return strings.ReplaceAll(s, "\r", "\n")
}

// minHeldMarkerPrefix is the shortest incomplete paste-start marker that is
// held back for the next read. Where a read with no input returns at once
// (POSIX non-blocking reads) a held ESC is released a poll later, so even a
// lone ESC can wait. The Windows console read blocks until the next key, and
// holding the Escape key there would swallow it until then.
func minHeldMarkerPrefix(goos string) int {
	if goos == "windows" {
		return 2
	}
	return 1
}

// markerPrefixLen returns how many trailing bytes of data are an incomplete
// paste-start marker, so they can wait for the next read.
func (p *BracketedPasteParser) markerPrefixLen(data []byte) int {
	for n := min(len(pasteStartSeq)-1, len(data)); n >= max(p.minHeld, 1); n-- {
		if bytes.HasSuffix(data, pasteStartSeq[:n]) {
			return n
		}
	}
	return 0
}

// finishPaste handles the end of a paste operation: notifies the callback,
// and returns either the content (small single-line pastes) or a placeholder
// (large or multi-line pastes).
func (p *BracketedPasteParser) finishPaste(content string) []byte {
	content = normalizeNewlines(content)
	charCount := len([]rune(content))
	lineCount := strings.Count(content, "\n") + 1

	// Large pastes use a placeholder to avoid terminal corruption, and so
	// does any multi-line paste: go-prompt edits a single line, and a line
	// break written into it would scramble the input line.
	usePlaceholder := charCount > PasteDisplayThreshold || lineCount > 1
	var placeholder string
	if usePlaceholder {
		placeholder = MakePlaceholder(charCount, lineCount)
	}

	if p.onPaste != nil {
		p.onPaste(Info{
			Content:     content,
			CharCount:   charCount,
			LineCount:   lineCount,
			Placeholder: placeholder,
		})
	}

	if usePlaceholder {
		return []byte(placeholder)
	}
	return []byte(content)
}

// processData handles bracketed paste detection in the raw byte stream.
// A marker may be split across two reads: the end marker is searched in the
// accumulated paste, and an incomplete start marker at the end of a read is
// held back until the next one.
func (p *BracketedPasteParser) processData(data []byte) []byte {
	p.mu.Lock()
	defer p.mu.Unlock()

	if len(p.held) > 0 {
		data = append(p.held, data...)
		p.held = nil
	}

	var out []byte
	if !p.pasting {
		startIdx := bytes.Index(data, pasteStartSeq)
		if startIdx < 0 {
			keep := p.markerPrefixLen(data)
			if keep > 0 {
				p.held = append([]byte(nil), data[len(data)-keep:]...)
			}
			return data[:len(data)-keep]
		}
		// Data before the start sequence is normal input
		out = append(out, data[:startIdx]...)
		p.pasting = true
		p.pasteBuf.Reset()
		data = data[startIdx+len(pasteStartSeq):]
	}

	// Inside a paste: buffer, then look for the end sequence where it can
	// newly appear, including across the boundary with the previous read.
	from := max(p.pasteBuf.Len()-(len(pasteEndSeq)-1), 0)
	p.pasteBuf.Write(data)
	buffered := p.pasteBuf.Bytes()
	idx := bytes.Index(buffered[from:], pasteEndSeq)
	if idx < 0 {
		// No end sequence yet: nothing of the paste is displayed
		if len(out) > 0 {
			return out
		}
		return nil
	}
	endIdx := from + idx
	content := string(buffered[:endIdx])
	// Remaining data after the end sequence goes to pending
	if after := buffered[endIdx+len(pasteEndSeq):]; len(after) > 0 {
		p.pending = append(p.pending, after...)
	}
	p.pasteBuf.Reset()
	p.pasting = false

	return append(out, p.finishPaste(content)...)
}

// ExpandPlaceholders swaps each paste placeholder left in line for the
// content it stands for. Pastes are matched in the order they happened, each
// to the first placeholder of its text still on the line, wherever the cursor
// was when it was pasted. A placeholder the user deleted is skipped, and
// pasted content is never searched for placeholders itself.
func ExpandPlaceholders(line string, pastes []Info) string {
	type segment struct {
		text     string
		expanded bool
	}
	segments := []segment{{text: line}}
	for _, info := range pastes {
		if info.Placeholder == "" {
			continue
		}
		for i, seg := range segments {
			if seg.expanded {
				continue
			}
			idx := strings.Index(seg.text, info.Placeholder)
			if idx < 0 {
				continue
			}
			split := []segment{
				{text: seg.text[:idx]},
				{text: info.Content, expanded: true},
				{text: seg.text[idx+len(info.Placeholder):]},
			}
			segments = append(segments[:i], append(split, segments[i+1:]...)...)
			break
		}
	}
	var b strings.Builder
	for _, seg := range segments {
		b.WriteString(seg.text)
	}
	return b.String()
}

// DetectInLine strips bracketed paste markers from a line read via bufio
// and returns paste info if markers were found.
// This is used for agent mode where we read directly from stdin instead of go-prompt.
func DetectInLine(line string) (string, *Info) {
	startStr := string(pasteStartSeq)
	endStr := string(pasteEndSeq)

	if !strings.Contains(line, startStr) {
		return line, nil
	}

	cleaned := strings.ReplaceAll(line, startStr, "")
	cleaned = strings.ReplaceAll(cleaned, endStr, "")

	trimmed := strings.TrimSpace(cleaned)
	charCount := len([]rune(trimmed))
	lineCount := strings.Count(cleaned, "\n") + 1

	return cleaned, &Info{
		Content:   trimmed,
		CharCount: charCount,
		LineCount: lineCount,
	}
}
