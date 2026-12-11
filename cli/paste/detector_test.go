/*
 * ChatCLI - Paste Detection Tests
 * cli/paste/detector_test.go
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */
package paste

import (
	"errors"
	"strings"
	"testing"

	prompt "github.com/c-bata/go-prompt"
)

// mockParser is a mock ConsoleParser for testing.
type mockParser struct {
	reads   [][]byte
	readIdx int
}

func (m *mockParser) Setup() error                { return nil }
func (m *mockParser) TearDown() error             { return nil }
func (m *mockParser) GetWinSize() *prompt.WinSize { return &prompt.WinSize{Row: 24, Col: 80} }
func (m *mockParser) Read() ([]byte, error) {
	if m.readIdx >= len(m.reads) {
		// Block forever (shouldn't happen in tests)
		select {}
	}
	data := m.reads[m.readIdx]
	m.readIdx++
	return data, nil
}

func TestBracketedPasteParser_NoPaste(t *testing.T) {
	mock := &mockParser{reads: [][]byte{[]byte("hello")}}
	var gotPaste *Info

	parser := NewBracketedPasteParser(mock, func(info Info) {
		gotPaste = &info
	})
	parser.enabled = true

	data := parser.processData([]byte("hello"))

	if string(data) != "hello" {
		t.Errorf("expected 'hello', got %q", string(data))
	}
	if gotPaste != nil {
		t.Error("expected no paste detection")
	}
}

func TestBracketedPasteParser_CompletePasteInSingleRead(t *testing.T) {
	var gotPaste *Info

	parser := NewBracketedPasteParser(nil, func(info Info) {
		gotPaste = &info
	})
	parser.enabled = true

	// Simulate a complete paste: ESC[200~ content ESC[201~
	input := append([]byte{}, pasteStartSeq...)
	input = append(input, []byte("pasted text")...)
	input = append(input, pasteEndSeq...)

	data := parser.processData(input)

	if string(data) != "pasted text" {
		t.Errorf("expected 'pasted text', got %q", string(data))
	}
	if gotPaste == nil {
		t.Fatal("expected paste detection")
	}
	if gotPaste.CharCount != 11 {
		t.Errorf("expected 11 chars, got %d", gotPaste.CharCount)
	}
	if gotPaste.LineCount != 1 {
		t.Errorf("expected 1 line, got %d", gotPaste.LineCount)
	}
}

func TestBracketedPasteParser_MultiLinePaste(t *testing.T) {
	var gotPaste *Info

	parser := NewBracketedPasteParser(nil, func(info Info) {
		gotPaste = &info
	})
	parser.enabled = true

	content := "line1\nline2\nline3"
	input := append([]byte{}, pasteStartSeq...)
	input = append(input, []byte(content)...)
	input = append(input, pasteEndSeq...)

	data := parser.processData(input)

	// A multi-line paste never reaches the single-line editor as text.
	if gotPaste == nil {
		t.Fatal("expected paste detection")
	}
	if string(data) != gotPaste.Placeholder || gotPaste.Placeholder == "" {
		t.Errorf("expected the placeholder %q, got %q", gotPaste.Placeholder, string(data))
	}
	if gotPaste.Content != content {
		t.Errorf("expected content %q, got %q", content, gotPaste.Content)
	}
	if gotPaste.LineCount != 3 {
		t.Errorf("expected 3 lines, got %d", gotPaste.LineCount)
	}
}

func TestBracketedPasteParser_PasteAcrossMultipleReads(t *testing.T) {
	var gotPaste *Info

	parser := NewBracketedPasteParser(nil, func(info Info) {
		gotPaste = &info
	})
	parser.enabled = true

	// First read: start sequence + partial content
	data1 := parser.processData(append(append([]byte{}, pasteStartSeq...), []byte("part1")...))
	if data1 != nil {
		t.Errorf("expected nil during paste buffering, got %q", string(data1))
	}

	// Second read: more content
	data2 := parser.processData([]byte("part2"))
	if data2 != nil {
		t.Errorf("expected nil during paste buffering, got %q", string(data2))
	}

	// Third read: end of content + end sequence
	data3 := parser.processData(append([]byte("part3"), pasteEndSeq...))
	if string(data3) != "part1part2part3" {
		t.Errorf("expected 'part1part2part3', got %q", string(data3))
	}

	if gotPaste == nil {
		t.Fatal("expected paste detection")
	}
	if gotPaste.CharCount != 15 {
		t.Errorf("expected 15 chars, got %d", gotPaste.CharCount)
	}
}

