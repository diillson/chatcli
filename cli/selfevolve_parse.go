/*
 * ChatCLI - Command Line Interface for LLM interaction
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */
/*
 * selfevolve_parse.go — robust, YAML-free parser for SKILL_CANDIDATES blocks.
 *
 * The extraction LLM emits zero or more self-delimited [[skill]]...[[/skill]]
 * blocks. We scan for those delimiters directly rather than inferring YAML, so a
 * stray indent or quote can never corrupt a parse. Blocks are recognized
 * anywhere in the response (they are self-delimiting), which tolerates models
 * that reorder or relabel the section header.
 */
package cli

import (
	"regexp"
	"strings"
)

// skillSlugRe mirrors the @skill writer's slug constraint so candidates that
// could never be saved are dropped before any disk work.
var skillSlugRe = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,63}$`)

// placeholderSkillNames are literal names from the directive's own example. A
// model that echoes the template must not create a junk skill from it.
var placeholderSkillNames = map[string]bool{
	"kebab-case-slug": true,
	"name":            true,
}

const (
	skillBlockOpen  = "[[skill]]"
	skillBlockClose = "[[/skill]]"
)

// parseSkillCandidates extracts every well-formed skill block from the response.
func parseSkillCandidates(response string) []skillCandidate {
	var out []skillCandidate
	rest := response
	for {
		start := strings.Index(rest, skillBlockOpen)
		if start < 0 {
			break
		}
		rest = rest[start+len(skillBlockOpen):]

		block := rest
		end := strings.Index(rest, skillBlockClose)
		if end >= 0 {
			block = rest[:end]
			rest = rest[end+len(skillBlockClose):]
		} else {
			rest = ""
		}

		c := parseSkillBlock(block)
		if c.Name != "" && !placeholderSkillNames[c.Name] {
			out = append(out, c)
		}
		if end < 0 {
			break
		}
	}
	return out
}

// maxCandidateFiles bounds the bundled files one candidate may carry. The
// extraction pass runs in the background on every qualifying turn: a skill
// that needs more than a handful of files is authored in the open, with
// @skill, where the user sees it happen.
const maxCandidateFiles = 8

// skillFileOpenRe matches the line that opens a bundled file inside a skill
// block: [[file: scripts/check.sh]] (the colon is optional).
var skillFileOpenRe = regexp.MustCompile(`(?i)^\s*\[\[\s*file\s*[:=]?\s*([^\]]+?)\s*\]\]\s*$`)

// skillFileCloseRe matches the line that closes it.
var skillFileCloseRe = regexp.MustCompile(`(?i)^\s*\[\[\s*/\s*file\s*\]\]\s*$`)

// extractSkillFiles lifts the [[file: path]] ... [[/file]] sections out of a
// skill block and returns the block without them. File content is taken
// verbatim: indentation is meaning in a script and in YAML. A section the
// model never closed runs to the end of the block.
func extractSkillFiles(block string) (string, []skillCandidateFile) {
	var (
		rest    []string
		files   []skillCandidateFile
		current *skillCandidateFile
		lines   []string
	)
	flush := func() {
		if current == nil {
			return
		}
		current.Content = unfenceFileContent(lines)
		if current.Path != "" && strings.TrimSpace(current.Content) != "" && len(files) < maxCandidateFiles {
			files = append(files, *current)
		}
		current, lines = nil, nil
	}
	for _, ln := range strings.Split(block, "\n") {
		if m := skillFileOpenRe.FindStringSubmatch(ln); m != nil {
			flush()
			current = &skillCandidateFile{Path: strings.Trim(strings.TrimSpace(m[1]), "`\"'")}
			continue
		}
		if current != nil {
			if skillFileCloseRe.MatchString(ln) {
				flush()
				continue
			}
			lines = append(lines, ln)
			continue
		}
		rest = append(rest, ln)
	}
	flush()
	return strings.Join(rest, "\n"), files
}

