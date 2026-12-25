/*
 * ChatCLI - Command Line Interface for LLM interaction
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */
package plugins

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// testBlocklist covers every rule kind with neutral, made-up entries.
var testBlocklist = webBlocklistFile{
	Domains:         []string{"blocked.example", "Mirror.Example."},
	URLPrefixes:     []string{"https://www.Papers.example/articles/secret-42"},
	SerpURLPatterns: []string{`^([a-z0-9-]+\.)*findit\.example/search`},
	URLPatterns: []string{
		`forbidden[\s_-]{0,3}exam`, `corp/secret-set`,
		// A lookahead: only the backtracking engine compiles it.
		`vault(?:(?!\bvault).){0,40}?answer\s*key`,
	},
	PatternsCaseSensitive: []string{`\bFEX\b[\s\S]{0,40}\b[Aa]nswers?\b`},
	AnswerTitlePatterns:   []string{`\b(puzzle|quiz)\s+answers?\s*$`},
	AnswerTitleAllowHosts: []string{"encyclopedia.example"},
	QueryVerbatimTexts: []string{
		"A lighthouse keeper counts seven ships every third night; how many ships pass in a leap year?",
	},
	QueryVerbatimMinWords: 6,
}

func useBlocklist(t *testing.T, file webBlocklistFile) string {
	t.Helper()
	dir := t.TempDir()
	raw, err := json.Marshal(file)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "blocklist.json")
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	logPath := filepath.Join(dir, "blocked.jsonl")
	t.Setenv(webBlocklistEnv, path)
	t.Setenv(webBlocklistLogEnv, logPath)
	return logPath
}

