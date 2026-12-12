/*
 * ChatCLI - Command Line Interface for LLM interaction
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */
package utils

import (
	"bytes"
	"fmt"
	"io"
	"net/url"
	"os"
	"regexp"
	"runtime"
	"strconv"
	"strings"

	"github.com/diillson/chatcli/version"
	"go.uber.org/zap"
)

// GetEnvOrDefault retorna o valor da variável de ambiente ou um valor padrão se não estiver definida
func GetEnvOrDefault(key, defaultValue string) string {
	value := os.Getenv(key)
	if value == "" {
		return defaultValue
	}
	return value
}

// IsCustomEndpoint reporta se uma URL de API resolvida aponta para um endpoint
// diferente do oficial do provider (ex.: um gateway OpenAI-compatible).
// Variações cosméticas da URL oficial (esquema, barra final, path alternativo
// no mesmo host) NÃO contam como custom — apenas host diferente conta.
func IsCustomEndpoint(resolvedURL, officialURL string) bool {
	if resolvedURL == officialURL {
		return false
	}
	ru, errResolved := url.Parse(resolvedURL)
	ou, errOfficial := url.Parse(officialURL)
	if errResolved != nil || errOfficial != nil {
		return true
	}
	return !strings.EqualFold(ru.Hostname(), ou.Hostname())
}

// GetEnvVariablesSanitized retorna variáveis de ambiente com valores sensíveis redigidos.
func GetEnvVariablesSanitized() string {
	env := os.Environ()
	var b strings.Builder
	for _, kv := range env {
		// kv = "KEY=VALUE"
		parts := strings.SplitN(kv, "=", 2)
		if len(parts) != 2 {
			continue
		}
		k := parts[0]
		v := parts[1]

		if isSensitiveEnvKey(k) {
			b.WriteString(k)
			b.WriteString("=[REDACTED]\n")
			continue
		}
		// também sanitiza valor por regex (fallback)
		b.WriteString(k)
		b.WriteString("=")
		b.WriteString(maskSensitiveInText(v))
		b.WriteString("\n")
	}
	return b.String()
}

func isSensitiveEnvKey(key string) bool {
	k := strings.ToUpper(key)
	// lista de padrões comuns
	sensitiveSubstr := []string{
		"KEY", "TOKEN", "SECRET", "PASSWORD", "API_KEY", "ACCESS_TOKEN", "REFRESH_TOKEN", "CLIENT_SECRET", "CLIENT_KEY", "AUTH",
	}
	for _, s := range sensitiveSubstr {
		if strings.Contains(k, s) {
			return true
		}
	}

	// nomes exatos conhecidos
	exact := map[string]bool{
		"OPENAI_API_KEY":    true,
		"ANTHROPIC_API_KEY": true,
		"GOOGLEAI_API_KEY":  true,
		"CLIENT_SECRET":     true,
		"CLIENT_KEY":        true,
	}
	return exact[k]
}

// SanitizeSensitiveText remove/mascara tokens em qualquer texto antes de ir para histórico/LLM
func SanitizeSensitiveText(s string) string {
	return maskSensitiveInText(s)
}

// maskSensitiveInText aplica regex para esconder padrões comuns de segredos

