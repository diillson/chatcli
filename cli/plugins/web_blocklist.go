/*
 * ChatCLI - Command Line Interface for LLM interaction
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */
package plugins

import (
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"regexp"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/dlclark/regexp2"
)

// Web blocklist: an operator-supplied rule file that keeps the web tools
// away from named sites and content.
//
// CHATCLI_WEB_BLOCKLIST points at a JSON file. While it is set:
//   - every URL a web tool is asked to reach (and every redirect hop and
//     headless-render sub-request) is checked against the URL rules;
//   - @websearch checks the query before any backend sees it and drops
//     results whose URL, title or snippet match a rule;
//   - @webfetch refuses a page whose title or extracted text matches a
//     content rule, so nothing of it reaches the model or the scratch dir.
//
// The policy fails closed: a rule file that is missing, unreadable or has
// a pattern that does not compile refuses all web access instead of
// silently running unfiltered. CHATCLI_WEB_BLOCKLIST_LOG names a JSONL file
// that receives one line per refused call with the rule that matched.
//
// The file format is the one published with the Humanity's Last Exam
// tool-evaluation settings, plus two optional fields for query leak
// protection (query_verbatim_texts, query_verbatim_min_words).
const (
	webBlocklistEnv    = "CHATCLI_WEB_BLOCKLIST"
	webBlocklistLogEnv = "CHATCLI_WEB_BLOCKLIST_LOG"

	// defaultVerbatimMinWords is the run of consecutive words a query may
	// not share with a protected text.
	defaultVerbatimMinWords = 10
	// verbatimFloorWords: a protected text shorter than this is too short
	// to tell a copy from a coincidence and is not enforced.
	verbatimFloorWords = 5
	// backtrackingMatchTimeout bounds one match of a pattern that needs the
	// backtracking engine. A match that runs out of time counts as a hit:
	// the policy fails closed.
	backtrackingMatchTimeout = 2 * time.Second
	// maxEmbeddedDecodes bounds percent-decoding passes when looking for a
	// blocked address wrapped inside a proxy or archive link.
	maxEmbeddedDecodes = 3
)

// webBlocklistFile is the on-disk shape.
type webBlocklistFile struct {
	// Domains: exact hostnames; each also covers all of its subdomains.
	Domains []string `json:"domains"`
	// URLPrefixes: URL prefixes compared without scheme and leading
	// "www.", ignoring case.
	URLPrefixes []string `json:"url_prefixes"`
	// SerpURLPatterns: regular expressions over the scheme-less URL that
	// identify raw search-engine result pages.
	SerpURLPatterns []string `json:"serp_url_patterns"`
	// URLPatterns: case-insensitive regular expressions applied to
	// queries, URLs, result titles and snippets, and fetched page text.
	URLPatterns []string `json:"url_patterns"`
	// PatternsCaseSensitive: same targets as URLPatterns, matched as-is.
	PatternsCaseSensitive []string `json:"patterns_case_sensitive"`
	// AnswerTitlePatterns: case-insensitive expressions applied only to
	// search-result titles (also with a trailing site name removed).
	AnswerTitlePatterns []string `json:"answer_title_patterns"`
	// AnswerTitleAllowHosts: hosts exempt from AnswerTitlePatterns only.
	AnswerTitleAllowHosts []string `json:"answer_title_allow_hosts"`
	// QueryVerbatimTexts: texts a search query may not quote at length
	// (for example a confidential question being researched).
	QueryVerbatimTexts []string `json:"query_verbatim_texts"`
	// QueryVerbatimMinWords: length of the shared run of words that makes
	// a query a quote. Defaults to defaultVerbatimMinWords.
	QueryVerbatimMinWords int `json:"query_verbatim_min_words"`
}

// webBlockRule is one compiled expression with the text it came from.
type webBlockRule struct {
	kind   string
	source string
	match  func(string) bool
}

// compileBlockPattern compiles one expression. The standard library
// engine (linear time) is used whenever it accepts the pattern; rule files
// written for Perl-style engines also use lookarounds, which only the
// backtracking engine understands.
func compileBlockPattern(pattern string, foldCase bool) (func(string) bool, error) {
	expr := pattern
	if foldCase {
		expr = "(?i)" + pattern
	}
	if re, err := regexp.Compile(expr); err == nil {
		return re.MatchString, nil
	}
	opts := regexp2.None
	if foldCase {
		opts = regexp2.IgnoreCase
	}
	re, err := regexp2.Compile(pattern, opts)
	if err != nil {
		return nil, err
	}
	re.MatchTimeout = backtrackingMatchTimeout
	return func(s string) bool {
		hit, err := re.MatchString(s)
		return hit || err != nil
	}, nil
}

// webBlockMatch names the rule that refused a call.
type webBlockMatch struct {
	Kind string
	Rule string
}

