/*
 * ChatCLI - Command Line Interface for LLM interaction
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */

package pricing

import (
	"strings"
	"time"

	"github.com/diillson/chatcli/llm/catalog"
	"github.com/diillson/chatcli/llm/zai/codingplan"
)

// --- Pricing tables ---

// ListPrice returns the input and output list price of provider+model in
// USD per million tokens, plus a known flag: known=false means the model
// matched NO table entry — cost zero because the price is unknown, not
// because the backend is unmetered. Ollama/StackSpot/Copilot return
// known=true with zero prices (deliberately free from ChatCLI's viewpoint),
// and so does a Devin family no listing ever priced.
//
// Precedence: the CHATCLI_MODEL_PRICING override, then the per-account rate
// a provider listed at runtime (Register), then the static tables.
func ListPrice(provider, model string) (inputPerMTok, outputPerMTok float64, known bool) {
	return lookupModelPricing(provider, model)
}

// lookupModelPricing is ListPrice: dispatches to per-family helpers so each
// family can evolve independently without the function blowing past the
// project's cyclomatic budget. The helpers are tried in priority order:
// model-id heuristics first (model is authoritative for cloud providers),
// then provider-string fallbacks for wrappers and self-hosted backends.
func lookupModelPricing(provider, model string) (inputCost, outputCost float64, known bool) {
	model = strings.ToLower(model)
	provider = strings.ToLower(provider)

	// The operator's word outranks every source below: CHATCLI_MODEL_PRICING
	// pins a rate for any provider+model (or a provider-wide "*"), which is
	// how a metered wrapper that never tells ChatCLI its price — an
	// enterprise Devin CLI, a paid Ollama host, a subscription — still gets
	// a real cost line instead of a known zero.
	if in, out, ok := overriddenPricing(provider, model); ok {
		return in, out, true
	}

	// DEVIN antes das heurísticas de modelo: o wrapper roteia modelos com
	// nomes reconhecíveis (claude-*, gpt-*) mas a tarifa é a da conta
	// Cognition, não a da API direta — sem o curto-circuito,
	// claudePricing/openAIPricing cobrariam errado. A tarifa por modelo
	// vem da própria listagem do CLI (cost_summary) via Register; sem
	// ela (listagem sem cost_summary nos builds enterprise, CLI antigo,
	// sem login) vale a tabela estática espelhada da listagem de uma
	// conta; só uma família que nunca foi listada com preço fica em
	// zero-conhecido.
	if strings.Contains(provider, "devin") {
		if in, out, ok := devinListedPricing(model); ok {
			return in, out, true
		}
		if in, out, ok := devinStaticPricing(model); ok {
			return in, out, true
		}
		return 0, 0, true
	}

	// GLM Coding Plan: o endpoint /coding/ debita da assinatura, não dos
	// créditos por token — tarifa zero, como Devin/Ollama/StackSpot. Sem o
	// curto-circuito, zaiPricing cobraria como se fosse a API paga.
	if strings.Contains(provider, "zai") && codingplan.Active() {
		return 0, 0, true
	}
	// GitHub Copilot is a subscription: requests debit the plan's premium
	// request allowance, not a per-token invoice — before the model-name
	// heuristics, which would price gpt-*/claude-* at API rates.
	if strings.Contains(provider, "copilot") {
		return 0, 0, true
	}
	// The NVIDIA API catalog (build.nvidia.com) publishes no per-token
	// price: its hosted endpoints are free for prototyping and production
	// is licensed per GPU (NVIDIA AI Enterprise). Known-zero, so /cost
	// shows the token counts — and before the model-name heuristics, which
	// would bill the partner models it serves (moonshotai/kimi-*,
	// z-ai/glm-*, minimaxai/minimax-*) at their vendors' API rates.
	// CHATCLI_MODEL_PRICING, read above, prices a paid deployment.
	if strings.Contains(provider, "nvidia") {
		return 0, 0, true
	}

	for _, fn := range []func(string) (float64, float64, bool){
		claudePricing,
		openAIPricing,
		googlePricing,
		grokPricing,
		deepseekPricing,
		zaiPricing,
		novaPricing,
	} {
		if in, out, ok := fn(model); ok {
			return in, out, true
		}
	}
	return providerFallbackPricing(provider, model)
}