func TestBracketedPasteParser_TextBeforeAndAfterPaste(t *testing.T) {
	var gotPaste *Info

	parser := NewBracketedPasteParser(nil, func(info Info) {
		gotPaste = &info
	})
	parser.enabled = true

	// Text before paste start + paste + text after paste end
	input := []byte("before")
	input = append(input, pasteStartSeq...)
	input = append(input, []byte("pasted")...)
	input = append(input, pasteEndSeq...)
	input = append(input, []byte("after")...)

	data := parser.processData(input)

	if string(data) != "beforepasted" {
		t.Errorf("expected 'beforepasted', got %q", string(data))
	}
	if gotPaste == nil {
		t.Fatal("expected paste detection")
	}
	if gotPaste.CharCount != 6 {
		t.Errorf("expected 6 chars, got %d", gotPaste.CharCount)
	}

	// "after" should be in pending
	parser.mu.Lock()
	pending := parser.pending
	parser.mu.Unlock()
	if string(pending) != "after" {
		t.Errorf("expected 'after' in pending, got %q", string(pending))
	}
}

func TestBracketedPasteParser_DisabledPassthrough(t *testing.T) {
	parser := NewBracketedPasteParser(nil, func(info Info) {
		t.Error("should not be called when disabled")
	})
	parser.enabled = false

	// Even with paste sequences, data should pass through unchanged
	input := append([]byte{}, pasteStartSeq...)
	input = append(input, []byte("content")...)
	input = append(input, pasteEndSeq...)

	mock := &mockParser{reads: [][]byte{input}}
	parser.inner = mock

	data, err := parser.Read()
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != string(input) {
		t.Errorf("expected passthrough when disabled, got different data")
	}
}

func TestDetectInLine_NoPaste(t *testing.T) {
	cleaned, info := DetectInLine("normal input\n")
	if cleaned != "normal input\n" {
		t.Errorf("expected unchanged input, got %q", cleaned)
	}
	if info != nil {
		t.Error("expected nil info for normal input")
	}
}

func TestDetectInLine_WithPaste(t *testing.T) {
	startStr := string(pasteStartSeq)
	endStr := string(pasteEndSeq)

	line := startStr + "pasted content" + endStr + "\n"
	cleaned, info := DetectInLine(line)

	if cleaned != "pasted content\n" {
		t.Errorf("expected 'pasted content\\n', got %q", cleaned)
	}
	if info == nil {
		t.Fatal("expected paste info")
	}
	if info.CharCount != 14 {
		t.Errorf("expected 14 chars, got %d", info.CharCount)
	}
}

func TestDetectInLine_MultiLine(t *testing.T) {
	startStr := string(pasteStartSeq)
	endStr := string(pasteEndSeq)

	line := startStr + "line1\nline2\nline3" + endStr + "\n"
	cleaned, info := DetectInLine(line)

	if info == nil {
		t.Fatal("expected paste info")
	}
	if info.LineCount != 4 { // "line1\nline2\nline3\n" = 4 lines
		t.Errorf("expected 4 lines, got %d", info.LineCount)
	}
	_ = cleaned
}

func TestBracketedPasteParser_EmptyPaste(t *testing.T) {
	var gotPaste *Info

	parser := NewBracketedPasteParser(nil, func(info Info) {
		gotPaste = &info
	})
	parser.enabled = true

	// Empty paste: ESC[200~ ESC[201~
	input := append(append([]byte{}, pasteStartSeq...), pasteEndSeq...)

	data := parser.processData(input)

	if len(data) != 0 {
		t.Errorf("expected empty data for empty paste, got %q", string(data))
	}
	if gotPaste == nil {
		t.Fatal("expected paste detection even for empty paste")
	}
	if gotPaste.CharCount != 0 {
		t.Errorf("expected 0 chars, got %d", gotPaste.CharCount)
	}
}