// sensitiveTextPatterns is compiled once: SanitizeSensitiveText runs on
// every tool output and attachment on the LLM path, and recompiling
// fifteen regexes per call was pure overhead.
var sensitiveTextPatterns = []struct {
	re   *regexp.Regexp
	repl string
}{
	// Chaves de API comuns (OpenAI, Anthropic, Stripe, etc.)
	{regexp.MustCompile(`(?i)(sk|pk)_(test|live)_[a-zA-Z0-9]{20,}`), "[REDACTED_API_KEY]"},
	{regexp.MustCompile(`sk-ant-[a-zA-Z0-9_-]{20,}`), "sk-ant-[REDACTED]"},
	// OpenAI project, service-account and admin keys, OpenRouter keys: a
	// hyphenated prefix followed by a base64url body.
	{regexp.MustCompile(`sk-(?:proj|svcacct|admin|or-v1)-[A-Za-z0-9_-]{20,}`), "sk-[REDACTED]"},
	{regexp.MustCompile(`sk-[a-zA-Z0-9]{20,}`), "sk-[REDACTED]"},
	// Groq keys, GitLab personal access tokens, Google OAuth access tokens
	{regexp.MustCompile(`gsk_[A-Za-z0-9]{20,}`), "gsk_[REDACTED]"},
	{regexp.MustCompile(`glpat-[A-Za-z0-9_-]{20,}`), "glpat-[REDACTED]"},
	{regexp.MustCompile(`ya29\.[A-Za-z0-9_-]{20,}`), "ya29.[REDACTED]"},
	// L3: xAI / Grok API keys
	{regexp.MustCompile(`xai-[a-zA-Z0-9]{20,}`), "xai-[REDACTED]"},
	// NVIDIA API catalog keys (build.nvidia.com)
	{regexp.MustCompile(`nvapi-[A-Za-z0-9_-]{20,}`), "nvapi-[REDACTED]"},
	// L3: StackSpot tokens (stk_ prefix)
	{regexp.MustCompile(`stk_[a-zA-Z0-9]{20,}`), "stk_[REDACTED]"},
	// L3: Mistral API keys
	{regexp.MustCompile(`(?i)mistral[_-]?[a-zA-Z0-9]{20,}`), "[REDACTED_MISTRAL_KEY]"},
	// L3: Cohere API keys
	{regexp.MustCompile(`(?i)cohere[_-]?[a-zA-Z0-9]{20,}`), "[REDACTED_COHERE_KEY]"},
	// L3: HuggingFace tokens
	{regexp.MustCompile(`hf_[a-zA-Z0-9]{20,}`), "hf_[REDACTED]"},
	// L3: GitHub tokens
	// GitHub tokens: personal (ghp_), OAuth (gho_), user-to-server (ghu_),
	// server-to-server (ghs_) and refresh (ghr_).
	{regexp.MustCompile(`gh[pousr]_[a-zA-Z0-9]{20,}`), "[REDACTED_GH_TOKEN]"},
	{regexp.MustCompile(`github_pat_[a-zA-Z0-9_]{20,}`), "[REDACTED_GH_PAT]"},
	// Google AI
	{regexp.MustCompile(`AIza[0-9A-Za-z\-_]{30,}`), "[REDACTED_GOOGLE_API_KEY]"},
	// AWS keys (long-term AKIA and temporary STS ASIA access key ids;
	// secret access key by assignment)
	{regexp.MustCompile(`(?:AKIA|ASIA)[0-9A-Z]{16}`), "[REDACTED_AWS_KEY]"},
	{regexp.MustCompile(`(?i)(aws_secret_access_key\s*[=:]\s*"?)[A-Za-z0-9/+=]{40}`), "${1}[REDACTED_AWS_SECRET]"},
	// Slack tokens (bot, user, app, refresh, config) and webhooks
	{regexp.MustCompile(`xox[baprs]-[A-Za-z0-9-]{10,}`), "[REDACTED_SLACK_TOKEN]"},
	{regexp.MustCompile(`https://hooks\.slack\.com/services/[A-Za-z0-9/]+`), "https://hooks.slack.com/services/[REDACTED]"},
	// PEM private keys (RSA, EC, OpenSSH, PKCS#8, encrypted)
	{regexp.MustCompile(`(?s)-----BEGIN [A-Z ]*PRIVATE KEY-----.*?-----END [A-Z ]*PRIVATE KEY-----`), "-----BEGIN PRIVATE KEY-----[REDACTED]-----END PRIVATE KEY-----"},
	// Connection strings carrying credentials (postgres, mysql, mongodb, redis, amqp, ...)
	{regexp.MustCompile(`(?i)\b([a-z][a-z0-9+.-]*://[^/\s:@]+:)[^@\s]+@`), "${1}[REDACTED]@"},
	// GCP service-account JSON and Azure storage / SAS keys
	{regexp.MustCompile(`("private_key_id")\s*:\s*"[^"]+"`), `${1}:"[REDACTED]"`},
	{regexp.MustCompile(`(?i)(AccountKey=)[A-Za-z0-9+/=]{20,}`), "${1}[REDACTED]"},
	{regexp.MustCompile(`(?i)(SharedAccessSignature=|sig=)[A-Za-z0-9%+/=]{20,}`), "${1}[REDACTED]"},
	// Bearer tokens e JWTs (parte do meio)
	{regexp.MustCompile(`(?i)Bearer\s+[A-Za-z0-9\.\-_]+`), "Bearer [REDACTED]"},
	{regexp.MustCompile(`ey[A-Za-z0-9-_=]+\.ey[A-Za-z0-9-_=]+\.[A-Za-z0-9-_.+/=]+`), "[REDACTED_JWT]"},
	// Credential fields in JSON, any case and separator style (api_key,
	// apiKey, api-key, secretAccessKey, sessionToken, x-api-key, ...)
	{regexp.MustCompile(`(?i)("` + credentialFieldName + `")\s*:\s*"[^"]+"`), `${1}:"[REDACTED]"`},
	// The same fields as YAML mappings, one per line
	{regexp.MustCompile(`(?im)^(\s*(?:-\s+)?["']?` + credentialFieldName + `["']?\s*:[ \t]*)(?:"[^"\n]+"|'[^'\n]+'|[^\s#"'{\[][^\n]*)$`), "${1}[REDACTED]"},
	// API key headers (curl -H, raw HTTP dumps)
	{regexp.MustCompile(`(?i)\b((?:x-)?api-key|x-auth-token|x-goog-api-key)(\s*:\s*)[^\s"',\[]+`), "${1}${2}[REDACTED]"},
	// KEY=VALUE where the name is a credential or merely ends in one
	// (OPENAI_API_KEY, GITLAB_TOKEN, MY_APP_SECRET, ...)
	{regexp.MustCompile(`(?im)^(\s*(?:export\s+)?(?:[A-Z0-9_]*_)?(?:API_KEY|TOKEN|SECRET|SECRET_ACCESS_KEY|ACCESS_TOKEN|CLIENT_SECRET|CLIENT_KEY|PASSWORD))\s*=\s*[^\s\[].*$`), "$1=[REDACTED]"},
}

