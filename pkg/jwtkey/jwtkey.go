/*
 * ChatCLI - Command Line Interface for LLM interaction
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */

// Package jwtkey resolves the JWT verification material a ChatCLI server
// is configured with, and reports which algorithm that material selects.
//
// It exists as a leaf package because two callers need the same answer and
// must never disagree: the server, which verifies tokens, and `/config
// security`, which tells the operator what the server will do. A second
// implementation of "does this value name an RSA key?" is a second place
// for the answer to drift.
package jwtkey

import (
	"crypto/mldsa"
	"crypto/rsa"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Algorithms this package can select.
const (
	AlgHS256 = "HS256"
	AlgRS256 = "RS256"
	// AlgHS512 is HMAC with SHA-512 over the same shared secret as HS256.
	AlgHS512 = "HS512"
	// AlgMLDSA87 is ML-DSA-87 (FIPS 204), the post-quantum signature of
	// CNSA 2.0, under the JOSE name of draft-ietf-cose-dilithium.
	AlgMLDSA87 = "ML-DSA-87"
	// AlgNone reports that no JWT material is configured at all.
	AlgNone = ""
)

// ErrNoKeys reports that the material parsed but carried no public key.
var ErrNoKeys = errors.New("no RSA public key found")

// Algorithm reports which algorithm the given configuration selects, from
// the raw values of CHATCLI_JWT_PUBLIC_KEY and CHATCLI_JWT_SECRET.
//
// The rule is deliberately total: an explicit public key always means
// RS256; otherwise a secret that resolves to key material means RS256 and
// anything else means HS256; no configuration at all means AlgNone. The
// server and the config screen both call this, so what the operator reads
// is what the verifier does.
func Algorithm(publicKey, secret string) string {
	if strings.TrimSpace(publicKey) != "" {
		return AlgRS256
	}
	if secret == "" {
		return AlgNone
	}
	if LooksLikeKeyMaterial(secret) {
		return AlgRS256
	}
	return AlgHS256
}

// LooksLikeKeyMaterial reports whether a value is meant as an RSA key
// rather than an HMAC secret: inline PEM, or a path to a readable file
// whose first PEM block carries a public key or a certificate.
//
// Guessing is confined to this one function on purpose. A wrong guess in
// either direction is a misconfiguration the operator must be able to see,
// which is why Algorithm is surfaced in `/config security` rather than
// left implicit.
func LooksLikeKeyMaterial(value string) bool {
	trimmed := strings.TrimSpace(value)
	if strings.HasPrefix(trimmed, "-----BEGIN ") {
		return true
	}
	if trimmed == "" || strings.ContainsAny(trimmed, "\n\r") {
		return false
	}
	info, err := os.Stat(cleanConfiguredPath(trimmed))
	if err != nil || info.IsDir() {
		return false
	}
	data, err := readConfiguredFile(trimmed)
	if err != nil {
		return false
	}
	block, _ := pem.Decode(data)
	if block == nil {
		return false
	}
	switch block.Type {
	case "PUBLIC KEY", "RSA PUBLIC KEY", "CERTIFICATE":
		return true
	}
	return false
}

// LoadRSAPublicKeys reads one or more RSA public keys from a value that is
// either a filesystem path or inline PEM.
//
// Several keys in one file are accepted and all are returned, so a key
// rotation can run with the outgoing and the incoming key trusted at the
// same time instead of requiring a flip-the-switch cutover.
//
// Three PEM shapes are accepted, because issuers hand out all three: PKIX
// ("PUBLIC KEY"), PKCS#1 ("RSA PUBLIC KEY"), and an X.509 certificate
// ("CERTIFICATE"), from which the public key is taken.
func LoadRSAPublicKeys(value string) ([]*rsa.PublicKey, error) {
	data, err := readMaterial(value)
	if err != nil {
		return nil, err
	}

	var keys []*rsa.PublicKey
	rest := data
	for {
		var block *pem.Block
		block, rest = pem.Decode(rest)
		if block == nil {
			break
		}
		key, err := rsaKeyFromPEMBlock(block)
		if err != nil {
			return nil, err
		}
		if key != nil {
			keys = append(keys, key)
		}
	}

	if len(keys) == 0 {
		return nil, ErrNoKeys
	}
	return keys, nil
}

// readMaterial resolves the configured value to PEM bytes: inline PEM is
// used as-is, anything else is read from disk as a path.
func readMaterial(value string) ([]byte, error) {
	trimmed := strings.TrimSpace(value)
	if strings.HasPrefix(trimmed, "-----BEGIN ") {
		return []byte(trimmed), nil
	}
	data, err := readConfiguredFile(trimmed)
	if err != nil {
		return nil, fmt.Errorf("reading RSA public key: %w", err)
	}
	return data, nil
}

// cleanConfiguredPath and readConfiguredFile are the single audited point
// where this package touches the filesystem.
//
// The path is an operator-supplied deployment setting — the same class of
// input as a TLS certificate path — not caller-controlled data, and naming
// any file the operator chooses is the whole purpose. Confining the reads
// here keeps that judgement in one reviewable place instead of repeating it
// at every call site.
func cleanConfiguredPath(path string) string {
	return filepath.Clean(path)
}

func readConfiguredFile(path string) ([]byte, error) {
	return os.ReadFile(cleanConfiguredPath(path)) // #nosec G304 G703 -- operator-configured key path (deployment setting, not caller input); see cleanConfiguredPath
}

// PublicKeys is the verification material of a server: RSA keys, which
// verify RS256, and ML-DSA-87 keys, which verify ML-DSA-87.
//
// One file may hold both kinds. That is how a deployment moves from RS256
// to ML-DSA-87 without a cutover: both issuers are trusted while tokens of
// the outgoing one are still in use, and removing the RSA keys ends the
// window. A token is only ever checked against the keys of its own
// algorithm, so holding both does not let one stand in for the other.
type PublicKeys struct {
	RSA   []*rsa.PublicKey
	MLDSA []*mldsa.PublicKey
}

// Algorithms lists what the keys verify, strongest first.
func (k PublicKeys) Algorithms() []string {
	var algs []string
	if len(k.MLDSA) > 0 {
		algs = append(algs, AlgMLDSA87)
	}
	if len(k.RSA) > 0 {
		algs = append(algs, AlgRS256)
	}
	return algs
}

// Len is the number of keys.
func (k PublicKeys) Len() int { return len(k.RSA) + len(k.MLDSA) }

// LoadPublicKeys reads every public key from a value that is a filesystem
// path or inline PEM: RSA keys in the shapes LoadRSAPublicKeys accepts, and
// ML-DSA-87 keys as PKIX ("PUBLIC KEY") or inside a certificate.
//
// An ML-DSA key of another parameter set is an error, not a key to skip:
// the operator configured it expecting it to work, and ML-DSA-87 is the
// only set this server verifies.
func LoadPublicKeys(value string) (PublicKeys, error) {
	var keys PublicKeys
	data, err := readMaterial(value)
	if err != nil {
		return keys, err
	}
	for rest := data; ; {
		var block *pem.Block
		block, rest = pem.Decode(rest)
		if block == nil {
			break
		}
		parsed, err := publicKeyFromPEMBlock(block)
		if err != nil {
			return PublicKeys{}, err
		}
		switch key := parsed.(type) {
		case *rsa.PublicKey:
			keys.RSA = append(keys.RSA, key)
		case *mldsa.PublicKey:
			if key.Parameters() != mldsa.MLDSA87() {
				return PublicKeys{}, fmt.Errorf("public key is %s; only ML-DSA-87 is accepted", key.Parameters())
			}
			keys.MLDSA = append(keys.MLDSA, key)
		case nil:
		default:
			return PublicKeys{}, fmt.Errorf("public key is %T; JWT verification takes RSA (RS256) or ML-DSA-87 keys", parsed)
		}
	}
	if keys.Len() == 0 {
		return keys, ErrNoKeys
	}
	return keys, nil
}

// publicKeyFromPEMBlock extracts the public key of one PEM block, or nil
// for a block type that carries none.
func publicKeyFromPEMBlock(block *pem.Block) (any, error) {
	switch block.Type {
	case "PUBLIC KEY":
		parsed, err := x509.ParsePKIXPublicKey(block.Bytes)
		if err != nil {
			return nil, fmt.Errorf("parsing PKIX public key: %w", err)
		}
		return parsed, nil
	case "RSA PUBLIC KEY":
		key, err := x509.ParsePKCS1PublicKey(block.Bytes)
		if err != nil {
			return nil, fmt.Errorf("parsing PKCS#1 public key: %w", err)
		}
		return key, nil
	case "CERTIFICATE":
		cert, err := x509.ParseCertificate(block.Bytes)
		if err != nil {
			return nil, fmt.Errorf("parsing certificate: %w", err)
		}
		return cert.PublicKey, nil
	}
	return nil, nil
}

// VerificationAlgorithms reports every algorithm a server configured with
// these values of CHATCLI_JWT_PUBLIC_KEY and CHATCLI_JWT_SECRET accepts,
// strongest first, or nil when no JWT material is configured. Key material
// that does not load is reported as an error, the way the server itself
// refuses to start on it.
//
// A shared secret is accepted with HS512 and HS256: the two are the same
// secret under two hash functions, so accepting both gives an attacker
// nothing, and issuers can move to SHA-512 at their own pace.
func VerificationAlgorithms(publicKey, secret string) ([]string, error) {
	material := strings.TrimSpace(publicKey)
	if material == "" && LooksLikeKeyMaterial(secret) {
		material = secret
	}
	if material != "" {
		keys, err := LoadPublicKeys(material)
		if err != nil {
			return nil, err
		}
		return keys.Algorithms(), nil
	}
	if secret == "" {
		return nil, nil
	}
	return []string{AlgHS512, AlgHS256}, nil
}

// rsaKeyFromPEMBlock extracts an RSA public key from one PEM block, or
// (nil, nil) for a block type that carries no key.
func rsaKeyFromPEMBlock(block *pem.Block) (*rsa.PublicKey, error) {
	switch block.Type {
	case "PUBLIC KEY":
		parsed, err := x509.ParsePKIXPublicKey(block.Bytes)
		if err != nil {
			return nil, fmt.Errorf("parsing PKIX public key: %w", err)
		}
		key, ok := parsed.(*rsa.PublicKey)
		if !ok {
			return nil, fmt.Errorf("public key is %T, not RSA — RS256 requires an RSA key", parsed)
		}
		return key, nil
	case "RSA PUBLIC KEY":
		key, err := x509.ParsePKCS1PublicKey(block.Bytes)
		if err != nil {
			return nil, fmt.Errorf("parsing PKCS#1 public key: %w", err)
		}
		return key, nil
	case "CERTIFICATE":
		cert, err := x509.ParseCertificate(block.Bytes)
		if err != nil {
			return nil, fmt.Errorf("parsing certificate: %w", err)
		}
		key, ok := cert.PublicKey.(*rsa.PublicKey)
		if !ok {
			return nil, fmt.Errorf("certificate carries a %T key, not RSA — RS256 requires an RSA key", cert.PublicKey)
		}
		return key, nil
	}
	return nil, nil
}
