package plugins

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/diillson/chatcli/pkg/textfold"
	"golang.org/x/net/html"
)

// SearchProvider identifies a backend. Only backends that don't require
// a third-party API key are supported — by design, to keep chatcli usable
// in corporate environments without credential provisioning friction.
type SearchProvider string

const (
	ProviderAuto       SearchProvider = "auto"
	ProviderSearXNG    SearchProvider = "searxng"
	ProviderDuckDuckGo SearchProvider = "duckduckgo"
	ProviderBrave      SearchProvider = "brave"
	ProviderMojeek     SearchProvider = "mojeek"
)

// KnownSearchProviders is the canonical list for the /websearch CLI
// command. Default order: DuckDuckGo first (zero config, always available),
// SearxNG as secondary (used when the user has an instance configured),
// then the independent-index scrapers Brave and Mojeek as deep fallbacks.
var KnownSearchProviders = []SearchProvider{
	ProviderDuckDuckGo, ProviderSearXNG, ProviderBrave, ProviderMojeek,
}

// BuiltinWebSearchPlugin provides web search with a pluggable backend chain.
//
// Default order (CHATCLI_WEBSEARCH_PROVIDER unset or "auto"):
//  1. DuckDuckGo HTML — zero-config default
//  2. SearxNG self-hosted (SEARXNG_URL) — used as fallback when configured
//  3. Brave Search HTML — independent index, zero config
//  4. Mojeek HTML — independent index, zero config
//
// Set CHATCLI_WEBSEARCH_PROVIDER to any provider name to move it to the
// front of the chain. On failure or empty results the chain falls through
// to the next backend.
type BuiltinWebSearchPlugin struct{}

func NewBuiltinWebSearchPlugin() *BuiltinWebSearchPlugin {
	return &BuiltinWebSearchPlugin{}
}

func (p *BuiltinWebSearchPlugin) Name() string        { return "@websearch" }
func (p *BuiltinWebSearchPlugin) Description() string { return "Searches the web and returns results" }
func (p *BuiltinWebSearchPlugin) Usage() string       { return "@websearch <query>" }
func (p *BuiltinWebSearchPlugin) Version() string     { return "2.3.0" }
func (p *BuiltinWebSearchPlugin) Path() string        { return "[builtin]" }

func (p *BuiltinWebSearchPlugin) Schema() string {
	schema := map[string]interface{}{
		"argsFormat": "JSON or positional",
		"subcommands": []map[string]interface{}{
			{
				"name":        "search",
				"description": "Searches the web and returns top results with titles, URLs, and snippets",
				"flags": []map[string]interface{}{
					{"name": "query", "type": "string", "description": "Search query", "required": true},
					{"name": "maxResults", "type": "integer", "description": "Maximum number of results", "default": "10"},
				},
				"examples": []string{
					`{"cmd":"search","args":{"query":"golang context best practices"}}`,
					`search --query "golang context best practices"`,
				},
			},
		},
	}
	data, _ := json.Marshal(schema)
	return string(data)
}

func (p *BuiltinWebSearchPlugin) Execute(ctx context.Context, args []string) (string, error) {
	return p.ExecuteWithStream(ctx, args, nil)
}

func (p *BuiltinWebSearchPlugin) ExecuteWithStream(ctx context.Context, args []string, onOutput func(string)) (string, error) {
	if len(args) == 0 {
		return "", fmt.Errorf("query required. Usage: @websearch search --query <query>")
	}

	query, maxResults := parseWebSearchArgs(args)
	if query == "" {
		return "", fmt.Errorf(`query required: {"cmd":"search","args":{"query":"<terms>","maxResults":10}} (q, term or text are accepted names)`)
	}

	// Operator blocklist: the query is checked before any backend sees it.
	if err := checkWebBlocklistQuery(p.Name(), query); err != nil {
		return "", err
	}

	results, provider, lastErr := runSearchChain(ctx, query, maxResults, onOutput)
	if len(results) == 0 {
		if lastErr != nil {
			return "", fmt.Errorf("all search backends failed; last error: %w", lastErr)
		}
		return "No results found.", nil
	}

	results, withheld, err := filterWebBlocklistResults(p.Name(), results)
	if err != nil {
		return "", err
	}
	note := ""
	if withheld > 0 {
		note = fmt.Sprintf("(%d result(s) withheld by the operator's web blocklist)\n", withheld)
	}
	if len(results) == 0 {
		return "No results found.\n" + note, nil
	}

	return formatSearchResults(query, provider, results, onOutput) + note, nil
}