func claudePricing(model string) (float64, float64, bool) {
	if !strings.Contains(model, "claude") {
		return 0, 0, false
	}
	switch {
	case strings.Contains(model, "fable-5-2"), strings.Contains(model, "fable-5.2"):
		// Fable 5.2 (Nov 9 2026): $8/$40 per MTok — the first Fable
		// cheaper than its predecessor (platform.claude.com/docs/en/
		// about-claude/pricing). Must match BEFORE the generic "fable"
		// case, which would bill it at the $10/$50 of Fable 5 / 5.1. Both
		// spellings cover the Bedrock (anthropic.claude-fable-5-2),
		// OpenRouter and Copilot (claude-fable-5.2) ids. Fast mode
		// ($16/$80) is not modeled.
		return 8.0, 40.0, true
	case strings.Contains(model, "fable"):
		// Fable 5 and 5.1: $10/$50 per MTok (tier above Opus).
		return 10.0, 50.0, true
	case strings.Contains(model, "mythos-5-2"), strings.Contains(model, "mythos-5.2"):
		// Mythos 5.2: Fable 5.2's price, $8/$40 (platform.claude.com/docs/
		// en/about-claude/pricing, Nov 2026). Before the generic Mythos
		// case.
		return 8.0, 40.0, true
	case strings.Contains(model, "mythos"):
		// Mythos 5 and 5.1: $10/$50, as their Fable siblings. Without the
		// case the id fell through to the family default.
		return 10.0, 50.0, true
	case strings.Contains(model, "opus-5-5"), strings.Contains(model, "opus-5.5"),
		strings.Contains(model, "opus-5-6"), strings.Contains(model, "opus-5.6"):
		// Opus 5.6 (Dec 21 2026) keeps the Opus 5.5 price.
		// Opus 5.5 (Sep 22 2026): $4/$20 per MTok — the first Opus cheaper
		// than its predecessor (platform.claude.com/docs/en/about-claude/
		// pricing). Must match BEFORE "opus-5", which is its substring and
		// would bill it $5/$25. Both spellings cover the Bedrock
		// (anthropic.claude-opus-5-5) and OpenRouter (anthropic/
		// claude-opus-5.5) ids. Fast mode ($8/$40) is not modeled.
		return 4.0, 20.0, true
	case strings.Contains(model, "opus-5"):
		// Opus 5 (Jul 2026): keeps the $5/$25 Opus-tier price. Must match
		// BEFORE the generic "opus" case below, which is the $15/$75
		// legacy tier — the substring also covers the Bedrock
		// (anthropic.claude-opus-5) and OpenRouter (anthropic/claude-opus-5)
		// spellings.
		return 5.0, 25.0, true
	case strings.Contains(model, "opus-4-5"), strings.Contains(model, "opus-4-6"),
		strings.Contains(model, "opus-4-7"), strings.Contains(model, "opus-4-8"):
		// Opus 4.5 onward dropped to $5/$25 per MTok; the 1M context on
		// 4.6+ carries no long-context premium.
		return 5.0, 25.0, true
	case strings.Contains(model, "opus"):
		// Opus 3 / 4.0 / 4.1 legacy pricing.
		return 15.0, 75.0, true
	case strings.Contains(model, "sonnet-5-5"), strings.Contains(model, "sonnet-5.5"),
		strings.Contains(model, "sonnet-5-6"), strings.Contains(model, "sonnet-5.6"):
		// Sonnet 5.6 (Dec 21 2026) keeps the Sonnet 5.5 price.
		// Sonnet 5.5 (Sep 28 2026): same $2/$10 as Sonnet 5 — the case is
		// explicit so the price does not depend on the "sonnet-5"
		// substring below; its 5% cache read lives in getCachePricing.
		return 2.0, 10.0, true
	case strings.Contains(model, "sonnet-5"):
		// Sonnet 5: the $2/$10 launch rate became the permanent list price
		// (Anthropic cancelled the Sep 1 2026 increase). Must precede the
		// generic "sonnet" tier below; the substring also covers the
		// Bedrock (anthropic.claude-sonnet-5) and OpenRouter spellings.
		return 2.0, 10.0, true
	case strings.Contains(model, "sonnet"):
		return 3.0, 15.0, true
	case strings.Contains(model, "haiku-5-5"), strings.Contains(model, "haiku-5.5"):
		// Haiku 5.5 (Oct 7 2026): $0.10/$0.50 for prompts up to 100K
		// tokens. Above that every line bills 5x ($0.50/$2.50) — applied
		// per call by LongContextMultipliers, not here. Must precede the
		// generic "haiku" tier ($0.25/$1.25, Haiku 3.x).
		return 0.10, 0.50, true
	case strings.Contains(model, "haiku-4-5"):
		return 1.0, 5.0, true
	case strings.Contains(model, "haiku"):
		return 0.25, 1.25, true
	}
	return 0, 0, false
}

// openAIFrontierPricing prices the GPT-6 family and the 5.6 tiers — the
// generations with their own cache-write column. Short-context list
// prices; above 272K input LongContextMultipliers applies OpenAI's 2x
// input / 1.5x output for the whole request.
func openAIFrontierPricing(model string) (float64, float64, bool) {
	switch {
	// gpt-6-astra (GA 03/Set/2026): $10/$50 no tier curto de contexto
	// (developers.openai.com/api/docs/pricing). Acima de 272K tokens de
	// input a OpenAI cobra $20/$75 sobre a request inteira — tier que o
	// LongContextMultipliers aplica por chamada. O caso cobre também o
	// id do Bedrock (openai.gpt-6-astra) e o slug do OpenRouter
	// (openai/gpt-6-astra), que repassam a mesma tarifa.
	case strings.Contains(model, "gpt-6-astra"):
		return 10.0, 50.0, true
	// gpt-6.2-astra / gpt-6.2-sol (Nov 17 2026, developers.openai.com/api/
	// docs/pricing): $8/$40 and $2/$10 on the short-context tier — Astra
	// below GPT-6 Astra's $10/$50. Above 272K input, 2x input and 1.5x
	// output (LongContextMultipliers). Cached input at 5% and cache
	// writes at 1.25x: own case in getCachePricing. Cover the Bedrock
	// ids (openai.gpt-6.2-*, same rates on the global profile) and the
	// OpenRouter and Copilot slugs. The Fast, Ultrafast and Batch tiers
	// and the 12-hour cache write (2.5x) are not modeled.
	case strings.Contains(model, "gpt-6.2-astra"), strings.Contains(model, "gpt-6.3-astra"):
		// gpt-6.3-astra (Dec 11 2026) keeps 6.2 Astra's price and tiers.
		return 8.0, 40.0, true
	case strings.Contains(model, "gpt-6.2-sol"):
		return 2.0, 10.0, true
	// gpt-6.1-sol (GA 29/Set/2026): $2/$10 como o 6-Sol, mas cached input
	// a $0,10 (5%) — caso próprio no getCachePricing. Cobre o id do
	// Bedrock (openai.gpt-6.1-sol) e o slug do OpenRouter.
	case strings.Contains(model, "gpt-6.1-sol"):
		return 2.0, 10.0, true
	// gpt-6.1-terra (26/Out/2026): $1/$5, cached input a $0,05 (5%) e
	// cache write a $1,25 — mesmo caso do 6.1-Sol no getCachePricing.
	// Cobre o id do Bedrock (openai.gpt-6.1-terra) e os slugs do
	// OpenRouter e do Copilot.
	case strings.Contains(model, "gpt-6.1-terra"):
		return 1.0, 5.0, true
	// gpt-6-sol / gpt-6-luna (GA 22/Set/2026, developers.openai.com/api/
	// docs/pricing): $2/$10 e $0,10/$0,50 no tier curto; acima de 272K de
	// input, 2x no input e 1,5x no output (LongContextMultipliers).
	// Cobrem também os ids do Bedrock (openai.gpt-6-sol/-luna)
	// e os slugs do OpenRouter. Cache: coluna própria a 1,25x/10% — o
	// caso "gpt-6" do getCachePricing já pega os dois.
	case strings.Contains(model, "gpt-6-sol"):
		return 2.0, 10.0, true
	case strings.Contains(model, "gpt-6-luna"):
		return 0.10, 0.50, true
	// gpt-5.6 (Jul 2026): preços de lista da API por tier
	// (developers.openai.com/api/docs/pricing, Set/2026): terra e luna
	// desde o corte de 30/Jul; Sol ficou em promoção a $4/$20 de 21/Ago
	// a 30/Nov/2026 e voltou ao preço de lista $5/$30. O caso genérico
	// "gpt-5.6" cobre o alias de família (que o catálogo resolve para
	// Sol) e precisa vir depois dos tiers específicos. O surcharge de
	// long-context (>272K input = 2×/1,5×) é aplicado por chamada pelo
	// LongContextMultipliers. Os mesmos casos cobrem os
	// ids do Bedrock (global.openai.gpt-5.6-*), que a AWS cobra igual no
	// endpoint global.
	case strings.Contains(model, "gpt-5.6-terra"):
		return 2.0, 12.0, true
	case strings.Contains(model, "gpt-5.6-luna"):
		return 0.20, 1.20, true
	case strings.Contains(model, "gpt-5.6"):
		// Sol is back at $5/$30: the $4/$20 promotion that started Aug 21
		// ended Nov 30 2026 (developers.openai.com/api/docs/pricing, read
		// Dec 22 2026). OpenRouter and the Bedrock global profile (AWS
		// price list, same day) charge the same.
		return 5.0, 30.0, true
	}
	return 0, 0, false
}