// unfenceFileContent joins a file section's lines, dropping the blank lines
// around it and the single code fence a model wraps file content in out of
// habit. A trailing newline is restored: it is what a text file ends with.
func unfenceFileContent(lines []string) string {
	for len(lines) > 0 && strings.TrimSpace(lines[0]) == "" {
		lines = lines[1:]
	}
	for len(lines) > 0 && strings.TrimSpace(lines[len(lines)-1]) == "" {
		lines = lines[:len(lines)-1]
	}
	if len(lines) >= 2 && strings.HasPrefix(strings.TrimSpace(lines[0]), "```") &&
		strings.TrimSpace(lines[len(lines)-1]) == "```" {
		lines = lines[1 : len(lines)-1]
	}
	if len(lines) == 0 {
		return ""
	}
	return strings.Join(lines, "\n") + "\n"
}

// parseSkillBlock parses the key/value preamble (name/description/triggers) and
// captures everything after a "body:" marker verbatim as the skill content.
// Bundled files are lifted out first, so they never end up inside the body.
func parseSkillBlock(block string) skillCandidate {
	var c skillCandidate
	block, c.Files = extractSkillFiles(block)
	// "body:" captures verbatim markdown; "improvement:" captures free text
	// (evolve blocks). Whichever marker appears, subsequent lines flow into it.
	var captureLines []string
	capture := "" // "", "body", or "improvement"

	for _, ln := range strings.Split(block, "\n") {
		if capture != "" {
			captureLines = append(captureLines, ln)
			continue
		}
		t := strings.TrimSpace(ln)
		if t == "" {
			continue
		}
		lower := strings.ToLower(t)
		switch {
		case lower == "body:" || strings.HasPrefix(lower, "body:"):
			capture = "body"
			if v := strings.TrimSpace(t[len("body:"):]); v != "" && v != "|" && v != "|-" && v != ">" {
				captureLines = append(captureLines, v)
			}
		case lower == "improvement:" || strings.HasPrefix(lower, "improvement:"):
			capture = "improvement"
			if v := strings.TrimSpace(t[len("improvement:"):]); v != "" && v != "|" && v != "|-" && v != ">" {
				captureLines = append(captureLines, v)
			}
		case strings.HasPrefix(lower, "name:"):
			c.Name = normalizeSlug(t[len("name:"):])
		case strings.HasPrefix(lower, "action:"):
			c.Action = strings.ToLower(strings.TrimSpace(t[len("action:"):]))
		case strings.HasPrefix(lower, "description:"):
			c.Description = strings.TrimSpace(t[len("description:"):])
		case strings.HasPrefix(lower, "triggers:"):
			c.Triggers = splitTriggers(t[len("triggers:"):])
		}
	}

	captured := strings.Trim(strings.Join(captureLines, "\n"), "\n")
	if capture == "improvement" {
		c.Improvement = captured
	} else {
		c.Body = captured
	}
	return c
}

// normalizeSlug lowercases, trims, and strips surrounding quotes so a quoted or
// upper-cased name still validates against skillSlugRe.
func normalizeSlug(s string) string {
	s = strings.TrimSpace(s)
	s = strings.Trim(s, `"'`)
	return strings.ToLower(strings.TrimSpace(s))
}

// splitTriggers turns a comma-separated list into clean, de-duplicated keywords.
func splitTriggers(s string) []string {
	s = strings.TrimSpace(s)
	s = strings.Trim(s, `"'[]`)
	if s == "" {
		return nil
	}
	parts := strings.Split(s, ",")
	seen := make(map[string]bool, len(parts))
	out := make([]string, 0, len(parts))
	for _, raw := range parts {
		t := strings.TrimSpace(strings.Trim(raw, `"'`))
		if t == "" || seen[strings.ToLower(t)] {
			continue
		}
		seen[strings.ToLower(t)] = true
		out = append(out, t)
	}
	return out
}