// parseSearchArgs extracts the query and max-results from either a single
// JSON arg (native tool call, two shapes) or positional flags. Returns an
// empty query when nothing usable was supplied.
func parseWebSearchArgs(args []string) (string, int) {
	maxResults := 10

	// JSON-arg form first. A JSON payload without a usable query is an
	// empty query, never a search for the JSON text itself.
	if len(args) == 1 && strings.HasPrefix(strings.TrimSpace(args[0]), "{") {
		q, m, ok := parseSearchJSON(args[0])
		if ok {
			if m > 0 {
				maxResults = m
			}
			return q, maxResults
		}
	}

	// Positional fallback. A bare invocation has no query: the caller
	// reports the empty query instead of indexing an empty argv.
	if len(args) == 0 {
		return "", maxResults
	}
	subcmd := args[0]
	if subcmd == "search" && len(args) > 1 {
		// The flattened envelope: the same names the JSON form accepts
		// (q, term, max_results, limit, ...), not just --query/--maxResults.
		intKeys := map[string]bool{}
		for _, k := range searchLimitKeys {
			intKeys[k] = true
		}
		positional, inner := argvToInnerJSON(args[1:], nil, intKeys)
		var m map[string]interface{}
		_ = json.Unmarshal([]byte(inner), &m)
		query, limit := searchFields(m)
		if query == "" {
			query = positional
		}
		if limit > 0 {
			maxResults = limit
		}
		return query, maxResults
	}

	// Simple: @websearch golang context
	return strings.Join(args, " "), maxResults
}

// parseSearchJSON decodes the two accepted JSON shapes:
//
//	{"cmd":"search","args":{"query":"...","maxResults":N}}
//	{"query":"...","max_results":N}   // flat, from native tool calling
//
// ok is false when the payload isn't JSON at all (caller falls back to
// positional parsing).
func parseSearchJSON(raw string) (query string, maxResults int, ok bool) {
	var j map[string]interface{}
	if err := json.Unmarshal([]byte(raw), &j); err != nil {
		return "", 0, false
	}
	if _, isCmd := j["cmd"].(string); isCmd {
		// {"cmd":"search","args":{…}} — any other cmd is still a search:
		// the tool has one verb and models invent names for it.
		if a, isMap := j["args"].(map[string]interface{}); isMap {
			query, maxResults = searchFields(a)
		}
		if query == "" {
			// {"cmd":"search","query":"…"} — the fields beside cmd.
			query, maxResults = searchFields(j)
		}
		return query, maxResults, true
	}
	query, maxResults = searchFields(j)
	return query, maxResults, true
}

// searchQueryKeys are the names a model gives the query; the first present
// wins. searchLimitKeys likewise for the result count.
var (
	searchQueryKeys = []string{"query", "q", "search", "term", "text", "keywords"}
	searchLimitKeys = []string{"maxResults", "max_results", "limit", "n", "count", "num_results"}
)

// searchFields reads the query and the result limit from a JSON object
// under any of their accepted names.
func searchFields(m map[string]interface{}) (query string, maxResults int) {
	for _, k := range searchQueryKeys {
		if q, ok := m[k].(string); ok && strings.TrimSpace(q) != "" {
			query = strings.TrimSpace(q)
			break
		}
	}
	for _, k := range searchLimitKeys {
		if n, ok := m[k].(float64); ok && n > 0 {
			maxResults = int(n)
			break
		}
	}
	return query, maxResults
}

