/*
 * ChatCLI - Command Line Interface for LLM interaction
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */
package utils

import "testing"

func TestDecodeToolArgEntities(t *testing.T) {
	cases := []struct {
		name, in, want string
	}{
		{"no entity", `read --file main.go`, `read --file main.go`},
		{"json keeps entities", `{"content":"join(\"&quot;\") &amp; &#39;"}`, `{"content":"join(\"&quot;\") &amp; &#39;"}`},
		{"json array keeps entities", ` ["write","--content","a &lt; b"] `, ` ["write","--content","a &lt; b"] `},
		{"windows path json keeps entities", `{"file":"C:\Users\x","content":"&quot;"}`, `{"file":"C:\Users\x","content":"&quot;"}`},
		{"unclosed json keeps entities", `{"args":{"content":"&quot;"}`, `{"args":{"content":"&quot;"}`},
		{"backslash-escaped json keeps entities", `{\"content\":\"&amp;\"}`, `{\"content\":\"&amp;\"}`},
		{"attribute-escaped json decodes", `{&quot;cmd&quot;:&quot;read&quot;}`, `{"cmd":"read"}`},
		{"cli args decode", `exec --cmd &quot;a &amp;&amp; b&quot;`, `exec --cmd "a && b"`},
		{"truncated json decodes as before", `{"content":"&quot;abc`, `{"content":""abc`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := DecodeToolArgEntities(tc.in); got != tc.want {
				t.Fatalf("got %q, want %q", got, tc.want)
			}
		})
	}
}

func TestIsToolArgsJSON(t *testing.T) {
	for in, want := range map[string]bool{
		`{"cmd":"read"}`:         true,
		"  [\"a\"]\n":            true,
		`{"cmd":"read"`:          false,
		`read --file x`:          false,
		``:                       false,
		`"just a string"`:        false,
		`{&quot;a&quot;:1}`:      false,
		"{\n  \"cmd\": \"x\"\n}": true,
	} {
		if got := IsToolArgsJSON(in); got != want {
			t.Errorf("IsToolArgsJSON(%q) = %v, want %v", in, got, want)
		}
	}
}