// openAIPricing covers both the GPT-* and o-* reasoning families. Ordering
// matters: more specific tags ("gpt-4o-mini") must come before their parents
// ("gpt-4o"). The current generation (GPT-6, 5.6) lives in
// openAIFrontierPricing, checked first.
func openAIPricing(model string) (float64, float64, bool) {
	if in, out, ok := openAIFrontierPricing(model); ok {
		return in, out, true
	}
	switch {
	// gpt-5.5 … gpt-5 (developers.openai.com/api/docs/pricing, Set/2026).
	// Antes desta tabela todo id 5.x abaixo do 5.6 caía em "desconhecido"
	// e o /cost reportava zero. Pro/mini/nano específicos antes do tier
	// base de cada geração; "gpt-5.1" compartilha a tarifa do gpt-5.
	case strings.Contains(model, "gpt-5.5-pro"):
		return 30.0, 180.0, true
	case strings.Contains(model, "gpt-5.5"):
		return 5.0, 30.0, true
	case strings.Contains(model, "gpt-5.4-pro"):
		return 30.0, 180.0, true
	case strings.Contains(model, "gpt-5.4-mini"):
		return 0.75, 4.50, true
	case strings.Contains(model, "gpt-5.4-nano"):
		return 0.20, 1.25, true
	case strings.Contains(model, "gpt-5.4"):
		return 2.50, 15.0, true
	case strings.Contains(model, "gpt-5.3-codex"):
		return 1.75, 14.0, true
	case strings.Contains(model, "gpt-5.2-pro"):
		return 21.0, 168.0, true
	case strings.Contains(model, "gpt-5.2"):
		return 1.75, 14.0, true
	case strings.Contains(model, "gpt-5-pro"):
		return 15.0, 120.0, true
	case strings.Contains(model, "gpt-5-mini"):
		return 0.25, 2.0, true
	case strings.Contains(model, "gpt-5-nano"):
		return 0.05, 0.40, true
	case strings.Contains(model, "gpt-5.1"), strings.Contains(model, "gpt-5"):
		return 1.25, 10.0, true
	case strings.Contains(model, "gpt-4o-mini"):
		return 0.15, 0.60, true
	case strings.Contains(model, "gpt-4o"):
		return 2.50, 10.0, true
	case strings.Contains(model, "gpt-4-turbo"):
		return 10.0, 30.0, true
	case strings.Contains(model, "gpt-4.1-mini"):
		// $0.40/$1.60 (developers.openai.com/api/docs/pricing). It had no
		// case of its own and billed as gpt-4.1, five times its price.
		return 0.40, 1.60, true
	case strings.Contains(model, "gpt-4.1"):
		return 2.0, 8.0, true
	case strings.Contains(model, "gpt-4"):
		return 30.0, 60.0, true
	case strings.Contains(model, "gpt-3.5"):
		return 0.50, 1.50, true
	case strings.Contains(model, "o3-mini"), strings.Contains(model, "o4-mini"):
		return 1.10, 4.40, true
	case strings.Contains(model, "o3"):
		return 10.0, 40.0, true
	case strings.Contains(model, "o1-mini"):
		return 3.0, 12.0, true
	case strings.Contains(model, "o1"):
		return 15.0, 60.0, true
	}
	return 0, 0, false
}

// googlePricing cobre as gerações Gemini 3.x/2.x/1.5 (ai.google.dev
// pricing, Aug 2026). Ordering: tags específicas antes das genéricas —
// "gemini-3" (Pro/preview) por último no bloco 3.x porque é substring de
// todos os ids 3.x; "gemini-2.5-flash-lite" antes de "gemini-2.5-flash".
// 3.8/3.7/3.6-flash: preço com data de virada (geminiFlashRates).
func googlePricing(model string) (float64, float64, bool) {
	switch {
	case strings.Contains(model, "gemini-4-neon"):
		// Gemini 4 Neon (GA Nov 18 2026): $3/$15, output including
		// thinking; no dated step and no >200K tier (aistudio.google.com/
		// docs/pricing, Nov 2026).
		return 3.0, 15.0, true
	case strings.Contains(model, "gemini-4-hydrogen"), strings.Contains(model, "gemini-helium"),
		strings.Contains(model, "gemini-4-helium"):
		// Gemini Helium (GA Dec 18 2026) is listed at Hydrogen's price in
		// every tier (aistudio.google.com/docs/pricing, Dec 2026).
		// Gemini 4 Hydrogen (GA Nov 12 2026): $1.50/$7.50, same page.
		return 1.50, 7.50, true
	case strings.Contains(model, "gemini-4-argon"), strings.Contains(model, "gemini-4-carbon"):
		// Carbon (GA Nov 10 2026) is listed at Argon's price in every
		// tier, with the same Dec 1 2026 step (aistudio.google.com/docs/
		// pricing, Nov 2026).
		in, out := geminiArgonRates(now())
		return in, out, true
	case strings.Contains(model, "gemini-3.8-flash"), strings.Contains(model, "gemini-3.7-flash"),
		strings.Contains(model, "gemini-3.6-flash"):
		// 3.8-flash (GA 02/Set/2026) entrou no mesmo tier; 3.7-flash é
		// roteado pelo Google para o 3.8 e cobra igual.
		in, out := geminiFlashRates(now())
		return in, out, true
	case strings.Contains(model, "gemini-3.5-flash-lite"):
		return 0.30, 2.50, true
	case strings.Contains(model, "gemini-3.5-flash"):
		// Deprecated: Google routes the id to gemini-3.6-flash (changelog,
		// Oct 8 2026) and no longer publishes a price for it, so it bills
		// at the model that answers. The $1.50/$9 it launched at is gone.
		in, out := geminiFlashRates(now())
		return in, out, true
	case strings.Contains(model, "gemini-3.1-pro"):
		return 2.0, 12.0, true
	case strings.Contains(model, "gemini-3.1-flash-lite"):
		return 0.25, 1.50, true
	case strings.Contains(model, "gemini-3-flash"):
		return 0.50, 3.0, true
	case strings.Contains(model, "gemini-3"):
		// gemini-3 / gemini-3-pro(-preview) — mesmo tier do 3.1 Pro.
		return 2.0, 12.0, true
	case strings.Contains(model, "gemini-2.5-pro"):
		// Deprecated: since Dec 1 2026 the id routes to gemini-3.8-flash
		// and is "billed at Gemini 3.8 Flash rates" (aistudio.google.com/
		// docs/models/gemini-2.5-pro), with no long-context tier. The
		// $1.25/$10 list price it had is no longer charged.
		in, out := geminiFlashRates(now())
		return in, out, true
	case strings.Contains(model, "gemini-2.5-flash-lite"):
		return 0.10, 0.40, true
	case strings.Contains(model, "gemini-2.5-flash"):
		return 0.30, 2.50, true
	case strings.Contains(model, "gemini-2.0"):
		return 0.075, 0.30, true
	case strings.Contains(model, "gemini-1.5-pro"):
		return 1.25, 5.0, true
	case strings.Contains(model, "gemini-1.5-flash"):
		return 0.075, 0.30, true
	}
	return 0, 0, false
}