// runSearchChain tries each provider in order, returning the first
// non-empty result set plus the provider that produced it. lastErr holds
// the final error when every backend failed.
func runSearchChain(ctx context.Context, query string, maxResults int, onOutput func(string)) ([]searchResult, SearchProvider, error) {
	chain := SelectSearchChain()
	var lastErr error

	for i, p := range chain {
		if onOutput != nil {
			onOutput(fmt.Sprintf("Searching %s: %s...", p.name, query))
		}
		res, err := p.search(ctx, query, maxResults)
		if err == nil && len(res) > 0 {
			return res, p.name, nil
		}
		lastErr = err
		if onOutput != nil && i < len(chain)-1 {
			if err != nil {
				onOutput(fmt.Sprintf("%s failed (%v), falling back to %s...", p.name, err, chain[i+1].name))
			} else {
				onOutput(fmt.Sprintf("%s returned no results, falling back to %s...", p.name, chain[i+1].name))
			}
		}
	}
	return nil, "", lastErr
}

// formatSearchResults renders the result set for the agent and streams a
// one-line-per-hit preview through onOutput.
func formatSearchResults(query string, provider SearchProvider, results []searchResult, onOutput func(string)) string {
	var sb strings.Builder
	fmt.Fprintf(&sb, "Search results for: %q (via %s)\n\n", query, provider)
	for i, r := range results {
		fmt.Fprintf(&sb, "%d. %s\n", i+1, r.Title)
		fmt.Fprintf(&sb, "   URL: %s\n", r.URL)
		if r.Snippet != "" {
			fmt.Fprintf(&sb, "   %s\n", r.Snippet)
		}
		sb.WriteString("\n")

		if onOutput != nil {
			onOutput(fmt.Sprintf("%d. %s - %s", i+1, r.Title, r.URL))
		}
	}
	return sb.String()
}

type searchResult struct {
	Title   string
	URL     string
	Snippet string
}

// --- Provider chain selection ---

// providerEntry binds a provider name to its search function.
type providerEntry struct {
	name   SearchProvider
	search func(ctx context.Context, query string, maxN int) ([]searchResult, error)
}

// SelectSearchChain returns the ordered list of providers to try.
// An unset override → auto mode (DDG first → SearxNG if configured).
// An explicit override moves the named provider to the front and keeps the
// rest as fallbacks — so even a forced choice degrades gracefully.
func SelectSearchChain() []providerEntry {
	return selectSearchChainFromEnv(
		strings.ToLower(strings.TrimSpace(os.Getenv("CHATCLI_WEBSEARCH_PROVIDER"))),
		strings.TrimSpace(os.Getenv("SEARXNG_URL")),
	)
}

// SelectSearchChainNames returns just the provider names in chain order.
// Exposed for display layers (e.g. /websearch status) that shouldn't touch
// the internal provider-entry struct.
func SelectSearchChainNames() []SearchProvider {
	chain := SelectSearchChain()
	out := make([]SearchProvider, 0, len(chain))
	for _, p := range chain {
		out = append(out, p.name)
	}
	return out
}

