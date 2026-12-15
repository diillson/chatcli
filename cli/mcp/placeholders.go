/*
 * ChatCLI - MCP config placeholders
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 *
 * Resolves the placeholder spellings MCP configs use across clients, so an
 * entry copied from another tool means the same thing here:
 *
 *	$NAME, ${NAME}      environment variable
 *	${NAME:-default}    environment variable with a default
 *	${env:NAME}         Cursor, VS Code, Devin
 *	{env:NAME}          opencode
 *	${file:/path}       contents of a file, trailing newline dropped
 *	${userHome}         home directory
 *	${workspaceFolder}  current directory
 */
package mcp

import (
	"os"
	"regexp"
	"strings"
)

// envLookup resolves one variable name; ok is false when it is not set.
type envLookup func(name string) (value string, ok bool)

// braceOnly matches the opencode spelling, which has no leading "$".
var braceOnly = regexp.MustCompile(`(^|[^$])\{(env|file):`)

// bracedPlaceholder matches ${...}.
var bracedPlaceholder = regexp.MustCompile(`\$\{([^{}]+)\}`)

// expandValue resolves every placeholder in s against the process
// environment. An unset variable becomes the empty string, as in a shell.
func expandValue(s string) string {
	return expandValueWith(s, os.LookupEnv)
}

func expandValueWith(s string, lookup envLookup) string {
	return os.Expand(canonicalPlaceholders(s), func(expr string) string {
		v, _ := resolvePlaceholder(expr, lookup)
		return v
	})
}

// expandBraced resolves only the ${...} form and leaves anything it cannot
// resolve as written. It serves command, args and url, where a bare "$" or a
// ${name} meant for the child's own shell is legitimate text.
func expandBraced(s string) string {
	return bracedPlaceholder.ReplaceAllStringFunc(canonicalPlaceholders(s), func(m string) string {
		if v, ok := resolvePlaceholder(m[2:len(m)-1], os.LookupEnv); ok {
			return v
		}
		return m
	})
}

func canonicalPlaceholders(s string) string {
	return braceOnly.ReplaceAllString(s, "${1}$${${2}:")
}

func resolvePlaceholder(expr string, lookup envLookup) (string, bool) {
	if path, isFile := strings.CutPrefix(expr, "file:"); isFile {
		data, err := os.ReadFile(expandHome(strings.TrimSpace(path))) //#nosec G304 -- path written by the user in their own MCP config
		if err != nil {
			return "", false
		}
		return strings.TrimRight(string(data), "\r\n"), true
	}
	name, def, hasDefault := strings.Cut(strings.TrimPrefix(expr, "env:"), ":-")
	if v, ok := lookup(name); ok {
		return v, true
	}
	switch name {
	case "userHome":
		if home, err := os.UserHomeDir(); err == nil {
			return home, true
		}
	case "workspaceFolder", "CLAUDE_PROJECT_DIR":
		if wd, err := os.Getwd(); err == nil {
			return wd, true
		}
	}
	return def, hasDefault
}

// expandHome replaces a leading "~/" with the home directory.
func expandHome(path string) string {
	if path == "~" || strings.HasPrefix(path, "~/") {
		if home, err := os.UserHomeDir(); err == nil {
			return home + path[1:]
		}
	}
	return path
}

// withPlaceholders returns the config with the placeholders of command, args
// and url resolved. Applied when the manager loads a config, never when the
// file is listed or edited, so a secret stays out of what is shown or saved.
func (c ServerConfig) withPlaceholders() ServerConfig {
	c.Command = expandBraced(c.Command)
	c.URL = expandBraced(c.URL)
	if len(c.Args) > 0 {
		args := make([]string, len(c.Args))
		for i, a := range c.Args {
			args[i] = expandBraced(a)
		}
		c.Args = args
	}
	return c
}