func TestBracketedPasteParser_UnicodeContent(t *testing.T) {
	var gotPaste *Info

	parser := NewBracketedPasteParser(nil, func(info Info) {
		gotPaste = &info
	})
	parser.enabled = true

	content := "olá mundo 🌍"
	input := append([]byte{}, pasteStartSeq...)
	input = append(input, []byte(content)...)
	input = append(input, pasteEndSeq...)

	data := parser.processData(input)

	if string(data) != content {
		t.Errorf("expected %q, got %q", content, string(data))
	}
	if gotPaste == nil {
		t.Fatal("expected paste detection")
	}
	// "olá mundo 🌍" = 11 runes (o, l, á, ' ', m, u, n, d, o, ' ', 🌍)
	if gotPaste.CharCount != 11 {
		t.Errorf("expected 11 chars (runes), got %d", gotPaste.CharCount)
	}
}

// scriptedParser replays reads and then reports "no data", like a
// non-blocking terminal read does.
type scriptedParser struct {
	mockParser
}

func (m *scriptedParser) Read() ([]byte, error) {
	if m.readIdx >= len(m.reads) {
		return []byte{}, errNoData
	}
	return m.mockParser.Read()
}

var errNoData = errors.New("no data")

// drain reads until the scripted input is exhausted and nothing is held.
func drain(t *testing.T, p *BracketedPasteParser) []string {
	t.Helper()
	var out []string
	for i := 0; i < 64; i++ {
		data, err := p.Read()
		if err != nil {
			return out
		}
		if len(data) > 0 {
			out = append(out, string(data))
		}
	}
	t.Fatal("parser never drained")
	return nil
}

func newScripted(reads ...string) (*BracketedPasteParser, *[]Info) {
	var pastes []Info
	inner := &scriptedParser{}
	for _, r := range reads {
		inner.reads = append(inner.reads, []byte(r))
	}
	p := NewBracketedPasteParser(inner, func(info Info) { pastes = append(pastes, info) })
	p.enabled = true
	return p, &pastes
}

// Terminals send every line break of a paste as CR (alone or as CRLF); the
// content handed to the application must use LF.
func TestBracketedPasteParser_CarriageReturnsBecomeNewlines(t *testing.T) {
	p, pastes := newScripted(string(pasteStartSeq) + "const f = () =>\r  1;\r\n\rend" + string(pasteEndSeq))
	out := drain(t, p)
	if len(*pastes) != 1 {
		t.Fatalf("expected 1 paste, got %d", len(*pastes))
	}
	got := (*pastes)[0]
	if want := "const f = () =>\n  1;\n\nend"; got.Content != want {
		t.Fatalf("content = %q, want %q", got.Content, want)
	}
	if got.LineCount != 4 {
		t.Errorf("LineCount = %d, want 4", got.LineCount)
	}
	if len(out) != 1 || out[0] != got.Placeholder {
		t.Errorf("the editor must only see the placeholder, got %q", out)
	}
}

// Every split point of the stream must yield the same paste: a marker cut in
// two by the read boundary used to leave the parser pasting forever.
func TestBracketedPasteParser_MarkersSplitAtEveryBoundary(t *testing.T) {
	content := "first line\rsecond \u00e7\u00e3o line"
	stream := "ab" + string(pasteStartSeq) + content + string(pasteEndSeq) + "\r"
	for cut := 1; cut < len(stream); cut++ {
		p, pastes := newScripted(stream[:cut], stream[cut:])
		out := drain(t, p)
		if len(*pastes) != 1 {
			t.Fatalf("cut %d: expected 1 paste, got %d (out=%q)", cut, len(*pastes), out)
		}
		got := (*pastes)[0]
		if want := normalizeNewlines(content); got.Content != want {
			t.Fatalf("cut %d: content = %q, want %q", cut, got.Content, want)
		}
		if joined := strings.Join(out, ""); joined != "ab"+got.Placeholder+"\r" {
			t.Fatalf("cut %d: editor saw %q", cut, joined)
		}
		// Enter after the paste is its own read, or go-prompt would insert
		// it as text instead of submitting.
		if out[len(out)-1] != "\r" {
			t.Fatalf("cut %d: Enter must be delivered alone, got %q", cut, out)
		}
	}
}

