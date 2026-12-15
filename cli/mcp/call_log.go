/*
 * ChatCLI - Command Line Interface for LLM interaction
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 *
 * The log of tool calls. What leaves for a server is written down, so that
 * a server rejecting a call can be told apart from something between the
 * two that changed it.
 */

package mcp

import (
	"encoding/json"
	"time"

	"github.com/diillson/chatcli/utils"
	"go.uber.org/zap"
)

const (
	// maxLoggedCallBytes bounds a logged request: arguments may carry whole
	// files.
	maxLoggedCallBytes = 4096
	// maxLoggedErrorBytes bounds a logged error answer.
	maxLoggedErrorBytes = 1024
)

// logToolRequest records the params of a tools/call as they are sent, with
// secrets masked.
func (m *Manager) logToolRequest(server string, params toolCallParams) {
	raw, err := json.Marshal(params)
	if err != nil {
		// The transport fails on the same value and its error is logged.
		return
	}
	m.logger.Info("MCP tools/call sent",
		zap.String("server", server),
		zap.String("tool", params.Name),
		zap.String("params", utils.RedactJSONForLog(raw, maxLoggedCallBytes)))
}

// logToolFailure records why a tools/call failed, in the server's words.
func (m *Manager) logToolFailure(server, tool string, took time.Duration, reason string) {
	m.logger.Warn("MCP tools/call failed",
		zap.String("server", server),
		zap.String("tool", tool),
		zap.Duration("duration", took),
		zap.String("error", utils.RedactTextForLog(reason, maxLoggedErrorBytes)))
}
