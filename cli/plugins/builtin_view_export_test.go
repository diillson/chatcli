/*
 * ChatCLI - Command Line Interface for LLM interaction
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */
package plugins

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type viewOnlyAdapter struct{}

func (viewOnlyAdapter) ViewImage(_ context.Context, path string) (string, error) {
	return "view:" + path, nil
}

type viewExportAdapter struct{ viewOnlyAdapter }

func (viewExportAdapter) ExportAttachment(_ context.Context, path string) (string, error) {
	return "export:" + path, nil
}

func TestViewExport_Dispatch(t *testing.T) {
	prev := currentViewAdapter()
	t.Cleanup(func() { SetViewAdapter(prev) })
	SetViewAdapter(viewExportAdapter{})
	p := NewBuiltinViewPlugin()
	for want, args := range map[string][]string{
		"export:/a/b.png":   {`{"cmd":"export","args":{"file":"/a/b.png"}}`},
		"export:/a/c.png":   {"export", "--file", "/a/c.png"},
		"export:/a/d e.png": {"export", "/a/d", "e.png"},
		"view:/a/b.png":     {`{"cmd":"view","args":{"file":"/a/b.png"}}`},
		"view:export":       {"export"}, // a file that happens to be called export
	} {
		out, err := p.Execute(context.Background(), args)
		require.NoError(t, err, args)
		assert.Equal(t, want, out)
	}
	SetViewAdapter(viewOnlyAdapter{})
	_, err := p.Execute(context.Background(), []string{"export", "/a/b.png"})
	require.Error(t, err)
}