type webBlocklist struct {
	domains    map[string]struct{}
	prefixes   []string
	serp       []webBlockRule
	text       []webBlockRule
	titles     []webBlockRule
	titleAllow map[string]struct{}
	verbatim   []string
	minWords   int
}

var webBlocklistCache struct {
	mu   sync.Mutex
	path string
	list *webBlocklist
	err  error
}

// activeWebBlocklist returns the compiled blocklist, nil when none is
// configured, or an error when one is configured but unusable.
func activeWebBlocklist() (*webBlocklist, error) {
	path := strings.TrimSpace(os.Getenv(webBlocklistEnv))
	if path == "" {
		return nil, nil
	}
	c := &webBlocklistCache
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.path != path {
		c.path = path
		c.list, c.err = loadWebBlocklist(path)
	}
	if c.err != nil {
		return nil, fmt.Errorf("web access refused: the web blocklist (%s) cannot be used: %w", webBlocklistEnv, c.err)
	}
	return c.list, nil
}

func loadWebBlocklist(path string) (*webBlocklist, error) {
	raw, err := os.ReadFile(path) //#nosec G304 G703 -- operator-supplied policy file, read-only
	if err != nil {
		return nil, err
	}
	var file webBlocklistFile
	if err := json.Unmarshal(raw, &file); err != nil {
		return nil, fmt.Errorf("parsing %s: %w", path, err)
	}
	return compileWebBlocklist(file)
}

func compileWebBlocklist(file webBlocklistFile) (*webBlocklist, error) {
	b := &webBlocklist{
		domains:    hostSet(file.Domains),
		titleAllow: hostSet(file.AnswerTitleAllowHosts),
		minWords:   file.QueryVerbatimMinWords,
	}
	if b.minWords <= 0 {
		b.minWords = defaultVerbatimMinWords
	}
	for _, p := range file.URLPrefixes {
		if n := normalizeBlockURL(p); n != "" {
			b.prefixes = append(b.prefixes, n)
		}
	}
	for _, t := range file.QueryVerbatimTexts {
		if words := blockWords(t); len(words) >= verbatimFloorWords {
			b.verbatim = append(b.verbatim, " "+strings.Join(words, " ")+" ")
		}
	}
	var err error
	if b.serp, err = compileBlockRules("serp_url_patterns", file.SerpURLPatterns, true); err != nil {
		return nil, err
	}
	if b.text, err = compileBlockRules("url_patterns", file.URLPatterns, true); err != nil {
		return nil, err
	}
	sensitive, err := compileBlockRules("patterns_case_sensitive", file.PatternsCaseSensitive, false)
	if err != nil {
		return nil, err
	}
	b.text = append(b.text, sensitive...)
	if b.titles, err = compileBlockRules("answer_title_patterns", file.AnswerTitlePatterns, true); err != nil {
		return nil, err
	}
	return b, nil
}

func compileBlockRules(kind string, patterns []string, foldCase bool) ([]webBlockRule, error) {
	rules := make([]webBlockRule, 0, len(patterns))
	for _, p := range patterns {
		match, err := compileBlockPattern(p, foldCase)
		if err != nil {
			return nil, fmt.Errorf("%s pattern %q: %w", kind, p, err)
		}
		rules = append(rules, webBlockRule{kind: kind, source: p, match: match})
	}
	return rules, nil
}

func hostSet(hosts []string) map[string]struct{} {
	set := make(map[string]struct{}, len(hosts))
	for _, h := range hosts {
		if h = strings.Trim(strings.ToLower(strings.TrimSpace(h)), "."); h != "" {
			set[h] = struct{}{}
		}
	}
	return set
}

// hostInSet reports the entry that covers host: itself or a parent domain.
func hostInSet(set map[string]struct{}, host string) (string, bool) {
	host = strings.Trim(strings.ToLower(host), ".")
	for host != "" {
		if _, ok := set[host]; ok {
			return host, true
		}
		dot := strings.IndexByte(host, '.')
		if dot < 0 {
			break
		}
		host = host[dot+1:]
	}
	return "", false
}

// normalizeBlockURL lowercases a URL and drops its scheme and a leading
// "www.", the form URL prefixes and SERP patterns are written in.
func normalizeBlockURL(raw string) string {
	s := strings.ToLower(strings.TrimSpace(raw))
	if i := strings.Index(s, "://"); i >= 0 && i <= 8 {
		s = s[i+3:]
	}
	s = strings.TrimPrefix(s, "//")
	return strings.TrimPrefix(s, "www.")
}

// blockURLHost extracts the hostname of a normalized (scheme-less) URL.
func blockURLHost(normalized string) string {
	host := normalized
	if i := strings.IndexAny(host, "/?#"); i >= 0 {
		host = host[:i]
	}
	if i := strings.LastIndexByte(host, '@'); i >= 0 {
		host = host[i+1:]
	}
	if i := strings.LastIndexByte(host, ':'); i >= 0 && !strings.Contains(host, "]") {
		host = host[:i]
	}
	return host
}

