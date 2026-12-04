/*
 * ChatCLI - Command Line Interface for LLM interaction
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */
package auditchain

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A trail as the SHA-256 writer (chain_v 2) left it. The lines, and the
// SHA-512 line a current writer must append to them, were computed by an
// independent implementation of the chain; they are frozen here so that
// neither format can drift unnoticed.
const (
	frozenV2Trail = `{"chain_v":2,"event":"login","hash":"4854e385e9828a049ad625f18a4c385c926cf525e9fb0dfd545286de1ef62797","seq":1,"user":"alice"}
{"chain_v":2,"event":"prompt","hash":"a5fd323e56cb06472102fa4a803d695e420d789fa1fbef5e9d36d0129ce5a90a","prev_hash":"4854e385e9828a049ad625f18a4c385c926cf525e9fb0dfd545286de1ef62797","seq":2,"tokens":42}
{"chain_v":2,"event":"logout","hash":"ad585a1b7ff6e4c1e3d956d1921cdb282724c00d47f9b4c2405db23af159a66c","prev_hash":"a5fd323e56cb06472102fa4a803d695e420d789fa1fbef5e9d36d0129ce5a90a","seq":3,"user":"alice"}
`
	frozenV3Line = `{"chain_v":3,"event":"after-upgrade","hash":"ad3dc5ad3e436cc204ba437edea3e4d6d9b963342b5482a6757e048ea43033ceef6b8ffe081f5ac82fa6c13b9bfdf7bfb1775abd6502bca233938f6a3c532cb4","prev_hash":"ad585a1b7ff6e4c1e3d956d1921cdb282724c00d47f9b4c2405db23af159a66c","seq":4}`
	// What a writer older than chain_v 3 appends after that line.
	frozenV2AfterV3 = `{"chain_v":2,"event":"old-writer","hash":"76500b816a18f54009eae4218f859f282e3bae024bbe3856626823196dc5e72b","prev_hash":"ad3dc5ad3e436cc204ba437edea3e4d6d9b963342b5482a6757e048ea43033ceef6b8ffe081f5ac82fa6c13b9bfdf7bfb1775abd6502bca233938f6a3c532cb4","seq":5}`
)

func writeTrail(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "audit.jsonl")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

// An existing SHA-256 trail verifies untouched, and the first line a
// current writer appends moves the chain to SHA-512 without rewriting it.
func TestSHA256TrailStillVerifiesAndContinuesInSHA512(t *testing.T) {
	path := writeTrail(t, frozenV2Trail)
	rep, err := Verify(path, nil)
	if err != nil || !rep.Intact() || rep.Chained != 3 || rep.SHA512 != 0 || rep.Downgraded != 0 {
		t.Fatalf("frozen SHA-256 trail: %+v err=%v", rep, err)
	}

	w, err := Open(path, Options{Seal: never})
	if err != nil {
		t.Fatal(err)
	}
	if err := w.Append(map[string]string{"event": "after-upgrade"}); err != nil {
		t.Fatal(err)
	}
	_ = w.Close()
	raw, _ := os.ReadFile(path)
	if !strings.HasPrefix(string(raw), frozenV2Trail) {
		t.Fatal("the existing lines were rewritten")
	}
	if got := strings.TrimSpace(strings.TrimPrefix(string(raw), frozenV2Trail)); got != frozenV3Line {
		t.Fatalf("appended line differs from the frozen SHA-512 line:\n got %s\nwant %s", got, frozenV3Line)
	}
	rep, _ = Verify(path, nil)
	if !rep.Intact() || rep.Chained != 4 || rep.SHA512 != 1 || rep.Downgraded != 0 {
		t.Fatalf("mixed trail: %+v", rep)
	}

	// Tampering with a SHA-256 line of the mixed trail is still caught at
	// that line, and so is tampering with the SHA-512 one.
	for lineNo, change := range map[int][2]string{2: {`"tokens":42`, `"tokens":43`}, 4: {"after-upgrade", "after-upgradf"}} {
		tampered := writeTrail(t, strings.Replace(string(raw), change[0], change[1], 1))
		if rep, _ := Verify(tampered, nil); rep.Intact() || rep.BrokenAt != lineNo {
			t.Fatalf("tampering at line %d: %+v", lineNo, rep)
		}
	}
}

// A SHA-512 line relabelled as SHA-256 (or the reverse) does not verify:
// the version is part of what is hashed and selects the hash.
func TestChainVersionCannotBeRelabelled(t *testing.T) {
	full := frozenV2Trail + frozenV3Line + "\n"
	relabelled := writeTrail(t, strings.Replace(full, `{"chain_v":3,`, `{"chain_v":2,`, 1))
	if rep, _ := Verify(relabelled, nil); rep.Intact() || rep.BrokenAt != 4 {
		t.Fatalf("SHA-512 line relabelled as version 2: %+v", rep)
	}
	relabelled = writeTrail(t, strings.Replace(full, `{"chain_v":2,"event":"logout"`, `{"chain_v":3,"event":"logout"`, 1))
	if rep, _ := Verify(relabelled, nil); rep.Intact() || rep.BrokenAt != 3 {
		t.Fatalf("SHA-256 line relabelled as version 3: %+v", rep)
	}
}

// A writer older than chain_v 3 sharing the trail keeps the chain intact;
// its lines are counted so the operator knows one is still out there.
func TestOlderWriterAfterSHA512IsReportedNotBroken(t *testing.T) {
	path := writeTrail(t, frozenV2Trail+frozenV3Line+"\n"+frozenV2AfterV3+"\n")
	rep, err := Verify(path, nil)
	if err != nil || !rep.Intact() || rep.Chained != 5 || rep.SHA512 != 1 || rep.Downgraded != 1 {
		t.Fatalf("older writer after SHA-512: %+v err=%v", rep, err)
	}
	// And a current writer continues from the older writer's line.
	w, err := Open(path, Options{Seal: never})
	if err != nil {
		t.Fatal(err)
	}
	if err := w.Append(map[string]string{"event": "current-writer"}); err != nil {
		t.Fatal(err)
	}
	_ = w.Close()
	if rep, _ := Verify(path, nil); !rep.Intact() || rep.Chained != 6 || rep.SHA512 != 2 || rep.Downgraded != 1 {
		t.Fatalf("continued after an older writer: %+v", rep)
	}
}

// A chain version this build does not know is named, never guessed at.
func TestUnknownChainVersionIsNamed(t *testing.T) {
	for _, v := range []string{`9`, `"three"`} {
		path := writeTrail(t, frozenV2Trail+strings.Replace(frozenV3Line, `"chain_v":3`, `"chain_v":`+v, 1)+"\n")
		rep, _ := Verify(path, nil)
		if rep.Intact() || rep.BrokenAt != 4 || !strings.Contains(rep.Err, "unsupported chain version") {
			t.Fatalf("chain_v %s: %+v", v, rep)
		}
	}
}

// A new trail is SHA-512 from its first line.
func TestNewTrailIsSHA512(t *testing.T) {
	path := filepath.Join(t.TempDir(), "audit.jsonl")
	w, err := Open(path, Options{Seal: never})
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 3; i++ {
		if err := w.Append(sample{Kind: "llm", N: i}); err != nil {
			t.Fatal(err)
		}
	}
	_ = w.Close()
	rep, _ := Verify(path, nil)
	if !rep.Intact() || rep.Chained != 3 || rep.SHA512 != 3 {
		t.Fatalf("new trail: %+v", rep)
	}
	if _, last := Tail(path); len(last) != 128 {
		t.Fatalf("tail hash is %d hex characters, want 128 (SHA-512)", len(last))
	}
}