// grokPricing cobre a geração 2026 (docs.x.ai/docs/pricing, Aug 2026).
// A xAI cobra por tier de prompt (<200K / ≥200K); cost_tracker modela um
// único tier, então usamos o tier base (<200K) — consistente com o
// tratamento de long-context da OpenAI acima. Específicos antes do
// genérico "grok".
func grokPricing(model string) (float64, float64, bool) {
	switch {
	case strings.Contains(model, "grok-4.7"), strings.Contains(model, "grok-4.6"), strings.Contains(model, "grok-4.5"):
		// grok-4.7 (21/Set/2026) mantém o tier $2/$6 (<200K de prompt;
		// a partir de 200K a xAI dobra — LongContextMultipliers).
		return 2.0, 6.0, true
	case strings.Contains(model, "grok-4.3"), strings.Contains(model, "grok-4.20"):
		return 1.25, 2.50, true
	case strings.Contains(model, "grok-build"), strings.Contains(model, "grok-code-fast"):
		// grok-code-fast-1 became an alias of grok-build-0.1 on May 15 2026.
		return 1.0, 2.0, true
	case strings.Contains(model, "grok-3"), strings.Contains(model, "grok-4-"):
		// Retired May 15 2026 (grok-3, grok-3-mini, grok-4-0709,
		// grok-4-fast-*, grok-4-1-fast-*): xAI keeps the slugs alive but
		// redirects them to grok-4.3 and bills grok-4.3 rates
		// (docs.x.ai/developers/migration/may-15-retirement).
		return 1.25, 2.50, true
	case strings.Contains(model, "grok-2"):
		return 2.0, 10.0, true
	case strings.Contains(model, "grok"):
		return 5.0, 15.0, true
	}
	return 0, 0, false
}

// zaiPricing covers Z.AI's GLM-5 family. Public list prices (docs.z.ai,
// Aug 2026): GLM-5.3/GLM-5.2 $1.40/$4.40, GLM-5.3-Flash $0.15/$0.50
// (list price; launch promo até 09/set/2026 não é refletida para não
// sub-reportar), GLM-5 $1.00/$3.20 per MTok. Ordering matters: the
// "-flash" tag must win before "glm-5.3", and the specific "glm-5.x"
// tags before the bare "glm-5" prefix. GLM-4.x and other Z.AI ids fall
// through to the conservative flat rate in providerFallbackPricing.
func zaiPricing(model string) (float64, float64, bool) {
	switch {
	case strings.Contains(model, "glm-5.3-flashx"), strings.Contains(model, "glm-5-3-flashx"):
		// GLM-5.3-FlashX (18/Set/2026): tier de alta velocidade da Flash,
		// $0.37/$1.25 — antes da Flash, que é prefixo do id.
		return 0.37, 1.25, true
	case strings.Contains(model, "glm-5.3-flash"), strings.Contains(model, "glm-5-3-flash"):
		return 0.15, 0.50, true
	case strings.Contains(model, "glm-5.4"), strings.Contains(model, "glm-5-4"):
		// GLM-5.4 (docs.z.ai pricing, Dec 2026): GLM-5.3's price.
		return 1.40, 4.40, true
	case strings.Contains(model, "glm-5.3"), strings.Contains(model, "glm-5-3"):
		return 1.40, 4.40, true
	case strings.Contains(model, "glm-5.2"), strings.Contains(model, "glm-5-2"):
		return 1.40, 4.40, true
	case strings.Contains(model, "glm-5.1"), strings.Contains(model, "glm-5-1"):
		// GLM-5.1: mesmo tier da 5.2 no pricing oficial (docs.z.ai).
		return 1.40, 4.40, true
	case strings.Contains(model, "glm-5-turbo"), strings.Contains(model, "glm-5v-turbo"):
		return 1.20, 4.00, true
	case strings.Contains(model, "glm-5"):
		return 1.00, 3.20, true
	// GLM-4.x list prices (docs.z.ai/guides/overview/pricing, Set/2026).
	// Variantes "-flash" são gratuitas (known=true com tarifa zero, como
	// Ollama); "-flashx" e "-air/-airx/-x" têm tier próprio e precisam
	// vir antes do id base da geração, que é prefixo delas.
	case strings.Contains(model, "glm-4.7-flashx"):
		return 0.07, 0.40, true
	case strings.Contains(model, "glm-4.7-flash"), strings.Contains(model, "glm-4.5-flash"),
		strings.Contains(model, "glm-4.6v-flash") && !strings.Contains(model, "flashx"):
		return 0, 0, true
	case strings.Contains(model, "glm-4.6v-flashx"):
		return 0.04, 0.40, true
	case strings.Contains(model, "glm-4.6v"):
		return 0.30, 0.90, true
	case strings.Contains(model, "glm-4.5-airx"):
		return 1.10, 4.50, true
	case strings.Contains(model, "glm-4.5-air"):
		return 0.20, 1.10, true
	case strings.Contains(model, "glm-4.5-x"):
		return 2.20, 8.90, true
	case strings.Contains(model, "glm-4.5v"):
		return 0.60, 1.80, true
	case strings.Contains(model, "glm-4.7"), strings.Contains(model, "glm-4.6"), strings.Contains(model, "glm-4.5"):
		return 0.60, 2.20, true
	}
	return 0, 0, false
}

