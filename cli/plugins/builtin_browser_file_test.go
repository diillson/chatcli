/*
 * ChatCLI - Command Line Interface for LLM interaction
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */

package plugins

import (
	"context"
	"encoding/json"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// browserWorkspace makes a temp directory the workspace of the test and
// returns it with symlinks resolved, the way the read boundary sees it.
func browserWorkspace(t *testing.T) string {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Chdir(dir)
	return dir
}

func fileURL(path string) string {
	slashed := filepath.ToSlash(path)
	if !strings.HasPrefix(slashed, "/") {
		slashed = "/" + slashed
	}
	return (&url.URL{Scheme: "file", Path: slashed}).String()
}

func openArgs(t *testing.T, target string) string {
	t.Helper()
	b, err := json.Marshal(map[string]any{"cmd": "open", "args": map[string]any{"url": target}})
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func writePage(t *testing.T, path, body string) string {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

// The page the model just wrote opens: a regular file inside the workspace.
func TestBrowserNavigationAllowed_WorkspaceFile(t *testing.T) {
	ws := browserWorkspace(t)
	page := writePage(t, filepath.Join(ws, "out", "my report.html"), "<h1>ok</h1>")
	for _, u := range []string{
		fileURL(page),
		strings.Replace(fileURL(page), "file:///", "file://localhost/", 1),
		strings.Replace(fileURL(page), "file:", "FILE:", 1),
	} {
		if err := browserNavigationAllowed(u); err != nil {
			t.Errorf("browserNavigationAllowed(%q) = %v, want allowed", u, err)
		}
	}
}

// Everything the read tools would refuse, the browser refuses too.
func TestBrowserNavigationAllowed_RefusesFilesOutsideTheReadBoundary(t *testing.T) {
	ws := browserWorkspace(t)
	outside, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	secret := writePage(t, filepath.Join(outside, "secret.html"), "token")
	writePage(t, filepath.Join(ws, "page.html"), "<h1>ok</h1>")

	refused := map[string]string{
		"a file outside the workspace":      fileURL(secret),
		"a path that climbs out":            fileURL(ws) + "/../" + filepath.Base(outside) + "/secret.html",
		"a directory":                       fileURL(ws),
		"a file that does not exist":        fileURL(filepath.Join(ws, "missing.html")),
		"another host (a network share)":    "file://fileserver.example.test/share/page.html",
		"a relative file: URL":              "file:page.html",
		"a file: URL with no path":          "file:///",
		"a sensitive system file":           "file:///etc/passwd",
		"a sensitive file, scheme in upper": "FILE:///etc/shadow",
	}
	if runtime.GOOS != "windows" {
		link := filepath.Join(ws, "innocent.html")
		if err := os.Symlink(secret, link); err != nil {
			t.Fatal(err)
		}
		refused["a workspace symlink that points outside"] = fileURL(link)
	}
	for name, u := range refused {
		if err := browserNavigationAllowed(u); err == nil {
			t.Errorf("%s: browserNavigationAllowed(%q) = nil, want refused", name, u)
		}
	}
}

// A path given where a URL was expected becomes its file: URL; a bare name
// is a file only when the file is there, otherwise it stays a host.
func TestBrowserNormalizeURL_LocalPaths(t *testing.T) {
	ws := browserWorkspace(t)
	page := writePage(t, filepath.Join(ws, "report.html"), "<h1>ok</h1>")
	want := fileURL(page)

	for _, in := range []string{page, "./report.html", "report.html", " report.html "} {
		if got := browserNormalizeURL(in); got != want {
			t.Errorf("browserNormalizeURL(%q) = %q, want %q", in, got, want)
		}
	}
	for in, want := range map[string]string{
		"example.com":       "https://example.com",
		"index.html":        "https://index.html", // no such file here: a host name
		"localhost:3000":    "https://localhost:3000",
		"//cdn.example/x":   "https://" + "//cdn.example/x",
		"https://x/a.html":  "https://x/a.html",
		"./not-there.html":  fileURL(filepath.Join(ws, "not-there.html")),
		"../elsewhere.html": fileURL(filepath.Join(filepath.Dir(ws), "elsewhere.html")),
	} {
		if got := browserNormalizeURL(in); got != want {
			t.Errorf("browserNormalizeURL(%q) = %q, want %q", in, got, want)
		}
	}
}

// End to end through the tool: a workspace page navigates, by path and by
// URL; a file outside it never reaches the browser.
func TestBrowserOpen_LocalFile(t *testing.T) {
	ws := browserWorkspace(t)
	page := writePage(t, filepath.Join(ws, "report.html"), "<h1>ok</h1>")
	plugin := &BuiltinBrowserPlugin{}

	for _, arg := range []string{"report.html", fileURL(page)} {
		fb := withFakeBrowser(t)
		if _, err := plugin.Execute(context.Background(), []string{openArgs(t, arg)}); err != nil {
			t.Fatalf("open %q: %v", arg, err)
		}
		if fb.lastOp != "navigate" || fb.lastTarget != fileURL(page) {
			t.Fatalf("open %q navigated to %q (%s), want %q", arg, fb.lastTarget, fb.lastOp, fileURL(page))
		}
	}

	fb := withFakeBrowser(t)
	if _, err := plugin.Execute(context.Background(), []string{openArgs(t, "../outside.html")}); err == nil {
		t.Fatal("a file outside the workspace must be refused")
	}
	if fb.lastOp == "navigate" {
		t.Fatalf("the browser must not navigate, got %q", fb.lastTarget)
	}
}