// credentialFieldName matches the names of credential-bearing fields in
// structured text, case-insensitively and with any of the usual separators
// between words. Bare "token" and the compound token forms are listed
// explicitly so pagination cursors such as next_page_token are left alone.
const credentialFieldName = `(?:(?:[a-z0-9]+[_-]?)?(?:api[_-]?key|secret[_-]?access[_-]?key|client[_-]?secret|client[_-]?key|password|passwd|private[_-]?key)` +
	`|(?:x[_-])?(?:access|refresh|session|id|auth|api|bearer|security)[_-]?token|token|secret)`

func maskSensitiveInText(s string) string {
	out := s
	for _, p := range sensitiveTextPatterns {
		out = p.re.ReplaceAllString(out, p.repl)
	}
	return out
}

// NewJSONReader cria um io.Reader a partir de um []byte para enviar em requisições HTTP
func NewJSONReader(data []byte) io.Reader {
	return bytes.NewReader(data)
}

func LogStartupInfo(logger *zap.Logger) {
	logger.Info("ChatCLI iniciado",
		zap.String("version", version.Version),
		zap.String("commit", version.CommitHash),
		zap.String("buildDate", version.BuildDate),
		zap.String("goVersion", runtime.Version()),
		zap.String("os", runtime.GOOS),
		zap.String("arch", runtime.GOARCH),
	)
}

// ParseSize converte uma string de tamanho legível (como "50MB") para bytes.
func ParseSize(sizeStr string) (int64, error) {
	sizeStr = strings.TrimSpace(strings.ToUpper(sizeStr))
	var multiplier int64 = 1

	// Extrai a unidade (KB, MB, GB)
	unit := ""
	if strings.HasSuffix(sizeStr, "KB") {
		unit = "KB"
		multiplier = 1024
	} else if strings.HasSuffix(sizeStr, "MB") {
		unit = "MB"
		multiplier = 1024 * 1024
	} else if strings.HasSuffix(sizeStr, "GB") {
		unit = "GB"
		multiplier = 1024 * 1024 * 1024
	}

	// Remove a unidade para obter o número
	if unit != "" {
		sizeStr = strings.TrimSuffix(sizeStr, unit)
	}

	// Converte o número
	size, err := strconv.ParseInt(strings.TrimSpace(sizeStr), 10, 64)
	if err != nil {
		return 0, fmt.Errorf("tamanho inválido: %s", sizeStr)
	}

	return size * multiplier, nil
}