// deepseekPricing — geração V4 (api-docs.deepseek.com, Aug 2026). A
// DeepSeek cobra peak/off-peak (off-peak = metade); cost_tracker usa o
// preço de pico para não sub-reportar. V4 específicos antes dos legados.
// "deepseek-reasoner" é o alias de API do R1 — mesma tarifa.
func deepseekPricing(model string) (float64, float64, bool) {
	switch {
	case strings.Contains(model, "deepseek-flash"):
		// DeepSeek-Flash as MiniMax serves it (DeepSeek V4.1 Flash,
		// platform.minimax.io pricing-paygo, Dec 2026): $0.30/$1.20 at
		// peak hours, half off-peak.
		return 0.30, 1.20, true
	case strings.Contains(model, "deepseek-v4-pro"):
		return 1.32, 3.96, true
	case strings.Contains(model, "deepseek-v4"):
		// deepseek-v4-flash e futuros ids v4 sem tier próprio.
		return 0.44, 1.32, true
	case strings.Contains(model, "deepseek-r1"), strings.Contains(model, "deepseek-reasoner"):
		return 0.55, 2.19, true
	case strings.Contains(model, "deepseek"):
		return 0.27, 1.10, true
	}
	return 0, 0, false
}

// overriddenPricing resolves a CHATCLI_MODEL_PRICING entry for
// provider+model: the exact id first, then the catalog id an alias or
// variant resolves to (so "DEVIN:claude-opus-5=5/25" also prices
// claude-opus-5-xhigh), then the provider's wildcard.
func overriddenPricing(provider, model string) (float64, float64, bool) {
	if r, ok := LookupOverride(provider, model); ok {
		return r.InputPerMTok, r.OutputPerMTok, true
	}
	if meta, ok := catalog.Resolve(provider, model); ok && !strings.EqualFold(meta.ID, model) {
		if r, ok := LookupOverride(provider, meta.ID); ok {
			return r.InputPerMTok, r.OutputPerMTok, true
		}
	}
	return 0, 0, false
}

// devinListedPricing returns the per-account rate the Devin CLI reported
// for model (exact id first, then the catalog family a variant or alias
// resolves to, so "opus" or an unlisted reasoning suffix still price at
// the family rate). ok=false when the account listing never ran.
func devinListedPricing(model string) (float64, float64, bool) {
	if r, ok := Lookup(catalog.ProviderDevin, model); ok {
		return r.InputPerMTok, r.OutputPerMTok, true
	}
	if meta, ok := catalog.Resolve(catalog.ProviderDevin, model); ok && !strings.EqualFold(meta.ID, model) {
		if r, ok := Lookup(catalog.ProviderDevin, meta.ID); ok {
			return r.InputPerMTok, r.OutputPerMTok, true
		}
	}
	return 0, 0, false
}

// providerFallbackPricing handles families whose model IDs are ambiguous
// or where the provider name is the most reliable signal (proprietary
// wrappers like Copilot, local backends like Ollama). The known flag is
// true for every explicit case — including the deliberately-zero backends
// (Ollama/StackSpot/Devin, unmetered from ChatCLI's viewpoint) — and false
// only on the final fallthrough, where the model is genuinely unpriced.
//
// Moonshot (Kimi) — kimi-k3 public list price as of 2026-07 is $3.00/M
// input (cache miss; cache hit is $0.30/M) and $15.00/M output — priced
// well above the K2 line, so it gets its own case BEFORE the generic kimi
// match (specific beats generic, same ordering rule as claudePricing).
// kimi-k2.6 as of 2026-05 is $0.95/M input (cache miss) and $4.00/M
// output; cache-hit input is $0.16/M but cost_tracker only models a
// single tier — we charge the miss price so accounting stays
// conservative. Retired ids (kimi-k2.5, moonshot-v1-*) keep this
// tier so old session logs still price instead of reporting zero.
func providerFallbackPricing(provider, model string) (float64, float64, bool) {
	switch {
	case strings.Contains(model, "minimax-m4-highspeed"):
		// MiniMax-M4-Highspeed (pricing-paygo, Dec 2026): $1.60/$6.20,
		// twice M4. Before M4, which is its prefix.
		return 1.60, 6.20, true
	case strings.Contains(model, "minimax-m4"):
		// MiniMax-M4 (pricing-paygo, Dec 2026): flat $0.80/$3.10, no
		// long-context tier. Covers the OpenRouter slug.
		return 0.80, 3.10, true
	case strings.Contains(model, "minimax-m3.1-flash"):
		// MiniMax-M3.1-Flash (pricing-paygo, Nov 2026): flat $0.15/$0.60,
		// no long-context tier. Before M3, which is its prefix.
		return 0.15, 0.60, true
	case strings.Contains(model, "minimax-m3"):
		// MiniMax-M3 (platform.minimax.io pricing-paygo, Set/2026): $0.30/
		// $1.20 até 512K de contexto (2x acima — LongContextMultipliers), cache read
		// $0.06. Específico antes do genérico da família.
		return 0.30, 1.20, true
	case strings.Contains(model, "minimax-m2.7-highspeed"):
		// M2.7-highspeed (pricing-paygo, Oct 2026): $0.60/$2.40 — before
		// M2.7, which is its prefix.
		return 0.60, 2.40, true
	case strings.Contains(model, "minimax-m2.7"):
		// M2.7: $0.30/$1.20 on the official pay-as-you-go page (it used to
		// fall into the $0.20/$1.10 family fallback below).
		return 0.30, 1.20, true
	case strings.Contains(model, "minimax"), strings.Contains(provider, "minimax"):
		return 0.20, 1.10, true
	case strings.Contains(provider, "zai"), strings.Contains(model, "glm"):
		return 0.50, 0.50, true
	case strings.Contains(model, "kimi-k3.1-pro-highspeed"), strings.Contains(model, "moonshotai.kimi-k3.1"):
		// Kimi K3.1 Pro highspeed: $4/$20 (platform.kimi.ai/docs/pricing/
		// chat, Nov 2026). Bedrock serves only this variant, as
		// moonshotai.kimi-k3.1, at the same rate on the global profile.
		// Before the K3.1 Pro and K3 cases, both substrings of these ids.
		return 4.00, 20.00, true
	case strings.Contains(model, "kimi-k3.1"):
		// Kimi K3.1 Pro: $2/$10 — cheaper than K3. Before "kimi-k3".
		return 2.00, 10.00, true
	case strings.Contains(model, "kimi-k3"):
		// Contains, not HasPrefix: the Bedrock id is
		// global.moonshotai.kimi-k3 (same $3/$15 on the global profile).
		return 3.00, 15.00, true
	case strings.Contains(model, "kimi-k2.7-code-highspeed"):
		// K2.7 Code highspeed (platform.kimi.ai pricing, Aug 2026): 2× o
		// tier padrão K2.x — specific beats generic, senão o match "kimi"
		// abaixo cobraria a metade.
		return 1.90, 8.00, true
	case strings.Contains(provider, "moonshot"), strings.HasPrefix(model, "kimi"), strings.HasPrefix(model, "moonshot"):
		// Cobre também kimi-k2.7-code ($0.95/$4.00 — mesmo tier do K2.6).
		return 0.95, 4.00, true
	case strings.Contains(provider, "copilot"):
		// GitHub Copilot is a subscription: requests debit the plan's
		// premium-request allowance, not a per-token invoice. Known-zero
		// like Devin/Ollama/StackSpot; /cost labels it as such.
		return 0, 0, true
	case strings.Contains(provider, "openrouter"):
		return getOpenRouterModelPricing(model)
	case strings.Contains(provider, "ollama"), strings.Contains(provider, "stackspot"),
		strings.Contains(provider, "devin"):
		// Devin CLI sem listagem da conta: tarifa desconhecida mas
		// "conhecida-zero", como Ollama/StackSpot (o ramo DEVIN acima já
		// devolveu a tarifa listada quando ela existe).
		return 0, 0, true
	}
	return 0, 0, false
}

