/*
 * ChatCLI - Command Line Interface for LLM interaction
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 *
 * A turn the provider's safety classifier stopped (Anthropic stop_reason
 * "refusal", OpenAI "content_filter") comes back with no text. It used to
 * surface as "no response received" and end the whole coder session, tool
 * results and plan included.
 *
 * Resending the same conversation to the same model mostly gets the same
 * answer: the classifier judges the whole context, and in the field it
 * refused half of a run's turns. So the resend goes to a sibling model of
 * the same provider (Fable → Opus, Opus → Sonnet, or whatever
 * CHATCLI_AGENT_REFUSAL_FALLBACK names) for that one turn, with a note
 * telling the model what happened; the next turn is back on the model the
 * user chose. A run refused more than a few times keeps the fallback for
 * the rest of the run instead of paying for a refused request every turn.
 * With the fallback off the resend is a plain retry, bounded per run.
 */
package cli

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/diillson/chatcli/i18n"
	"github.com/diillson/chatcli/llm/catalog"
	llmclient "github.com/diillson/chatcli/llm/client"
	"github.com/diillson/chatcli/models"
	"github.com/diillson/chatcli/pkg/pulse"
	"github.com/diillson/chatcli/utils"
	"go.uber.org/zap"
)

// refusalFallbackEnv names the model a refused turn is resent on: "auto"
// (default) picks a sibling of the model that refused, "off" resends on the
// same model, "PROVIDER:model" is used as given.
const refusalFallbackEnv = "CHATCLI_AGENT_REFUSAL_FALLBACK"

// agentRefusalMaxRetries bounds the plain resends in one run, and is the
// number of refusals after which the fallback becomes sticky for the run.
const agentRefusalMaxRetries = 2

// refusalRouteVia is the source label the dashboard and the log show for
// a fallback route.
const refusalRouteVia = "refusal fallback"

// refusalNudge is the user-role message the model reads after a refusal.
// English on purpose: models follow it more reliably. It tells the model
// that nothing ran, so it does not assume the step happened.
const refusalNudge = "[system] Your previous reply was stopped by the provider's safety classifier (stop_reason: refusal) and arrived empty; nothing was executed. " +
	"Continue the task from the current step. State the next action plainly, avoid echoing file contents or secrets verbatim, " +
	"and if a step cannot be done, say so in one line and move to the next one."

// resendTurnAfter reports whether the turn that failed with err should be
// sent again: after an expired credential was refreshed, or after a
// refusal, with a nudge appended to both the outgoing turn and the run's
// history so the resend and every later turn carry it; or after the
// provider refused the turn's images, which are then described as text
// (vision_rejection.go).
func (a *AgentMode) resendTurnAfter(ctx context.Context, err error, turnHistory *[]models.Message) bool {
	if a.cli.refreshClientOnAuthError(err) {
		return true
	}
	if provider, model := a.effectiveRoute(); a.cli.describeRejectedImages(ctx, err, provider, model, turnHistory) {
		return true
	}
	return a.nudgeAfterRefusal(err, turnHistory)
}

// nudgeAfterRefusal appends the nudge, routes the resend to the fallback
// model when there is one, and asks for the resend. Without a fallback the
// resend is a plain retry while the run has retries left.
func (a *AgentMode) nudgeAfterRefusal(err error, turnHistory *[]models.Message) bool {
	if !llmclient.IsRefusal(err) {
		return false
	}
	a.refusalRetries++
	refusal := llmclient.AsEmptyResponse(err)
	fallback := a.refusalFallbackHandle(refusal)
	if fallback == "" && a.refusalRetries > agentRefusalMaxRetries {
		if a.logger != nil {
			a.logger.Warn("agent turn: refused again and no fallback model, giving up", zap.Int("retries", agentRefusalMaxRetries), zap.Error(err))
		}
		a.decide(pulse.AreaLoop, "run", pulse.VerdictBlocked, loopReasonRefusedNoFallback,
			map[string]string{"retries": strconv.Itoa(agentRefusalMaxRetries), "category": refusal.Category()})
		return false
	}
	nudge := models.Message{Role: "user", Content: refusalNudge}
	if turnHistory != nil {
		*turnHistory = append(*turnHistory, nudge)
	}
	a.cli.history = append(a.cli.history, nudge)

	notice := i18n.T("agent.refusal.retrying", a.refusalRetries, agentRefusalMaxRetries)
	if fallback != "" {
		notice = a.armRefusalFallback(fallback)
	}
	a.decide(pulse.AreaLoop, "turn", pulse.VerdictChanged, loopReasonRefusedRetry, map[string]string{
		"attempt": strconv.Itoa(a.refusalRetries), "max": strconv.Itoa(agentRefusalMaxRetries),
		"category": refusal.Category(), "fallback": fallback, "sticky": pulseBool(a.refusalSticky),
	})
	if a.logger != nil {
		a.logger.Warn("agent turn: provider refused the reply, resending",
			zap.Int("attempt", a.refusalRetries), zap.String("fallback", fallback), zap.Bool("sticky", a.refusalSticky),
			zap.String("refusal_category", refusal.Category()), zap.String("recommended_model", refusal.RecommendedModel()), zap.Error(err))
	}
	if !a.cli.unattended {
		if reason := refusalReasonLine(refusal); reason != "" {
			fmt.Println(colorize("  "+reason, ColorYellow))
		}
		fmt.Println(colorize("  "+notice, ColorYellow))
	}
	return true
}