func TestBracketedPasteParser_TwoPastesInOneRead(t *testing.T) {
	p, pastes := newScripted(string(pasteStartSeq) + "one" + string(pasteEndSeq) + " and " + string(pasteStartSeq) + "two\rlines" + string(pasteEndSeq))
	out := strings.Join(drain(t, p), "")
	if len(*pastes) != 2 {
		t.Fatalf("expected 2 pastes, got %d", len(*pastes))
	}
	if strings.Contains(out, "\x1b") {
		t.Fatalf("a paste marker leaked into the editor: %q", out)
	}
	if got := ExpandPlaceholders(out, *pastes); got != "one and two\nlines" {
		t.Fatalf("expanded = %q", got)
	}
}

// The Windows console read blocks until the next key, so a lone ESC is
// never held there: it would only come out with the following keypress.
func TestBracketedPasteParser_WindowsDoesNotHoldEscape(t *testing.T) {
	p, _ := newScripted("ab\x1b", "x")
	p.minHeld = minHeldMarkerPrefix("windows")
	if data, _ := p.Read(); string(data) != "ab\x1b" {
		t.Fatalf("Escape was held back: %q", data)
	}
	if minHeldMarkerPrefix("linux") != 1 || minHeldMarkerPrefix("darwin") != 1 {
		t.Fatal("POSIX terminals hold any marker prefix")
	}
}

// Ordinary escape sequences and a lone ESC are not taken for a paste.
func TestBracketedPasteParser_KeysPassThrough(t *testing.T) {
	for _, key := range []string{"\x1b", "\x1b[A", "\x1b[2~", "\x1b[", "\x1b[20", "x\x1b[200"} {
		p, pastes := newScripted(key)
		if out := strings.Join(drain(t, p), ""); out != key {
			t.Errorf("key %q came out as %q", key, out)
		}
		if len(*pastes) != 0 {
			t.Errorf("key %q was taken for a paste", key)
		}
	}
}

func TestExpandPlaceholders(t *testing.T) {
	a := Info{Content: "AAA\nBBB", Placeholder: MakePlaceholder(7, 2)}
	b := Info{Content: "has " + MakePlaceholder(7, 2) + " inside", Placeholder: MakePlaceholder(200, 1)}
	c := Info{Content: "CCC\nDDD", Placeholder: MakePlaceholder(7, 2)}
	small := Info{Content: "tiny"}

	cases := []struct {
		name, line string
		pastes     []Info
		want       string
	}{
		{"none", "plain text", nil, "plain text"},
		{"single", "see " + a.Placeholder + " ok", []Info{a}, "see AAA\nBBB ok"},
		{"same placeholder twice keeps paste order", a.Placeholder + " | " + c.Placeholder, []Info{a, c}, "AAA\nBBB | CCC\nDDD"},
		{"second pasted before the first on the line", b.Placeholder + " then " + a.Placeholder, []Info{a, b}, b.Content + " then AAA\nBBB"},
		{"content is not searched for placeholders", b.Placeholder + " " + a.Placeholder, []Info{b, a}, b.Content + " AAA\nBBB"},
		{"deleted placeholder is skipped", "only " + c.Placeholder, []Info{b, c}, "only CCC\nDDD"},
		{"inline paste has no placeholder", "tiny", []Info{small}, "tiny"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := ExpandPlaceholders(tc.line, tc.pastes); got != tc.want {
				t.Fatalf("got %q, want %q", got, tc.want)
			}
		})
	}
}