// novaPricing prices the Amazon Nova family on Bedrock (on-demand, us-east-1
// list prices per 1M tokens: Micro $0.035/$0.14, Lite $0.06/$0.24, Pro
// $0.80/$3.20, Premier $2.50/$12.50). Nova 2 generations are reported as
// unpriced until their list price is verified — never a guess.
func novaPricing(model string) (float64, float64, bool) {
	if !strings.Contains(model, "nova") {
		return 0, 0, false
	}
	switch {
	case strings.Contains(model, "nova-2"):
		return 0, 0, false
	case strings.Contains(model, "nova-micro"):
		return 0.035, 0.14, true
	case strings.Contains(model, "nova-lite"):
		return 0.06, 0.24, true
	case strings.Contains(model, "nova-pro"):
		return 0.80, 3.20, true
	case strings.Contains(model, "nova-premier"):
		return 2.50, 12.50, true
	}
	return 0, 0, false
}

// CacheRates returns the cache write and cache read price of
// provider+model in USD per million tokens. Rates follow each provider's
// published discount over the model's input price; families without a
// distinct published cache rate return zero (their cache reads are then
// billed at the plain input price, because RecordCost's subset carve-out
// is a no-op when the read rate is zero).
func CacheRates(provider, model string) (cacheWritePerMTok, cacheReadPerMTok float64) {
	return getCachePricing(provider, model)
}

// getCachePricing is CacheRates.
func getCachePricing(provider, model string) (cacheWriteCost, cacheReadCost float64) {
	model = strings.ToLower(model)
	inputCost, _, known := lookupModelPricing(provider, model)
	if !known || inputCost <= 0 {
		return 0, 0
	}

	switch {
	case strings.Contains(model, "fable-5-1"), strings.Contains(model, "fable-5.1"),
		strings.Contains(model, "fable-5-2"), strings.Contains(model, "fable-5.2"),
		strings.Contains(model, "mythos-5-1"), strings.Contains(model, "mythos-5.1"),
		strings.Contains(model, "mythos-5-2"), strings.Contains(model, "mythos-5.2"):
		// Mythos 5.1 and 5.2 share the 2.5% read rate of their Fable
		// siblings; Mythos 5, like Fable 5, stays on the generic 10%.
		// Fable 5.1 and 5.2: cache reads at 2.5% of input — $0.25 on the
		// $10 of 5.1, $0.20 on the $8 of 5.2 (platform.claude.com/docs/en/
		// about-claude/pricing); writes keep the 1.25x rule ($12.50 / $10). Must precede the generic
		// Claude case, which would bill reads at 10% ($1).
		return inputCost * 1.25, inputCost * 0.025
	case strings.Contains(model, "opus-5-5"), strings.Contains(model, "opus-5.5"),
		strings.Contains(model, "sonnet-5-5"), strings.Contains(model, "sonnet-5.5"),
		strings.Contains(model, "opus-5-6"), strings.Contains(model, "opus-5.6"),
		strings.Contains(model, "sonnet-5-6"), strings.Contains(model, "sonnet-5.6"):
		// Opus 5.6 and Sonnet 5.6 (Dec 21 2026) keep the same 5%.
		// Opus 5.5 and Sonnet 5.5: cache reads at 5% of input — $0.20 on
		// the $4 Opus, $0.10 on the $2 Sonnet (platform.claude.com/docs/en/
		// about-claude/pricing, footnote 2); writes keep the 1.25x rule.
		// Must precede the generic Claude case, which would bill reads at
		// 10%. Sonnet 5 itself stays on the generic 10% ($0.20).
		return inputCost * 1.25, inputCost * 0.05
	case strings.Contains(model, "claude"):
		// Anthropic: write = 1.25x input, read = 0.1x input.
		return inputCost * 1.25, inputCost * 0.10
	case strings.Contains(model, "grok"):
		// xAI (docs.x.ai/developers/pricing, Set/2026): cached input
		// $0.50 em grok-4.7/4.6 (25% do input), $0.30 em grok-4.5 (15%),
		// $0.20 nos demais (16% de $1.25). Sem surcharge de escrita.
		switch {
		case strings.Contains(model, "grok-4.7"), strings.Contains(model, "grok-4.6"):
			return 0, inputCost * 0.25
		case strings.Contains(model, "grok-4.5"):
			return 0, inputCost * 0.15
		}
		return 0, inputCost * 0.16
	case strings.Contains(model, "gemini-4-argon"), strings.Contains(model, "gemini-4-carbon"),
		strings.Contains(model, "gemini-4-hydrogen"), strings.Contains(model, "gemini-4-neon"),
		strings.Contains(model, "gemini-helium"), strings.Contains(model, "gemini-4-helium"):
		// Helium bills cached input at Hydrogen's 5% ($0.075).
		// Hydrogen and Neon bill cached input at the same 5% — $0.075 on
		// $1.50, $0.15 on $3.
		// Gemini 4 Argon and Carbon: implicit caching only, cached input at 5% of
		// input — $0.10 on the $2 introductory price, $0.20 on $4 from
		// Dec 1 2026 (ai.google.dev/gemini-api/docs/pricing, Oct 2026).
		// Must precede the generic Gemini case, which bills reads at 10%.
		return inputCost * gemini4CacheWriteMultiplier(now()), inputCost * 0.05
	case strings.Contains(model, "gemini"):
		// Google context caching (implicit or explicit): cached reads at
		// 10% of input across the 2.5/3.x families
		// (ai.google.dev/gemini-api/docs/pricing, Sep/2026). Explicit
		// resources add storage per token-hour, priced separately from
		// lifecycle events (cli/cost_cache_resources.go).
		return 0, inputCost * 0.10
	case strings.Contains(model, "gpt"), strings.Contains(model, "o1"),
		strings.Contains(model, "o3"), strings.Contains(model, "o4"):
		return openAICacheRates(model, inputCost)
	case strings.Contains(model, "deepseek-flash"):
		// MiniMax's DeepSeek-Flash: cache read $0.006 on $0.30 = 2%.
		return 0, inputCost * 0.02
	case strings.Contains(model, "deepseek"):
		// DeepSeek cache hit ≈ 25% of the miss price.
		return 0, inputCost * 0.25
	case strings.Contains(model, "moonshotai.kimi-k3.1"):
		// Bedrock's Kimi K3.1 Pro highspeed: cache read $0.20 on $4 = 5%,
		// cache write $5 = 1.25x (model card, Nov 2026).
		return inputCost * 1.25, inputCost * 0.05
	case strings.Contains(model, "kimi-k3.1-pro-highspeed"):
		// First-party highspeed: cached input stays at $0.20 on the $4
		// price = 5%; a 5-minute write costs the plain input price.
		return 0, inputCost * 0.05
	case strings.Contains(model, "kimi-k3"):
		// Kimi K3.1 Pro: cache hit $0.20 on $2 — the same 10% as K3.
		// Kimi K3: cache hit $0.30 on the $3 miss price = 10% (platform.
		// kimi.ai/docs/pricing/chat, Oct 2026; the Bedrock card bills the
		// same ratio). Writes cost the plain input price ($3, 5-min TTL),
		// which is what an unpriced write already bills.
		return 0, inputCost * 0.10
	case strings.Contains(model, "kimi-k2.7-code"):
		// K2.7 Code and its highspeed tier: hit $0.19/$0.38 on $0.95/$1.90
		// = 20% of input.
		return 0, inputCost * 0.20
	case strings.Contains(model, "kimi"), strings.Contains(model, "moonshot"):
		// Moonshot cache hit ($0.16/M vs $0.95/M miss) ≈ 17% of input.
		return 0, inputCost * 0.17
	case strings.Contains(model, "glm"):
		// Z.AI publishes cached input per model (docs.z.ai/guides/overview/
		// pricing, Dec 2026) — absolute rates, not one ratio. Ids without
		// a published cache price (the turbo tiers) bill cached tokens at
		// the input price, as before.
		return 0, zaiCacheReadPerMTok(model)
	case strings.Contains(model, "minimax-m4"):
		// MiniMax-M4 and M4-Highspeed: cache read $0.05 on $0.80 and
		// $0.10 on $1.60 = 6.25%.
		return 0, inputCost * 0.0625
	case strings.Contains(model, "minimax-m2.7-highspeed"), strings.Contains(model, "minimax-m3.1-flash"):
		// MiniMax pay-as-you-go (platform.minimax.io pricing-paygo, Nov
		// 2026): cache read at 10% of input — $0.06 on the $0.60 M2.7
		// highspeed, $0.015 on the $0.15 M3.1 Flash. Before the M3 case,
		// a prefix of the M3.1 id.
		return 0, inputCost * 0.10
	case strings.Contains(model, "minimax-m3"), strings.Contains(model, "minimax-m2.7"):
		// MiniMax-M3 and M2.7: cache read $0.06 on $0.30 = 20%.
		return 0, inputCost * 0.20
	}
	return 0, 0
}

