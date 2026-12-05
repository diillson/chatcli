/*
 * ChatCLI - Command Line Interface for LLM interaction
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */

package cli

import (
	"fmt"
	"sort"
	"strings"

	"github.com/diillson/chatcli/cli/agent/mail"
)

// liveMailAdapter implements plugins.MailAdapter over the squad message bus,
// with the sender identity fixed to "orchestrator" (the plugin runs inside
// the orchestrator loop). Output is compact English text for the LLM.
type liveMailAdapter struct {
	reg *mail.Registry
}

// newLiveMailAdapter builds the adapter (nil = mail.Default()).
func newLiveMailAdapter(reg *mail.Registry) *liveMailAdapter {
	if reg == nil {
		reg = mail.Default()
	}
	return &liveMailAdapter{reg: reg}
}

// Send implements plugins.MailAdapter.
func (a *liveMailAdapter) Send(to, cardID, text string) (string, error) {
	msg, err := a.reg.Send("orchestrator", to, cardID, text)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("mail sent: orchestrator -> %s (%s); delivered on the recipient's next turn", msg.To, msg.ID), nil
}

// Inbox implements plugins.MailAdapter.
func (a *liveMailAdapter) Inbox() (string, error) {
	msgs := a.reg.Drain("orchestrator")
	if len(msgs) == 0 {
		return "inbox empty", nil
	}
	return mail.FormatInbox(msgs), nil
}

// Peek implements plugins.MailPeeker: lists a recipient's pending messages
// without removing them from the queue.
func (a *liveMailAdapter) Peek(recipient string) (string, error) {
	recipient = strings.TrimSpace(recipient)
	if recipient == "" {
		return "", fmt.Errorf("@mail peek: empty recipient")
	}
	msgs := a.reg.Peek(recipient)
	if len(msgs) == 0 {
		return fmt.Sprintf("no pending mail for %s", recipient), nil
	}
	var b strings.Builder
	fmt.Fprintf(&b, "PENDING MAIL FOR %s (%d, oldest first; still queued — not drained):\n", recipient, len(msgs))
	for _, m := range msgs {
		fmt.Fprintf(&b, "%s from=%s", m.ID, m.From)
		if m.CardID != "" {
			fmt.Fprintf(&b, " card=%s", m.CardID)
		}
		fmt.Fprintf(&b, " at=%s: %s\n", m.At.Format("15:04:05"), truncateForUI(m.Text, 200))
	}
	return b.String(), nil
}

// Overview implements plugins.MailOverviewer: how many messages each
// recipient has queued, without reading or draining any of them.
func (a *liveMailAdapter) Overview() (string, error) {
	pending := a.reg.Pending()
	if len(pending) == 0 {
		return "no pending mail for any recipient", nil
	}
	recipients := make([]string, 0, len(pending))
	for r := range pending {
		recipients = append(recipients, r)
	}
	sort.Strings(recipients)
	var b strings.Builder
	fmt.Fprintf(&b, "PENDING MAIL PER RECIPIENT (%d inbox(es); counts only, nothing drained — use peek to read one):\n", len(recipients))
	for _, r := range recipients {
		fmt.Fprintf(&b, "%s: %d\n", r, pending[r])
	}
	return b.String(), nil
}

// History implements plugins.MailAdapter.
func (a *liveMailAdapter) History(n int) (string, error) {
	msgs := a.reg.Recent(n)
	if len(msgs) == 0 {
		return "no squad mail yet", nil
	}
	var b strings.Builder
	fmt.Fprintf(&b, "RECENT SQUAD MAIL (%d, newest first):\n", len(msgs))
	for _, m := range msgs {
		fmt.Fprintf(&b, "%s %s -> %s", m.ID, m.From, m.To)
		if m.CardID != "" {
			fmt.Fprintf(&b, " card=%s", m.CardID)
		}
		// A consultation between two agents: the question, or the answer
		// to it with the verdict of a review.
		if m.Kind != "" {
			fmt.Fprintf(&b, " kind=%s", m.Kind)
		}
		if m.ReplyTo != "" {
			fmt.Fprintf(&b, " reply_to=%s", m.ReplyTo)
		}
		if m.Verdict != "" {
			fmt.Fprintf(&b, " verdict=%s", m.Verdict)
		}
		fmt.Fprintf(&b, " at=%s: %s\n", m.At.Format("15:04:05"), truncateForUI(m.Text, 120))
	}
	return b.String(), nil
}