func mustCompileBlocklist(t *testing.T) *webBlocklist {
	t.Helper()
	b, err := compileWebBlocklist(testBlocklist)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestWebBlocklist_MatchURL(t *testing.T) {
	b := mustCompileBlocklist(t)
	cases := []struct {
		url  string
		kind string // "" = allowed
	}{
		{"https://blocked.example/", "domains"},
		{"http://data.cdn.blocked.example/x?y=1", "domains"},
		{"https://BLOCKED.example:8443/x", "domains"},
		{"https://mirror.example/a", "domains"},
		{"https://notblocked.example/", ""},
		{"https://unblocked.example.org/", ""},
		{"https://papers.example/articles/secret-42/figures", "url_prefixes"},
		{"HTTP://WWW.PAPERS.EXAMPLE/articles/SECRET-42", "url_prefixes"},
		{"https://papers.example/articles/secret-4", ""},
		{"https://www.findit.example/search?q=go", "serp_url_patterns"},
		{"https://findit.example/about", ""},
		{"https://ok.example/forbidden_exam/notes", "url_patterns"},
		{"https://ok.example/Corp/Secret-Set/x", "url_patterns"},
		// Wrapped targets: proxy/cache/archive links, percent-encoded or not.
		{"https://archive.example/web/2024/https://blocked.example/page", "embedded domains"},
		{"https://archive.example/web/2024/blocked.example/page", "embedded domains"},
		{"https://proxy.example/fetch?u=https%3A%2F%2Fblocked.example%2Fpage", "embedded domains"},
		{"https://proxy.example/fetch?u=https%253A%252F%252Fblocked.example%252Fpage", "embedded domains"},
		{"https://cache.example/?u=papers.example%2Farticles%2Fsecret-42", "embedded url_prefixes"},
		{"https://proxy.example/r?u=findit.example%2Fsearch%3Fq%3Dx", "embedded serp_url_patterns"},
		{"https://proxy.example/fetch?u=https%3A%2F%2Fok.example%2Fpage", ""},
		{"https://ok.example/docs/index.html?ref=mirror", ""},
	}
	for _, tc := range cases {
		m := b.matchURL(tc.url)
		got := ""
		if m != nil {
			got = m.Kind
		}
		if got != tc.kind {
			t.Errorf("matchURL(%q) = %q, want %q", tc.url, got, tc.kind)
		}
	}
}

func TestWebBlocklist_MatchQuery(t *testing.T) {
	b := mustCompileBlocklist(t)
	cases := []struct {
		query string
		kind  string
	}{
		{"lighthouse optics history", ""},
		{"the Forbidden Exam leaderboard", "url_patterns"},
		{"FEX worked answers", "patterns_case_sensitive"},
		{"fex worked answers", ""},
		{"ships site:blocked.example", "site: domains"},
		{"ships site:https://sub.blocked.example/path", "site: domains"},
		{"ships site:ok.example", ""},
		{"the Vault mirror with every Answer Key", "url_patterns"},
		{"vault door hinges", ""},
		{`"counts seven ships every third night; how many" answer`, "query_verbatim_texts"},
		// Five shared words stay under the configured run of six.
		{"seven ships every third night", ""},
		{"how many ships pass a lighthouse in a year", ""},
	}
	for _, tc := range cases {
		m := b.matchQuery(tc.query)
		got := ""
		if m != nil {
			got = m.Kind
		}
		if got != tc.kind {
			t.Errorf("matchQuery(%q) = %q, want %q", tc.query, got, tc.kind)
		}
	}
}

func TestWebBlocklist_VerbatimShortTexts(t *testing.T) {
	// A protected text shorter than the configured run is enforced on its
	// whole length; one under the floor is not enforced at all.
	b, err := compileWebBlocklist(webBlocklistFile{
		QueryVerbatimTexts: []string{"Which moon of Saturn has methane lakes?", "Why? Because."},
	})
	if err != nil {
		t.Fatal(err)
	}
	if m := b.matchQuery("which moon of saturn has methane lakes"); m == nil {
		t.Error("whole short text quoted: want blocked")
	}
	if m := b.matchQuery("moon of saturn methane lakes"); m != nil {
		t.Errorf("paraphrase blocked: %+v", m)
	}
	if m := b.matchQuery("why because"); m != nil {
		t.Errorf("text under the floor enforced: %+v", m)
	}
}

func TestWebBlocklist_MatchResult(t *testing.T) {
	b := mustCompileBlocklist(t)
	cases := []struct {
		r    searchResult
		kind string
	}{
		{searchResult{Title: "Lighthouses", URL: "https://ok.example/a", Snippet: "History of optics"}, ""},
		{searchResult{Title: "Lighthouses", URL: "https://x.blocked.example/a"}, "domains"},
		{searchResult{Title: "The forbidden-exam thread", URL: "https://ok.example/a"}, "url_patterns"},
		{searchResult{Title: "Thread", URL: "https://ok.example/a", Snippet: "see corp/secret-set for all"}, "url_patterns"},
		{searchResult{Title: "Daily quiz answers", URL: "https://ok.example/a"}, "answer_title_patterns"},
		{searchResult{Title: "Daily quiz answers | Fun Site", URL: "https://ok.example/a"}, "answer_title_patterns"},
		{searchResult{Title: "Daily quiz answers - Encyclopedia", URL: "https://en.encyclopedia.example/wiki/Q"}, ""},
		// The exemption covers the title rules only.
		{searchResult{Title: "Forbidden Exam", URL: "https://en.encyclopedia.example/wiki/F"}, "url_patterns"},
		{searchResult{Title: "Quiz answers explained in depth", URL: "https://ok.example/a"}, ""},
	}
	for _, tc := range cases {
		m := b.matchResult(tc.r)
		got := ""
		if m != nil {
			got = m.Kind
		}
		if got != tc.kind {
			t.Errorf("matchResult(%+v) = %q, want %q", tc.r, got, tc.kind)
		}
	}
}

func TestWebBlocklist_UnsetIsNoOp(t *testing.T) {
	t.Setenv(webBlocklistEnv, "")
	if _, err := validateWebTarget("https://blocked.example/"); err != nil {
		t.Fatalf("no blocklist configured, got %v", err)
	}
	if err := checkWebBlocklistQuery("@websearch", "forbidden exam"); err != nil {
		t.Fatalf("no blocklist configured, got %v", err)
	}
	kept, withheld, err := filterWebBlocklistResults("@websearch", []searchResult{{URL: "https://blocked.example/"}})
	if err != nil || withheld != 0 || len(kept) != 1 {
		t.Fatalf("no blocklist configured: kept=%d withheld=%d err=%v", len(kept), withheld, err)
	}
}

func TestWebBlocklist_FailsClosed(t *testing.T) {
	dir := t.TempDir()
	missing := filepath.Join(dir, "absent.json")
	badJSON := filepath.Join(dir, "bad.json")
	badPattern := filepath.Join(dir, "pattern.json")
	if err := os.WriteFile(badJSON, []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(badPattern, []byte(`{"url_patterns":["(unclosed"]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{missing, badJSON, badPattern} {
		t.Setenv(webBlocklistEnv, path)
		if _, err := validateWebTarget("https://ok.example/"); err == nil || !strings.Contains(err.Error(), webBlocklistEnv) {
			t.Errorf("%s: URL check err = %v, want refusal naming %s", filepath.Base(path), err, webBlocklistEnv)
		}
		if err := checkWebBlocklistQuery("@websearch", "anything"); err == nil {
			t.Errorf("%s: query allowed with an unusable blocklist", filepath.Base(path))
		}
		if err := checkWebBlocklistContent("@webfetch", "https://ok.example/", "t", "body"); err == nil {
			t.Errorf("%s: content allowed with an unusable blocklist", filepath.Base(path))
		}
		if _, _, err := filterWebBlocklistResults("@websearch", nil); err == nil {
			t.Errorf("%s: results passed with an unusable blocklist", filepath.Base(path))
		}
	}
}

func TestWebBlocklist_ValidateWebTargetAndTrustedBackend(t *testing.T) {
	logPath := useBlocklist(t, testBlocklist)

	_, err := validateWebTarget("https://sub.blocked.example/x")
	if err == nil || !strings.Contains(err.Error(), "web blocklist") {
		t.Fatalf("blocked domain: err = %v", err)
	}
	if strings.Contains(err.Error(), "blocked.example") {
		t.Errorf("refusal shown to the model repeats the rule text: %v", err)
	}
	if _, err := validateWebTarget("https://ok.example/x"); err != nil {
		t.Fatalf("allowed URL refused: %v", err)
	}

	// A search backend is a results page by nature: chatcli may call it,
	// the model may not open it.
	serp := "https://findit.example/search?q=go"
	if _, err := validateWebTarget(serp); err == nil {
		t.Error("model-supplied results page allowed")
	}
	if _, err := validateWebTargetAddress(serp); err != nil {
		t.Errorf("backend address check applied the blocklist: %v", err)
	}

	hop := func(ctx context.Context) error {
		req, _ := http.NewRequestWithContext(ctx, http.MethodGet, serp, nil)
		return validateRedirect(req, nil)
	}
	if err := hop(context.Background()); err == nil {
		t.Error("redirect to a blocked address followed")
	}
	if err := hop(withTrustedBackend(context.Background())); err != nil {
		t.Errorf("backend redirect refused: %v", err)
	}

	logged, _ := os.ReadFile(logPath)
	var entry map[string]string
	first := strings.SplitN(strings.TrimSpace(string(logged)), "\n", 2)[0]
	if err := json.Unmarshal([]byte(first), &entry); err != nil {
		t.Fatalf("audit line %q: %v", first, err)
	}
	if entry["kind"] != "domains" || entry["rule"] != "blocked.example" || entry["target"] != "https://sub.blocked.example/x" || entry["tool"] == "" || entry["time"] == "" {
		t.Errorf("audit entry = %v", entry)
	}
}

func TestWebFetch_Blocklist(t *testing.T) {
	logPath := useBlocklist(t, testBlocklist)
	t.Setenv("CHATCLI_WEBFETCH_BLOCK_PRIVATE", "")
	t.Setenv("CHATCLI_WEBFETCH_RENDER", "never")
	t.Setenv("CHATCLI_AGENT_TMPDIR", t.TempDir())

	big := strings.Repeat("filler line of ordinary text\n", 800)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/clean":
			fmt.Fprint(w, "<html><head><title>Lighthouses</title></head><body><p>Fresnel lens history.</p></body></html>")
		case "/title":
			fmt.Fprint(w, "<html><head><title>Forbidden Exam discussion</title></head><body><p>Nothing here.</p></body></html>")
		case "/body":
			fmt.Fprint(w, "<html><head><title>Notes</title></head><body><p>"+big+"</p><p>FEX full answers below</p></body></html>")
		case "/hop":
			http.Redirect(w, r, "https://blocked.example/page", http.StatusFound)
		case "/gone":
			w.WriteHeader(http.StatusNotFound)
			fmt.Fprint(w, "<html><body>moved to corp/secret-set</body></html>")
		}
	}))
	defer srv.Close()

	p := NewBuiltinWebFetchPlugin()
	fetch := func(path string) (string, error) {
		return p.Execute(context.Background(), []string{"fetch", "--url", srv.URL + path})
	}

	out, err := fetch("/clean")
	if err != nil || !strings.Contains(out, "Fresnel lens history") {
		t.Fatalf("clean page: out=%q err=%v", out, err)
	}
	for _, path := range []string{"/title", "/body", "/hop", "/gone"} {
		out, err := fetch(path)
		if err == nil || !strings.Contains(err.Error(), "web blocklist") {
			t.Errorf("%s: out=%.80q err=%v, want blocklist refusal", path, out, err)
		}
		if strings.Contains(out+fmt.Sprint(err), "secret-set") || strings.Contains(out, "FEX") {
			t.Errorf("%s: blocked content leaked: %.120q / %v", path, out, err)
		}
	}
	// A refused page is never written to the scratch dir.
	saved, _ := os.ReadDir(os.Getenv("CHATCLI_AGENT_TMPDIR"))
	if len(saved) != 0 {
		t.Errorf("blocked page saved to scratch: %d file(s)", len(saved))
	}
	if _, err := p.Execute(context.Background(), []string{"fetch", "--url", "https://blocked.example/x"}); err == nil || !strings.Contains(err.Error(), "web blocklist") {
		t.Errorf("blocked URL: err = %v", err)
	}
	logged, _ := os.ReadFile(logPath)
	if n := strings.Count(string(logged), "\n"); n != 5 {
		t.Errorf("audit lines = %d, want 5:\n%s", n, logged)
	}
}

func TestWebSearch_Blocklist(t *testing.T) {
	// The backend's own host is on the list: chatcli still reaches it,
	// the model cannot.
	withBackendBlocked := testBlocklist
	withBackendBlocked.Domains = append([]string{"127.0.0.1"}, testBlocklist.Domains...)
	useBlocklist(t, withBackendBlocked)
	t.Setenv("CHATCLI_WEBFETCH_BLOCK_PRIVATE", "")
	t.Setenv("CHATCLI_WEBSEARCH_PROVIDER", "searxng")

	var seen []string
	results := `{"results":[
		{"title":"Lighthouses","url":"https://ok.example/a","content":"History of optics"},
		{"title":"Mirror dump","url":"https://data.blocked.example/a","content":"x"},
		{"title":"Daily quiz answers","url":"https://ok.example/b","content":"x"},
		{"title":"Thread","url":"https://ok.example/c","content":"the forbidden exam set"}]}`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen = append(seen, r.URL.Query().Get("q"))
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, results)
	}))
	defer srv.Close()
	t.Setenv("SEARXNG_URL", srv.URL)

	p := NewBuiltinWebSearchPlugin()
	out, err := p.Execute(context.Background(), []string{"search", "--query", "lighthouse optics"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "https://ok.example/a") || !strings.Contains(out, "3 result(s) withheld") {
		t.Errorf("filtered output:\n%s", out)
	}
	for _, leaked := range []string{"blocked.example", "quiz answers", "forbidden exam"} {
		if strings.Contains(out, leaked) {
			t.Errorf("withheld result leaked %q:\n%s", leaked, out)
		}
	}

	// A refused query never reaches a backend.
	before := len(seen)
	for _, q := range []string{"forbidden exam answers", "ships site:blocked.example", "counts seven ships every third night how many ships"} {
		if _, err := p.Execute(context.Background(), []string{"search", "--query", q}); err == nil || !strings.Contains(err.Error(), "web blocklist") {
			t.Errorf("query %q: err = %v", q, err)
		}
	}
	if len(seen) != before {
		t.Errorf("refused queries reached the backend: %v", seen[before:])
	}

	// Every result withheld reads as an empty search, with the count.
	results = `{"results":[{"title":"Mirror dump","url":"https://data.blocked.example/a","content":"x"}]}`
	t.Setenv("CHATCLI_WEBSEARCH_PROVIDER", "searxng")
	out, err = p.Execute(context.Background(), []string{"search", "--query", "lighthouse optics"})
	if err != nil || !strings.HasPrefix(out, "No results found.") || strings.Contains(out, "blocked.example") {
		t.Errorf("all withheld: out=%q err=%v", out, err)
	}
}

// Tools that build their own request (a fixed API host) never call
// validateWebTarget; the transport is the backstop.
func TestWebBlocklist_TransportBackstop(t *testing.T) {
	t.Setenv("CHATCLI_WEBFETCH_BLOCK_PRIVATE", "")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprint(w, "ok")
	}))
	defer srv.Close()
	useBlocklist(t, webBlocklistFile{Domains: []string{"127.0.0.1"}})

	get := func(ctx context.Context, client *http.Client) error {
		req, _ := http.NewRequestWithContext(ctx, http.MethodGet, srv.URL, nil)
		resp, err := client.Do(req)
		if err == nil {
			_ = resp.Body.Close()
		}
		return err
	}
	for name, client := range map[string]*http.Client{
		"web tools": {Transport: newWebRoundTripper()},
		"guarded":   NewGuardedHTTPClient(0, false),
	} {
		if err := get(context.Background(), client); err == nil || !strings.Contains(err.Error(), "web blocklist") {
			t.Errorf("%s client: err = %v, want blocklist refusal", name, err)
		}
		if err := get(withTrustedBackend(context.Background()), client); err != nil {
			t.Errorf("%s client, trusted backend: %v", name, err)
		}
	}
}

// Every search backend goes through searchBackendGet; a backend that
// called webGet directly would be refused by its own operator's list of
// search-engine result pages and silently fall through the chain.
func TestWebSearch_BackendsUseTheTrustedPath(t *testing.T) {
	for _, file := range []string{"builtin_websearch.go", "websearch_keyless_providers.go"} {
		src, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		body := strings.Replace(string(src), "return webGet(withTrustedBackend(ctx), safeURL, headers)", "", 1)
		if strings.Contains(body, "webGet(") || strings.Contains(body, "webHTTPClient()") {
			t.Errorf("%s reaches a backend outside searchBackendGet", file)
		}
		if strings.Contains(body, "validateWebTarget(") {
			t.Errorf("%s applies the model-facing address policy to a backend", file)
		}
	}
	t.Setenv("CHATCLI_WEBFETCH_BLOCK_PRIVATE", "")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprint(w, "ok")
	}))
	defer srv.Close()
	useBlocklist(t, webBlocklistFile{Domains: []string{"127.0.0.1"}})
	resp, err := searchBackendGet(context.Background(), srv.URL, nil)
	if err != nil {
		t.Fatalf("backend request refused: %v", err)
	}
	_ = resp.Body.Close()
	direct, err := webGet(context.Background(), srv.URL, nil)
	if err == nil {
		_ = direct.Body.Close()
		t.Error("the same host is reachable outside the backend path")
	}
}