// selectSearchChainFromEnv is the pure-logic core, unit-testable without
// touching process environment state.
func selectSearchChainFromEnv(override, searxngURL string) []providerEntry {
	var chain []providerEntry

	addSearxNG := func() {
		if searxngURL != "" {
			chain = append(chain, providerEntry{
				name: ProviderSearXNG,
				search: func(ctx context.Context, q string, m int) ([]searchResult, error) {
					return searchSearxNG(ctx, q, m, searxngURL)
				},
			})
		}
	}
	addDDG := func() {
		chain = append(chain, providerEntry{name: ProviderDuckDuckGo, search: searchDuckDuckGo})
	}
	addBrave := func() {
		chain = append(chain, providerEntry{name: ProviderBrave, search: searchBrave})
	}
	addMojeek := func() {
		chain = append(chain, providerEntry{name: ProviderMojeek, search: searchMojeek})
	}

	// An explicit override moves that provider to the front; the remaining
	// providers keep the default order behind it so a forced choice still
	// degrades gracefully.
	switch SearchProvider(override) {
	case ProviderSearXNG:
		addSearxNG()
		addDDG()
		addBrave()
		addMojeek()
	case ProviderBrave:
		addBrave()
		addDDG()
		addSearxNG()
		addMojeek()
	case ProviderMojeek:
		addMojeek()
		addDDG()
		addSearxNG()
		addBrave()
	default:
		// "", "auto", "duckduckgo", or anything unrecognized → default
		// order: DDG → SearxNG → Brave → Mojeek.
		addDDG()
		addSearxNG()
		addBrave()
		addMojeek()
	}
	return chain
}

// --- SearxNG self-hosted ---

// searxngResponse matches the JSON output of SearxNG's /search?format=json.
// The instance must have JSON enabled in settings.yml:
//
//	search:
//	  formats: [html, json]
type searxngResponse struct {
	Results []struct {
		Title   string `json:"title"`
		URL     string `json:"url"`
		Content string `json:"content"`
	} `json:"results"`
}

// searchBackendGet is the one way a search backend is called. The request
// carries the trusted-backend mark: a backend is a search-engine results
// page, which an operator blocklist forbids the model from opening, while
// chatcli itself has to reach it. The query was checked before this point
// and the results are filtered after it. Callers validate the address
// with validateWebTargetAddress first.
func searchBackendGet(ctx context.Context, safeURL string, headers map[string]string) (*http.Response, error) {
	return webGet(withTrustedBackend(ctx), safeURL, headers)
}

