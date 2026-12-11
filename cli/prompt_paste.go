/*
 * ChatCLI - Command Line Interface for LLM interaction
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */
package cli

import (
	"sync"

	"github.com/diillson/chatcli/cli/paste"
)

// pasteInbox collects the pastes detected while a line is being edited. The
// terminal reader goroutine adds to it and the goroutine that receives the
// submitted line takes everything at once, so several pastes on one line are
// all expanded instead of only the last one.
type pasteInbox struct {
	mu    sync.Mutex
	items []paste.Info
}

func (b *pasteInbox) add(info paste.Info) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.items = append(b.items, info)
}

// take hands over the collected pastes, oldest first, and empties the inbox.
func (b *pasteInbox) take() []paste.Info {
	b.mu.Lock()
	defer b.mu.Unlock()
	items := b.items
	b.items = nil
	return items
}
