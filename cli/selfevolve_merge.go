/*
 * ChatCLI - Command Line Interface for LLM interaction
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */
/*
 * selfevolve_merge.go — the on-demand skill-body merge (the "pull" half).
 *
 * Per-turn the engine injects only a tiny skill index card (names + one-line
 * descriptions). The full body of a skill is never in the prompt. When — and
 * only when — an evolution is actually detected, this makes ONE targeted LLM
 * call that loads just that single skill's body and folds the improvement in.
 * Cost therefore scales with real evolutions, not with skill-count × turns,
 * mirroring memory's index/recall split.
 */
package cli

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/diillson/chatcli/models"
)

const (
	// selfEvolveMergeBodyCap is the largest skill body the merge call
	// takes. A body past it is NOT evolved: the merge returns the whole
	// improved body, so sending a cut body meant writing back a cut skill
	// — everything after the cap was lost the first time the skill
	// evolved. Refusing leaves the skill as it is.
	selfEvolveMergeBodyCap = 32_000
	// selfEvolveMergeTimeout caps the targeted merge call for a short body.
	selfEvolveMergeTimeout = 45 * time.Second
	// selfEvolveMergeTimeoutMax caps it for the longest body a merge takes.
	selfEvolveMergeTimeoutMax = 4 * time.Minute
)

// mergeTimeoutFor grows the merge deadline with the body the model has to
// write back: the reply is the whole skill, so a fixed deadline that suits a
// one-page skill cuts a long one off mid-answer, every time.
func mergeTimeoutFor(bodyChars int) time.Duration {
	d := selfEvolveMergeTimeout + time.Duration(bodyChars/200)*time.Second
	if d > selfEvolveMergeTimeoutMax {
		return selfEvolveMergeTimeoutMax
	}
	return d
}

const skillMergePrompt = `You are improving an existing ChatCLI skill named %q.

CURRENT SKILL BODY (markdown):
---
%s
---

IMPROVEMENT TO INTEGRATE (from a recent conversation):
%s

Return ONLY the full improved markdown body. PRESERVE the steps that still
apply, integrate the improvement, and keep it focused and well-ordered. Keep
every reference to a bundled file (scripts/..., templates/..., examples/...,
references/...) the current body makes. Do NOT
include YAML frontmatter, do NOT wrap the output in code fences, and do NOT add
any commentary before or after.`

// mergeSkillBody implements skillMerger via a single, targeted LLM call. It is
// passed to applySkillCandidates by the worker; tests substitute a stub.
func (cli *ChatCLI) mergeSkillBody(ctx context.Context, name, currentBody, improvement string) (string, error) {
	if len(currentBody) > selfEvolveMergeBodyCap {
		return "", fmt.Errorf("skill %q body is %d characters, past the %d a merge can rewrite whole; "+
			"move detail into references/ to evolve it", name, len(currentBody), selfEvolveMergeBodyCap)
	}
	client := cli.getClient()
	if client == nil {
		return "", fmt.Errorf("no LLM client available for skill merge")
	}

	prompt := fmt.Sprintf(skillMergePrompt, name, currentBody, strings.TrimSpace(improvement))

	ctx, cancel := context.WithTimeout(ctx, mergeTimeoutFor(len(currentBody)))
	defer cancel()

	history := []models.Message{{Role: "user", Content: prompt}}
	out, err := client.SendPrompt(ctx, prompt, history, 0)
	if err != nil {
		return "", err
	}
	return cleanMergedBody(out), nil
}

// cleanMergedBody strips an accidental code fence or YAML frontmatter the model
// may have added despite instructions, so only the markdown body is persisted.
func cleanMergedBody(s string) string {
	s = strings.TrimSpace(s)
	if strings.HasPrefix(s, "```") {
		if nl := strings.IndexByte(s, '\n'); nl >= 0 {
			s = s[nl+1:]
		}
		s = strings.TrimRight(s, "\n")
		s = strings.TrimSuffix(s, "```")
	}
	return strings.TrimSpace(skillFileBody(s))
}