// searchSearxNG queries a self-hosted SearxNG instance using its JSON API.
// baseURL must point to the instance root (e.g. https://searx.internal.corp).
// The function trims trailing slashes so either form is accepted.
func searchSearxNG(ctx context.Context, query string, maxResults int, baseURL string) ([]searchResult, error) {
	reqCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()

	baseURL = strings.TrimRight(baseURL, "/")
	params := url.Values{}
	params.Set("q", query)
	params.Set("format", "json")

	endpoint := baseURL + "/search?" + params.Encode()

	// SSRF guard: the SearxNG base URL is operator-supplied; validate and
	// canonicalize it before it reaches the HTTP client.
	safeEndpoint, err := validateWebTargetAddress(endpoint)
	if err != nil {
		return nil, fmt.Errorf("refusing to query SearxNG endpoint: %w", err)
	}

	resp, err := searchBackendGet(reqCtx, safeEndpoint, map[string]string{
		"Accept": "application/json",
	})
	if err != nil {
		return nil, fmt.Errorf("SearxNG request failed: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, 4*1024*1024))
	if err != nil {
		return nil, fmt.Errorf("reading SearxNG response: %w", err)
	}

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("SearxNG returned %d: %s", resp.StatusCode, truncate(string(body), 200))
	}

	// If the instance hasn't enabled JSON, we'll get HTML back. Give a
	// specific, actionable error instead of a cryptic decode failure.
	ct := resp.Header.Get("Content-Type")
	if !strings.Contains(strings.ToLower(ct), "application/json") {
		return nil, fmt.Errorf("SearxNG did not return JSON (Content-Type=%q). Enable JSON in settings.yml: search.formats: [html, json]", ct)
	}

	var sxResp searxngResponse
	if err := json.Unmarshal(body, &sxResp); err != nil {
		return nil, fmt.Errorf("parsing SearxNG response: %w", err)
	}

	limit := maxResults
	if limit <= 0 || limit > len(sxResp.Results) {
		limit = len(sxResp.Results)
	}
	out := make([]searchResult, 0, limit)
	for i := 0; i < limit; i++ {
		r := sxResp.Results[i]
		out = append(out, searchResult{
			Title:   r.Title,
			URL:     r.URL,
			Snippet: r.Content,
		})
	}
	return out, nil
}

// --- DuckDuckGo HTML scraping (fallback) ---

// searchDuckDuckGo uses DuckDuckGo's HTML-only interface to get search results.
// No API key required. DDG occasionally serves anti-bot interstitials — this
// is why it's the fallback, not the default.
func searchDuckDuckGo(ctx context.Context, query string, maxResults int) ([]searchResult, error) {
	reqCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()

	searchURL := "https://html.duckduckgo.com/html/?q=" + url.QueryEscape(query)

	// SSRF guard (defense in depth — host is a fixed public endpoint).
	safeURL, err := validateWebTargetAddress(searchURL)
	if err != nil {
		return nil, fmt.Errorf("refusing to query DuckDuckGo: %w", err)
	}

	resp, err := searchBackendGet(reqCtx, safeURL, map[string]string{
		"Accept":          "text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8",
		"Accept-Language": "en-US,en;q=0.9",
	})
	if err != nil {
		return nil, fmt.Errorf("search request failed: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, 2*1024*1024))
	if err != nil {
		return nil, fmt.Errorf("reading response: %w", err)
	}

	return parseDDGResults(string(body), maxResults), nil
}

// parseDDGResults extracts search results from DuckDuckGo HTML response
// using a proper HTML parser for robustness against layout changes.
func parseDDGResults(htmlBody string, maxResults int) []searchResult {
	doc, err := html.Parse(strings.NewReader(htmlBody))
	if err != nil {
		return nil
	}

	var results []searchResult

	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if len(results) >= maxResults {
			return
		}

		if n.Type == html.ElementNode && n.Data == "div" && hasClass(n, "result__body") {
			r := extractResultFromBody(n)
			if r.Title != "" && r.URL != "" {
				results = append(results, r)
			}
			return
		}

		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}

	walk(doc)
	return results
}

// extractResultFromBody extracts title, URL, and snippet from a result__body div.
func extractResultFromBody(body *html.Node) searchResult {
	var r searchResult

	var extract func(*html.Node)
	extract = func(n *html.Node) {
		if n.Type == html.ElementNode && n.Data == "a" {
			if hasClass(n, "result__a") {
				r.URL = cleanDDGURL(getAttr(n, "href"))
				r.Title = textContent(n)
			} else if hasClass(n, "result__snippet") {
				r.Snippet = textContent(n)
			}
		}

		for c := n.FirstChild; c != nil; c = c.NextSibling {
			extract(c)
		}
	}

	extract(body)
	return r
}

// --- HTML helpers ---

func hasClass(n *html.Node, class string) bool {
	for _, attr := range n.Attr {
		if attr.Key == "class" {
			for _, c := range strings.Fields(attr.Val) {
				if c == class {
					return true
				}
			}
		}
	}
	return false
}

func getAttr(n *html.Node, key string) string {
	for _, attr := range n.Attr {
		if attr.Key == key {
			return attr.Val
		}
	}
	return ""
}

func textContent(n *html.Node) string {
	if n.Type == html.TextNode {
		return n.Data
	}
	var sb strings.Builder
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		sb.WriteString(textContent(c))
	}
	return strings.TrimSpace(sb.String())
}

// cleanDDGURL extracts the actual URL from DuckDuckGo's redirect URL.
func cleanDDGURL(rawURL string) string {
	if strings.Contains(rawURL, "uddg=") {
		if parts := strings.SplitN(rawURL, "uddg=", 2); len(parts) == 2 {
			decoded, err := url.QueryUnescape(parts[1])
			if err == nil {
				if idx := strings.Index(decoded, "&"); idx > 0 {
					decoded = decoded[:idx]
				}
				return decoded
			}
		}
	}
	return rawURL
}

// truncate returns the first n characters of a string.
func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return textfold.Cut(s, n) + "..."
}
