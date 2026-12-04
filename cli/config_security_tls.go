/*
 * ChatCLI - Command Line Interface for LLM interaction
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */
package cli

import (
	"os"

	"github.com/diillson/chatcli/i18n"
	"github.com/diillson/chatcli/pkg/pqtls"
)

// tlsPostQuantumLabel is the /config security row for CHATCLI_TLS_PQ: the
// mode in effect and what it means. A value that does not parse is shown
// as such, in red, with the strict mode that replaced it.
func tlsPostQuantumLabel() string {
	mode, err := pqtls.ModeFromEnv()
	if err != nil {
		return colorize(i18n.T("cfg.sec.tls_pq.invalid", os.Getenv(pqtls.EnvMode), mode.String()), ColorRed)
	}
	return i18n.T("cfg.sec.tls_pq." + mode.String())
}