// refusalReasonLine names what the classifier flagged, when the provider
// said: the policy category and, if given, its explanation. Empty when the
// refusal came without details, so the notice alone is printed then.
func refusalReasonLine(refusal *llmclient.EmptyResponseError) string {
	category := refusal.Category()
	if category == "" {
		return ""
	}
	explanation := refusal.Details.Explanation
	if explanation == "" {
		explanation = i18n.T("agent.refusal.no_explanation")
	}
	return i18n.T("agent.refusal.reason", category, explanation)
}

// armRefusalFallback routes the coming resend to the fallback model. Past
// the retry budget the route stays for the rest of the run. It returns the
// notice for the terminal.
func (a *AgentMode) armRefusalFallback(fallback string) string {
	if a.refusalSticky {
		return i18n.T("agent.refusal.fallback_sticky", fallback)
	}
	if a.refusalFallback == "" {
		a.refusalPrevOverride = a.cli.agentRouteOverrideHandle()
	}
	a.refusalFallback, a.refusalArmed = fallback, true
	a.cli.setAgentRouteOverride(fallback, refusalRouteVia)
	if a.refusalRetries > agentRefusalMaxRetries {
		a.refusalSticky = true
		return i18n.T("agent.refusal.fallback_sticky", fallback)
	}
	return i18n.T("agent.refusal.fallback", fallback, a.refusalRetries, agentRefusalMaxRetries)
}

// settleRefusalFallback runs when a turn resolves its client. The resolve
// right after a refusal serves the fallback turn; the one after that hands
// the route back to what the user had, unless the fallback became sticky.
func (a *AgentMode) settleRefusalFallback() {
	if a.refusalFallback == "" || a.refusalSticky {
		return
	}
	if a.refusalArmed {
		a.refusalArmed = false
		return
	}
	if a.cli.agentRouteOverrideHandle() == a.refusalFallback {
		a.cli.setAgentRouteOverride(a.refusalPrevOverride, "refusal fallback done")
	}
	a.refusalFallback, a.refusalPrevOverride = "", ""
}

// resetRefusalState clears the per-run refusal budget and any fallback
// route still armed, so the next run starts on the model the user chose.
func (a *AgentMode) resetRefusalState() {
	a.refusalRetries = 0
	a.refusalFallback, a.refusalPrevOverride = "", ""
	a.refusalArmed, a.refusalSticky = false, false
}

// refusalFallbackHandle is the "PROVIDER:model" a refused turn is resent
// on, or "" when there is none: the setting is off, or "auto" finds no
// sibling of the refusing model in the provider's catalog. In "auto" the
// model the provider itself recommended for this refusal wins over the
// family table: Anthropic picks it by the policy category, so it is the
// one that will actually answer.
func (a *AgentMode) refusalFallbackHandle(refusal *llmclient.EmptyResponseError) string {
	setting := strings.TrimSpace(utils.GetEnvOrDefault(refusalFallbackEnv, "auto"))
	switch strings.ToLower(setting) {
	case "", "off", "false", "0", "none":
		return ""
	case "auto":
		if a.refusalSticky && a.refusalFallback != "" {
			return a.refusalFallback
		}
		provider, model := a.effectiveRoute()
		if recommended := refusalRecommendedFor(provider, model, refusal); recommended != "" {
			return recommended
		}
		return refusalSiblingFor(provider, model)
	}
	return setting
}

// refusalRecommendedFor is the provider's own recommendation for the
// refused turn as a route handle, when the refusal carried one that the
// provider's catalog knows and that is not the model that just refused.
func refusalRecommendedFor(provider, model string, refusal *llmclient.EmptyResponseError) string {
	recommended := strings.TrimSpace(refusal.RecommendedModel())
	if recommended == "" || strings.EqualFold(recommended, model) {
		return ""
	}
	if _, known := catalog.Resolve(provider, recommended); !known {
		return ""
	}
	return strings.ToUpper(provider) + ":" + recommended
}

// refusalSiblingFor picks the sibling model of the same provider for the
// family of model, the first one the catalog knows (catalog.RefusalSibling,
// shared with the gRPC server's refusal retry).
func refusalSiblingFor(provider, model string) string {
	return catalog.RefusalSibling(provider, model)
}