// embeddedAddress finds host-like tokens, with an optional path, inside a
// longer string: the target wrapped in a proxy, cache or archive link.
var embeddedAddress = regexp.MustCompile(`(?i)(?:https?:/{1,2})?((?:[a-z0-9-]+\.)+[a-z]{2,})(/[^\s"'<>]*)?`)

// matchAddress applies the address rules (domain, prefix, SERP) to one
// normalized URL.
func (b *webBlocklist) matchAddress(normalized string) *webBlockMatch {
	if d, ok := hostInSet(b.domains, blockURLHost(normalized)); ok {
		return &webBlockMatch{Kind: "domains", Rule: d}
	}
	for _, p := range b.prefixes {
		if strings.HasPrefix(normalized, p) {
			return &webBlockMatch{Kind: "url_prefixes", Rule: p}
		}
	}
	for _, r := range b.serp {
		if r.match(normalized) {
			return &webBlockMatch{Kind: r.kind, Rule: r.source}
		}
	}
	return nil
}

// matchText applies the content rules to free text.
func (b *webBlocklist) matchText(s string) *webBlockMatch {
	if s == "" {
		return nil
	}
	for _, r := range b.text {
		if r.match(s) {
			return &webBlockMatch{Kind: r.kind, Rule: r.source}
		}
	}
	return nil
}

// matchURL checks a URL against every rule that applies to addresses,
// including a blocked address carried inside the path or query (after
// percent-decoding), as proxy and archive links do.
func (b *webBlocklist) matchURL(raw string) *webBlockMatch {
	if b == nil {
		return nil
	}
	normalized := normalizeBlockURL(raw)
	if m := b.matchAddress(normalized); m != nil {
		return m
	}
	if m := b.matchText(raw); m != nil {
		return m
	}
	rest := normalized
	if i := strings.IndexAny(rest, "/?#"); i >= 0 {
		rest = rest[i:]
	} else {
		rest = ""
	}
	for pass := 0; pass <= maxEmbeddedDecodes && rest != ""; pass++ {
		if pass > 0 {
			decoded, err := url.QueryUnescape(rest)
			if err != nil || decoded == rest {
				break
			}
			rest = decoded
			if m := b.matchText(rest); m != nil {
				return m
			}
		}
		for _, candidate := range embeddedAddress.FindAllString(rest, -1) {
			if m := b.matchAddress(normalizeBlockURL(candidate)); m != nil {
				m.Kind = "embedded " + m.Kind
				return m
			}
		}
	}
	return nil
}

var siteOperator = regexp.MustCompile(`(?i)\bsite:\s*([^\s"')]+)`)

// matchQuery checks a search query: content rules, a site: operator that
// names a blocked domain, and a long quote of a protected text.
func (b *webBlocklist) matchQuery(query string) *webBlockMatch {
	if b == nil {
		return nil
	}
	if m := b.matchText(query); m != nil {
		return m
	}
	for _, hit := range siteOperator.FindAllStringSubmatch(query, -1) {
		if d, ok := hostInSet(b.domains, blockURLHost(normalizeBlockURL(hit[1]))); ok {
			return &webBlockMatch{Kind: "site: domains", Rule: d}
		}
	}
	if b.quotesProtectedText(query) {
		return &webBlockMatch{Kind: "query_verbatim_texts", Rule: fmt.Sprintf("shared run of %d+ words", b.minWords)}
	}
	return nil
}

// blockWords splits text into lowercase words of letters and digits.
func blockWords(s string) []string {
	return strings.FieldsFunc(strings.ToLower(s), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	})
}

func (b *webBlocklist) quotesProtectedText(query string) bool {
	if len(b.verbatim) == 0 {
		return false
	}
	words := blockWords(query)
	for _, text := range b.verbatim {
		n := b.minWords
		if total := strings.Count(text, " ") - 1; total < n {
			n = total
		}
		for i := 0; i+n <= len(words); i++ {
			if strings.Contains(text, " "+strings.Join(words[i:i+n], " ")+" ") {
				return true
			}
		}
	}
	return false
}

// titleSiteSeparators are the separators sites put between a page title
// and their own name ("Title - Site", "Title | Site").
var titleSiteSeparators = []string{" - ", " | ", " — ", " – ", " · ", " :: "}

// titleVariants returns the title and the title without a trailing site
// name.
func titleVariants(title string) []string {
	title = strings.TrimSpace(title)
	out := []string{title}
	cut := -1
	for _, sep := range titleSiteSeparators {
		if i := strings.LastIndex(title, sep); i > cut {
			cut = i
		}
	}
	if cut > 0 {
		out = append(out, strings.TrimSpace(title[:cut]))
	}
	return out
}

