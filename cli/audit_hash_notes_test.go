/*
 * ChatCLI - Command Line Interface for LLM interaction
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */
package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/diillson/chatcli/pkg/auditchain"
)

func TestAuditHashNotes(t *testing.T) {
	if notes := auditHashNotes(AuditChainReport{}); len(notes) != 0 {
		t.Fatalf("an empty trail has nothing to say about hashes: %v", notes)
	}
	all := auditHashNotes(AuditChainReport{Chained: 3, SHA512: 3})
	if len(all) != 1 || !strings.Contains(all[0], "SHA-512") {
		t.Fatalf("all SHA-512: %v", all)
	}
	mixed := auditHashNotes(AuditChainReport{Chained: 5, SHA512: 2})
	if len(mixed) != 1 || !strings.Contains(mixed[0], "2") || !strings.Contains(mixed[0], "3") {
		t.Fatalf("mixed trail must give both counts: %v", mixed)
	}
	older := auditHashNotes(AuditChainReport{Chained: 5, SHA512: 2, Downgraded: 1})
	if len(older) != 2 {
		t.Fatalf("an older writer still appending must be called out: %v", older)
	}
}

// The verification report carries the hash counts of the chain.
func TestVerifyAuditChainReportsSHA512(t *testing.T) {
	path := filepath.Join(t.TempDir(), "audit.jsonl")
	w, err := auditchain.Open(path, auditchain.Options{Seal: func() bool { return false }})
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		if err := w.Append(map[string]int{"n": i}); err != nil {
			t.Fatal(err)
		}
	}
	_ = w.Close()
	rep, err := VerifyAuditChain(path)
	if err != nil || !rep.Intact() || rep.Chained != 2 || rep.SHA512 != 2 || rep.Downgraded != 0 {
		t.Fatalf("rep=%+v err=%v", rep, err)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatal(err)
	}
}
