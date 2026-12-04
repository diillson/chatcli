/*
 * ChatCLI - Command Line Interface for LLM interaction
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */

package cmd

import (
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/diillson/chatcli/i18n"
	"github.com/diillson/chatcli/pkg/jwtkey"
	"github.com/diillson/chatcli/utils"
)

// File names of the key pair `chatcli jwt keygen` writes.
const (
	JWTSigningKeyFileName = "jwt-signing.key"
	JWTPublicKeyFileName  = "jwt-signing.pub"
)

// jwtMaxTTL bounds the lifetime of a token minted here. A bearer token
// cannot be revoked, so one that outlives its purpose by months is a
// standing credential; longer-lived access is a job for an issuer that
// renews.
const jwtMaxTTL = 90 * 24 * time.Hour

// jwtRoles are the role claims the server maps to an access level. A
// token with any other role would be issued and then refused, so it is
// refused here, where the mistake can be seen. No role is allowed: the
// server applies its default.
var jwtRoles = map[string]bool{"": true, "viewer": true, "readonly": true, "user": true, "operator": true, "admin": true}

// RunJWTCLI implements `chatcli jwt ...`: the key pair and the tokens of a
// server that verifies ML-DSA-87, the post-quantum signature, for
// deployments whose identity provider does not issue it yet. It also
// issues HS512 and HS256 tokens from a shared secret.
//
// It is a leaf command: no LLM manager and no interactive session.
func RunJWTCLI(args []string, stdout io.Writer) error {
	if len(args) == 0 {
		printJWTUsage(stdout)
		return nil
	}
	switch args[0] {
	case "keygen":
		return runJWTKeygen(args[1:], stdout)
	case "sign":
		return runJWTSign(args[1:], stdout)
	case "help", "-h", "--help":
		printJWTUsage(stdout)
		return nil
	default:
		printJWTUsage(stdout)
		return fmt.Errorf("%s", i18n.T("jwtcli.unknown_verb", args[0]))
	}
}

func printJWTUsage(w io.Writer) {
	_, _ = fmt.Fprintln(w, `Usage:
  chatcli jwt keygen --output <dir>
      Generate an ML-DSA-87 key pair (post-quantum, FIPS 204) for server
      tokens. Writes jwt-signing.key (0600), which signs, and
      jwt-signing.pub (0644), which the server trusts: point
      CHATCLI_JWT_PUBLIC_KEY at it. Refuses to overwrite an existing key.

  chatcli jwt sign --key <path> --subject <id> [--role <role>] [--ttl 1h]
                   [--issuer <iss>] [--audience <aud>] [--tenant <id>]
                   [--email <addr>]
      Issue an ML-DSA-87 token with the private key. The token goes to
      standard output and nothing else does.

  chatcli jwt sign --secret-env <VAR> [--alg HS512|HS256] --subject <id> ...
      Issue a token from the shared secret in the named environment
      variable (the server's CHATCLI_JWT_SECRET). HS512 is the default.

The server accepts ML-DSA-87 and RS256 keys in CHATCLI_JWT_PUBLIC_KEY, in
the same file while moving from one to the other, and HS512 and HS256
tokens under CHATCLI_JWT_SECRET. Roles: viewer (or readonly), user (or operator), admin. --ttl is
required to be positive and at most 2160h (90 days).`)
}

func runJWTKeygen(args []string, stdout io.Writer) error {
	fs := flag.NewFlagSet("jwt keygen", flag.ContinueOnError)
	out := fs.String("output", "", "directory to write the key pair into")
	if err := fs.Parse(args); err != nil {
		return err
	}
	dir := strings.TrimSpace(*out)
	if dir == "" {
		return fmt.Errorf("%s", i18n.T("jwtcli.keygen.output_required"))
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("%s", i18n.T("jwtcli.keygen.write_failed", dir, err))
	}
	keyPath := filepath.Join(dir, JWTSigningKeyFileName)
	pubPath := filepath.Join(dir, JWTPublicKeyFileName)
	// Replacing a key in use invalidates every token it signed and locks
	// out every caller at once; that is never what a second keygen meant.
	if _, err := os.Stat(keyPath); err == nil {
		return fmt.Errorf("%s", i18n.T("jwtcli.keygen.exists", keyPath))
	}
	privPEM, pubPEM, err := jwtkey.GenerateMLDSA87Key()
	if err != nil {
		return err
	}
	if err := utils.AtomicWriteFile(keyPath, privPEM, 0o600); err != nil {
		return fmt.Errorf("%s", i18n.T("jwtcli.keygen.write_failed", keyPath, err))
	}
	if err := utils.AtomicWriteFile(pubPath, pubPEM, 0o644); err != nil {
		return fmt.Errorf("%s", i18n.T("jwtcli.keygen.write_failed", pubPath, err))
	}
	_, _ = fmt.Fprintln(stdout, i18n.T("jwtcli.keygen.done", keyPath, pubPath))
	_, _ = fmt.Fprintln(stdout, i18n.T("jwtcli.keygen.next", pubPath, keyPath))
	return nil
}