// matchResult checks one search result: its address, its title and
// snippet against the content rules, and its title against the
// answer-title rules unless the host is exempt from those.
func (b *webBlocklist) matchResult(r searchResult) *webBlockMatch {
	if b == nil {
		return nil
	}
	if m := b.matchURL(r.URL); m != nil {
		return m
	}
	if m := b.matchText(r.Title); m != nil {
		return m
	}
	if m := b.matchText(r.Snippet); m != nil {
		return m
	}
	if _, exempt := hostInSet(b.titleAllow, blockURLHost(normalizeBlockURL(r.URL))); exempt {
		return nil
	}
	for _, variant := range titleVariants(r.Title) {
		for _, rule := range b.titles {
			if rule.match(variant) {
				return &webBlockMatch{Kind: rule.kind, Rule: rule.source}
			}
		}
	}
	return nil
}

var htmlTitleTag = regexp.MustCompile(`(?is)<title[^>]*>(.*?)</title>`)

// htmlTitle returns the text of the first <title> element, if any.
func htmlTitle(body string) string {
	// The title lives in the head; a bounded prefix keeps this cheap on
	// multi-megabyte bodies.
	if len(body) > 256*1024 {
		body = body[:256*1024]
	}
	if m := htmlTitleTag.FindStringSubmatch(body); m != nil {
		return strings.TrimSpace(stripHTMLTags(m[1]))
	}
	return ""
}

var webBlockLogMu sync.Mutex

// logWebBlock appends one audit line for a refused call. A logging
// failure never lets the call through: the refusal has already happened.
func logWebBlock(tool, target string, m *webBlockMatch) {
	path := strings.TrimSpace(os.Getenv(webBlocklistLogEnv))
	if path == "" || m == nil {
		return
	}
	if len(target) > 2000 {
		target = target[:2000]
	}
	line, err := json.Marshal(map[string]string{
		"time":   time.Now().UTC().Format(time.RFC3339),
		"tool":   tool,
		"target": strings.ToValidUTF8(target, "?"),
		"kind":   m.Kind,
		"rule":   m.Rule,
	})
	if err != nil {
		return
	}
	webBlockLogMu.Lock()
	defer webBlockLogMu.Unlock()
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600) //#nosec G304 G703 -- operator-supplied audit path
	if err != nil {
		return
	}
	defer f.Close()
	_, _ = f.Write(append(line, '\n'))
}

// errWebBlocked is what the model reads. It names the kind of rule, not
// the rule text, and tells the model the refusal is policy and final.
func errWebBlocked(what string, m *webBlockMatch) error {
	return fmt.Errorf("%s is blocked by the operator's web blocklist (%s). This is a policy decision, not a transient failure: do not retry it or look for another route to the same content; use a different source", what, m.Kind)
}

// checkWebBlocklistURL refuses a URL the blocklist covers. With no
// blocklist configured it is a no-op.
func checkWebBlocklistURL(tool, rawURL string) error {
	b, err := activeWebBlocklist()
	if err != nil {
		return err
	}
	if m := b.matchURL(rawURL); m != nil {
		logWebBlock(tool, rawURL, m)
		return errWebBlocked("this address", m)
	}
	return nil
}

// checkWebBlocklistQuery refuses a search query the blocklist covers.
func checkWebBlocklistQuery(tool, query string) error {
	b, err := activeWebBlocklist()
	if err != nil {
		return err
	}
	if m := b.matchQuery(query); m != nil {
		logWebBlock(tool, query, m)
		return errWebBlocked("this search query", m)
	}
	return nil
}

// checkWebBlocklistContent refuses a fetched page whose title or text
// matches a content rule.
func checkWebBlocklistContent(tool, rawURL, title, text string) error {
	b, err := activeWebBlocklist()
	if err != nil {
		return err
	}
	if b == nil {
		return nil
	}
	m := b.matchText(title)
	if m == nil {
		m = b.matchText(text)
	}
	if m != nil {
		logWebBlock(tool, rawURL, m)
		return errWebBlocked("the content of this page", m)
	}
	return nil
}

// filterWebBlocklistResults drops search results the blocklist covers and
// reports how many were withheld.
func filterWebBlocklistResults(tool string, results []searchResult) ([]searchResult, int, error) {
	b, err := activeWebBlocklist()
	if err != nil {
		return nil, 0, err
	}
	if b == nil {
		return results, 0, nil
	}
	kept := make([]searchResult, 0, len(results))
	for _, r := range results {
		if m := b.matchResult(r); m != nil {
			logWebBlock(tool, r.URL+" | "+r.Title, m)
			continue
		}
		kept = append(kept, r)
	}
	return kept, len(results) - len(kept), nil
}