// openAICacheRates is the cache write and cached-input price of an OpenAI
// model, from the cached-input column of developers.openai.com/api/docs/
// pricing (read Dec 22 2026; OpenRouter's mirror of the same models gives
// the same figures). Specific generations first: every id below is a
// prefix or substring of an older, costlier rule.
//
//   - gpt-6.1, 6.2 and 6.3: cached input 5% of input, 30-minute cache write
//     1.25x ($0.40 and $10 on the $8 Astra).
//   - gpt-6-astra/-sol/-luna and the 5.6 tiers: cached input 10%, write
//     1.25x. The write stays inert while OpenAI's usage reports no cache
//     creation tokens.
//   - gpt-5.5-pro and gpt-5.2-pro: no cached-input price is listed, so a
//     cached token bills as input.
//   - gpt-5.5 down to gpt-5.1, mini, nano and codex included: 10%, no write
//     fee. They used to fall into the 50% rule of the GPT-4o era, five
//     times the real rate.
//   - gpt-4.1 and gpt-4.1-mini: 25% ($0.50 on $2, $0.10 on $0.40).
//   - everything older (gpt-4o, the o-series): 50%, no write fee.
func openAICacheRates(model string, inputCost float64) (write, read float64) {
	switch {
	case strings.Contains(model, "gpt-6.1"), strings.Contains(model, "gpt-6.2"),
		strings.Contains(model, "gpt-6.3"):
		return inputCost * 1.25, inputCost * 0.05
	case strings.Contains(model, "gpt-6"), strings.Contains(model, "gpt-5.6"):
		return inputCost * 1.25, inputCost * 0.10
	case strings.Contains(model, "gpt-5") && strings.Contains(model, "-pro"):
		return 0, inputCost
	case strings.Contains(model, "gpt-5"):
		return 0, inputCost * 0.10
	case strings.Contains(model, "gpt-4.1"):
		return 0, inputCost * 0.25
	}
	return 0, inputCost * 0.50
}

// zaiCacheReadPerMTok is Z.AI's published cached-input price; 0 when the
// pricing page lists none. Specific tags first: "glm-5.3-flash" is a
// prefix of "-flashx", "glm-5.3" of both, "glm-5" of every 5.x.
func zaiCacheReadPerMTok(model string) float64 {
	switch {
	case strings.Contains(model, "glm-5.3-flashx"), strings.Contains(model, "glm-5-3-flashx"):
		return 0.075
	case strings.Contains(model, "glm-5.3-flash"), strings.Contains(model, "glm-5-3-flash"):
		return 0.03
	case strings.Contains(model, "glm-5.4"), strings.Contains(model, "glm-5-4"),
		strings.Contains(model, "glm-5.3"), strings.Contains(model, "glm-5-3"),
		strings.Contains(model, "glm-5.2"), strings.Contains(model, "glm-5-2"),
		strings.Contains(model, "glm-5.1"), strings.Contains(model, "glm-5-1"):
		return 0.26
	case strings.Contains(model, "turbo"):
		return 0
	case strings.Contains(model, "glm-5"):
		return 0.20
	}
	return zai4CacheReadPerMTok(model)
}

