/*
 * ChatCLI - Command Line Interface for LLM interaction
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */

package cli

import (
	"context"

	"github.com/diillson/chatcli/i18n"
	"github.com/diillson/chatcli/utils"
)

// withRetryNotices makes the retries of a model call made under ctx visible
// on the turn's spinner. Without it a request that failed and went out again
// looks exactly like one that is still being answered: the clock keeps
// running and nothing says the first attempt is already lost.
//
// Only interactive turns install it. Background calls (memory, compaction)
// keep their retries in the log, where they cannot be mistaken for the turn
// the person is waiting on.
func (cli *ChatCLI) withRetryNotices(ctx context.Context) context.Context {
	if cli == nil || cli.animation == nil {
		return ctx
	}
	am := cli.animation
	am.SetNotice("")
	return utils.WithRetryObserver(ctx, func(n utils.RetryNotice) {
		am.SetNotice(retryNoticeText(n))
	})
}

// retryNoticeText words a retry for the spinner, naming the attempt that is
// about to run.
func retryNoticeText(n utils.RetryNotice) string {
	if n.Cause == "timeout" {
		return i18n.T("llm.retry.notice.timeout", n.Attempt+1, n.MaxAttempts)
	}
	return i18n.T("llm.retry.notice.status", n.Cause, n.Attempt+1, n.MaxAttempts)
}