// jwtSignOptions are the flags of `chatcli jwt sign`.
type jwtSignOptions struct {
	key, secretEnv, alg string
	ttl                 time.Duration
	claims              jwtkey.Claims
}

func runJWTSign(args []string, stdout io.Writer) error {
	var o jwtSignOptions
	fs := flag.NewFlagSet("jwt sign", flag.ContinueOnError)
	fs.StringVar(&o.key, "key", "", "ML-DSA-87 private key produced by 'jwt keygen'")
	fs.StringVar(&o.secretEnv, "secret-env", "", "environment variable holding the shared secret")
	fs.StringVar(&o.alg, "alg", "", "HS512 (default) or HS256, with --secret-env")
	fs.DurationVar(&o.ttl, "ttl", time.Hour, "token lifetime")
	fs.StringVar(&o.claims.Subject, "subject", "", "who the token identifies (sub)")
	fs.StringVar(&o.claims.Role, "role", "", "viewer (readonly), user (operator) or admin")
	fs.StringVar(&o.claims.Issuer, "issuer", "", "iss claim")
	fs.StringVar(&o.claims.Audience, "audience", "", "aud claim")
	fs.StringVar(&o.claims.TenantID, "tenant", "", "tenant_id claim")
	fs.StringVar(&o.claims.Email, "email", "", "email claim")
	if err := fs.Parse(args); err != nil {
		return err
	}
	token, err := signJWT(o, time.Now())
	if err != nil {
		return err
	}
	_, err = fmt.Fprintln(stdout, token)
	return err
}

// signJWT validates the options and issues the token.
func signJWT(o jwtSignOptions, now time.Time) (string, error) {
	if strings.TrimSpace(o.claims.Subject) == "" {
		return "", fmt.Errorf("%s", i18n.T("jwtcli.sign.subject_required"))
	}
	if !jwtRoles[o.claims.Role] {
		return "", fmt.Errorf("%s", i18n.T("jwtcli.sign.bad_role", o.claims.Role))
	}
	if o.ttl <= 0 || o.ttl > jwtMaxTTL {
		return "", fmt.Errorf("%s", i18n.T("jwtcli.sign.bad_ttl", jwtMaxTTL.String()))
	}
	hasKey, hasSecret := strings.TrimSpace(o.key) != "", strings.TrimSpace(o.secretEnv) != ""
	if hasKey == hasSecret {
		return "", fmt.Errorf("%s", i18n.T("jwtcli.sign.one_credential"))
	}
	o.claims.IssuedAt = now.Unix()
	o.claims.NotBefore = now.Unix()
	o.claims.ExpiresAt = now.Add(o.ttl).Unix()

	if hasKey {
		if o.alg != "" && !strings.EqualFold(o.alg, jwtkey.AlgMLDSA87) {
			return "", fmt.Errorf("%s", i18n.T("jwtcli.sign.alg_with_key", o.alg))
		}
		key, err := jwtkey.LoadMLDSA87PrivateKey(o.key)
		if err != nil {
			return "", fmt.Errorf("%s", i18n.T("jwtcli.sign.bad_key", o.key, err))
		}
		return jwtkey.SignMLDSA87(o.claims, key)
	}

	// The secret is read from the environment and never from a flag, so it
	// stays out of the process list and the shell history.
	secret := os.Getenv(strings.TrimSpace(o.secretEnv))
	if secret == "" {
		return "", fmt.Errorf("%s", i18n.T("jwtcli.sign.secret_empty", o.secretEnv))
	}
	switch strings.ToUpper(strings.TrimSpace(o.alg)) {
	case "", jwtkey.AlgHS512:
		return jwtkey.SignHS512(o.claims, []byte(secret))
	case jwtkey.AlgHS256:
		return jwtkey.SignHS256(o.claims, []byte(secret))
	default:
		return "", fmt.Errorf("%s", i18n.T("jwtcli.sign.alg_with_secret", o.alg))
	}
}