// zai4CacheReadPerMTok is the cached-input price of the GLM-4.x ids
// (docs.z.ai/guides/overview/pricing, read Dec 22 2026). GLM-4.6 and
// GLM-4.5 list $0.11 like GLM-4.7; they used to be billed no cache
// discount at all. The free Flash ids have none. Specific tags first: the
// "-flashx", "-airx", "-air", "-x" and "v" ids extend the base ones.
func zai4CacheReadPerMTok(model string) float64 {
	switch {
	case strings.Contains(model, "glm-4.6v-flashx"):
		return 0.004
	case strings.Contains(model, "glm-4.7-flashx"):
		return 0.01
	case strings.Contains(model, "flash"):
		return 0
	case strings.Contains(model, "glm-4.6v"):
		return 0.05
	case strings.Contains(model, "glm-4.5-airx"):
		return 0.22
	case strings.Contains(model, "glm-4.5-air"):
		return 0.03
	case strings.Contains(model, "glm-4.5-x"):
		return 0.45
	case strings.Contains(model, "glm-4.7"), strings.Contains(model, "glm-4.6"),
		strings.Contains(model, "glm-4.5"):
		return 0.11
	}
	return 0
}

// getOpenRouterModelPricing returns pricing for models accessed via OpenRouter.
// Table-derived estimates only — when the OpenRouter response carries
// usage.cost, that actual billed amount overrides these numbers entirely.
func getOpenRouterModelPricing(model string) (inputCost, outputCost float64, known bool) {
	// OpenRouter passes through pricing from upstream providers. The known
	// flag PROPAGATES from the family lookup: a slug that matches a family
	// substring but no actual pricing entry stays "unpriced" so /cost lists
	// it instead of silently reporting it as free.
	switch {
	case strings.Contains(model, "claude"):
		return lookupModelPricing("anthropic", model)
	case strings.Contains(model, "gpt"):
		return lookupModelPricing("openai", model)
	case strings.Contains(model, "gemini"):
		return lookupModelPricing("google", model)
	case strings.Contains(model, "deepseek"):
		return lookupModelPricing("deepseek", model)
	case strings.Contains(model, "llama"):
		return 0.20, 0.20, true
	case strings.Contains(model, "mistral"):
		return 0.20, 0.60, true
	case strings.Contains(model, "qwen"):
		return 0.15, 0.15, true
	}
	return 0, 0, false
}

// CacheWrite1hPerMTok is the per-million price of a cache write with the
// 1-hour TTL, given the model's 5-minute write price. Anthropic bills it at
// 2x the input price (versus 1.25x for 5 minutes); every other family has
// no extended TTL and keeps its regular write rate.
func CacheWrite1hPerMTok(provider, model string, write5mPerMTok float64) float64 {
	return cacheWrite1hCost(provider, model, write5mPerMTok)
}

// cacheWrite1hCost is CacheWrite1hPerMTok.
func cacheWrite1hCost(provider, model string, write5m float64) float64 {
	m := strings.ToLower(model)
	if strings.Contains(m, "claude") || strings.Contains(m, "fable") || strings.Contains(strings.ToLower(provider), "claudeai") {
		if inputCost, _, known := lookupModelPricing(provider, model); known && inputCost > 0 {
			return inputCost * 2.0
		}
	}
	return write5m
}

// now is the clock dated prices are read against; tests replace it.
var now = time.Now

// geminiArgonIntroEnd is when the introductory price of Gemini 4 Argon —
// and of Carbon, which shares its price list — ends:
// Google lists it "through Nov 30, 2026" and the standard price "from Dec
// 1, 2026" (ai.google.dev/gemini-api/docs/pricing, Oct 2026). Midnight
// Pacific, the time zone Google bills the Gemini API in.
var geminiArgonIntroEnd = time.Date(2026, time.December, 1, 0, 0, 0, 0, time.FixedZone("PST", -8*60*60))

// geminiArgonRates is the Gemini 4 Argon/Carbon input and output price per million
// tokens at t: $2/$10 introductory, $4/$20 standard. Output includes
// thinking tokens; there is no long-context tier.
func geminiArgonRates(t time.Time) (in, out float64) {
	if t.Before(geminiArgonIntroEnd) {
		return 2.0, 10.0
	}
	return 4.0, 20.0
}

// gemini4CacheWriteStart is when Gemini 4 cache writes stop being free:
// "Starting January 12, 2027, cache writes on all Gemini 4 models cost
// 1.25x your service tier's base input rate" (aistudio.google.com/docs/
// changelog, Dec 11 2026). Cached reads stay at 5%. Midnight Pacific, like
// the other dated Gemini prices.
var gemini4CacheWriteStart = time.Date(2027, time.January, 12, 0, 0, 0, 0, time.FixedZone("PST", -8*60*60))

// gemini4CacheWriteMultiplier is the Gemini 4 cache write price at t, as a
// multiple of the input price: none before the start date, 1.25x from it.
// It only bills once a call reports cache creation tokens; the Gemini
// usage payload documents none yet.
func gemini4CacheWriteMultiplier(t time.Time) float64 {
	if t.Before(gemini4CacheWriteStart) {
		return 0
	}
	return 1.25
}

// geminiFlashIntroEnd is when the Gemini 3.6/3.7/3.8 Flash lower price
// ends: Google lists it "through December 31, 2026" and the standard price
// from "January 1, 2027" (ai.google.dev/gemini-api/docs/pricing, Nov 2026).
// Midnight Pacific, the time zone Google bills the Gemini API in.
var geminiFlashIntroEnd = time.Date(2027, time.January, 1, 0, 0, 0, 0, time.FixedZone("PST", -8*60*60))

// GeminiFlashIntroEnd returns when the Gemini 3.6/3.7/3.8 Flash lower
// price ends. Explicit-cache storage, priced outside this package, flips on
// the same day.
func GeminiFlashIntroEnd() time.Time { return geminiFlashIntroEnd }

// geminiFlashRates is the Gemini 3.6/3.7/3.8 Flash input and output price
// per million tokens at t: $0.75/$3.75 through 2026, $1.50/$7.50 from
// 2027. Output includes thinking tokens. Cached reads stay at 10% of input
// ($0.075, then $0.15), which the generic Gemini cache rate already gives.
func geminiFlashRates(t time.Time) (in, out float64) {
	if t.Before(geminiFlashIntroEnd) {
		return 0.75, 3.75
	}
	return 1.50, 7.50
}
