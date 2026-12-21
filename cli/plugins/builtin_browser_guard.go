/*
 * ChatCLI - Command Line Interface for LLM interaction
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */

package plugins

import (
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/diillson/chatcli/pkg/coder/engine"
	"github.com/diillson/chatcli/utils"
)

// browserNavigationAllowed is the policy for every document the @browser
// session loads: the URL given to open or show, each redirect hop, each
// frame and link the page follows, and a tab switched to. http, https and
// about:blank pass, and so does a file: URL whose file the read sandbox
// would let any other tool read (browserLocalFileAllowed). data:,
// javascript: and the browser's own chrome: pages are refused. An http(s)
// target goes through the shared SSRF guard, so the cloud metadata and
// link-local addresses are refused even when a hostname resolves to them.
func browserNavigationAllowed(raw string) error {
	u := strings.TrimSpace(raw)
	if strings.EqualFold(u, "about:blank") {
		return nil
	}
	parsed, err := url.Parse(u)
	if err != nil {
		return fmt.Errorf("invalid URL: %w", err)
	}
	switch strings.ToLower(parsed.Scheme) {
	case "http", "https":
	case "file":
		return browserLocalFileAllowed(parsed)
	default:
		return fmt.Errorf("scheme %q is not allowed: @browser opens only http, https, about:blank and local files inside the workspace (file:)", parsed.Scheme)
	}
	return webHostTargetAllowed(u, parsed)
}

// browserLocalFileAllowed is the policy for a file: document. The page the
// model just wrote is the common case: it wants to open the HTML and look at
// it, and without this it had to start a web server first.
//
// What opens is exactly what the read tools already hand the model: a
// regular file inside the workspace or the session scratch directory, never
// a sensitive system path (engine.ValidateReadPath, symlinks resolved). The
// browser therefore reads nothing the model could not read with @coder. A
// URL naming another host is refused, because on some systems that is a
// network share rather than a local file.
func browserLocalFileAllowed(parsed *url.URL) error {
	path, err := browserFileURLPath(parsed)
	if err != nil {
		return err
	}
	if err := engine.ValidateReadPath(path); err != nil {
		return fmt.Errorf("local file not allowed: %w", err)
	}
	info, err := os.Stat(path)
	if err != nil {
		return fmt.Errorf("local file %q cannot be opened: %w", path, err)
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("local path %q is not a regular file: open the page file itself", path)
	}
	return nil
}

// browserFileURLPath returns the local path a file: URL names.
func browserFileURLPath(parsed *url.URL) (string, error) {
	if parsed.Opaque != "" {
		return "", errors.New("a file: URL needs an absolute path, as in file:///path/to/page.html")
	}
	if host := parsed.Hostname(); host != "" && !strings.EqualFold(host, "localhost") {
		return "", fmt.Errorf("file: URL names the host %q: only files on this machine open", host)
	}
	p := parsed.Path
	if p == "" || p == "/" {
		return "", errors.New("a file: URL needs an absolute path, as in file:///path/to/page.html")
	}
	// file:///C:/dir/page.html carries the drive after a leading slash.
	if len(p) >= 3 && p[0] == '/' && p[2] == ':' && filepath.Separator == '\\' {
		p = p[1:]
	}
	p = filepath.Clean(filepath.FromSlash(p))
	if !filepath.IsAbs(p) {
		return "", errors.New("a file: URL needs an absolute path, as in file:///path/to/page.html")
	}
	return p, nil
}

// browserLocalFileURL turns a local path given where a URL was expected
// into its file: URL. A path is recognized by its shape (absolute, ./, ../,
// ~/) or, for a bare name such as report.html, by the file existing: a
// bare name that is not a file stays a host name.
func browserLocalFileURL(raw string) (string, bool) {
	if raw == "" || strings.HasPrefix(raw, "//") {
		return "", false
	}
	shaped := filepath.IsAbs(raw) || raw == "~"
	for _, prefix := range []string{"/", "./", "../", "~/", `.\`, `..\`, `~\`} {
		shaped = shaped || strings.HasPrefix(raw, prefix)
	}
	path := raw
	if expanded, err := utils.ExpandPath(raw); err == nil && expanded != "" {
		path = expanded
	}
	if !shaped {
		if info, err := os.Stat(path); err != nil || !info.Mode().IsRegular() {
			return "", false
		}
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", false
	}
	slashed := filepath.ToSlash(abs)
	if !strings.HasPrefix(slashed, "/") {
		slashed = "/" + slashed // C:/dir/page.html -> /C:/dir/page.html
	}
	return (&url.URL{Scheme: "file", Path: slashed}).String(), true
}

// browserArtifactDir is where screenshot and pdf write: the session
// scratch directory (CHATCLI_AGENT_TMPDIR) or, without one, an owner-only
// directory under the user's state root, never a fixed name in the shared
// temp directory that another local user could pre-create or fill with
// symbolic links. It matches how @webfetch confines save_path.
func browserArtifactDir() (string, error) {
	if scratch := strings.TrimSpace(os.Getenv("CHATCLI_AGENT_TMPDIR")); scratch != "" {
		return scratch, nil
	}
	return utils.PrivateStateDir("browser")
}

// browserArtifactPath confines a screenshot or pdf file to
// browserArtifactDir. Only the base name of a requested path is kept, so a
// model cannot write the image over a file of its choosing; the default
// name is generated from prefix and ext. An existing entry that is not a
// regular file (a planted symlink) is refused.
func browserArtifactPath(requested, prefix, ext string) (string, error) {
	dir, err := browserArtifactDir()
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	name := filepath.Base(strings.TrimSpace(requested))
	if requested == "" || name == "." || name == ".." || name == string(filepath.Separator) {
		name = fmt.Sprintf("%s-%d%s", prefix, time.Now().UnixMilli(), ext)
	}
	path := filepath.Join(dir, name)
	absDir, err := filepath.Abs(dir)
	if err != nil {
		return "", err
	}
	absPath, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	if filepath.Dir(absPath) != absDir {
		return "", fmt.Errorf("file %q escapes the browser output directory %s", requested, dir)
	}
	if info, err := os.Lstat(absPath); err == nil && !info.Mode().IsRegular() {
		return "", errors.New("refusing to write through " + absPath + ": it exists and is not a regular file")
	}
	return absPath, nil
}
