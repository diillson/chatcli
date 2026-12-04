/*
 * ChatCLI - Command Line Interface for LLM interaction
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */
package plugins

import (
	"bytes"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/pem"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/diillson/chatcli/pkg/pqsign"
	"github.com/diillson/chatcli/utils"
)

// Plugin signatures are hybrid (pkg/pqsign): an Ed25519 signature and an
// ML-DSA-87 signature, both required. Two generations of keys and
// signature files coexist, and the rule that keeps the newer one from
// being weakened by the older is about the trusted key, not the file:
//
//   - a hybrid trusted key accepts only a hybrid signature. Stripping the
//     post-quantum half from a signature file, or presenting the earlier
//     format, does not verify against it;
//   - a classical trusted key (Ed25519 alone, from before hybrid keys)
//     accepts the earlier format, so plugins already installed and
//     publishers that have not moved yet keep working.
//
// A signature file written today starts with the earlier format's line
// (Ed25519 over the SHA-256 of the binary), so a ChatCLI that predates
// hybrid signatures still verifies it, followed by the hybrid block.
const (
	// SignaturePurpose is the pqsign purpose of a plugin signature.
	SignaturePurpose = "plugin"

	// SchemeHybrid and SchemeClassical name how a plugin was verified.
	SchemeHybrid    = pqsign.Scheme
	SchemeClassical = "ed25519"

	// ed25519PKIXSize is the DER size of a PKIX-encoded Ed25519 public key.
	ed25519PKIXSize = 44
)

// loadPublicKey reads a trusted or bundled public key file.
//
// A hybrid key file holds two PKIX blocks and must parse whole: reading
// only its first block would quietly turn a hybrid key into a classical
// one, which is the downgrade the format exists to prevent. A file with a
// single block, or in one of the older encodings (raw base64, a raw
// 32-byte PEM block), is a classical key.
func loadPublicKey(path string) (pqsign.PublicKey, error) {
	data, err := os.ReadFile(filepath.Clean(path)) // #nosec G304 -- trusted-keys directory or a staged bundle file
	if err != nil {
		return pqsign.PublicKey{}, err
	}
	if countPEMBlocks(data) > 1 {
		return pqsign.ParsePublicKeyPEM(data)
	}
	if key, perr := pqsign.ParsePublicKeyPEM(data); perr == nil {
		return key, nil
	}
	// The older reader below takes the trailing bytes of whatever block it
	// is given; a block too large for an Ed25519 key (an ML-DSA key on its
	// own, for one) must not be read as one.
	if block, _ := pem.Decode(data); block != nil && len(block.Bytes) > ed25519PKIXSize {
		return pqsign.PublicKey{}, fmt.Errorf("%s does not hold an Ed25519 public key", path)
	}
	ed, err := loadEd25519PublicKey(path)
	if err != nil {
		return pqsign.PublicKey{}, err
	}
	return pqsign.PublicKey{Ed25519: ed}, nil
}

func countPEMBlocks(data []byte) int {
	n := 0
	for {
		var block *pem.Block
		block, data = pem.Decode(data)
		if block == nil {
			return n
		}
		n++
	}
}

// loadSigningKey reads a signing key file: hybrid (two PKCS#8 blocks) or
// classical (the Ed25519 block alone, as written before hybrid keys).
func loadSigningKey(path string) (pqsign.PrivateKey, error) {
	data, err := os.ReadFile(filepath.Clean(path)) // #nosec G304 G703 -- operator-supplied signing key path
	if err != nil {
		return pqsign.PrivateKey{}, fmt.Errorf("reading signing key: %w", err)
	}
	key, err := pqsign.ParsePrivateKeyPEM(data)
	if err != nil {
		return pqsign.PrivateKey{}, fmt.Errorf("%s is not a plugin signing key: %w", path, err)
	}
	return key, nil
}

// legacySignature returns the earlier format's signature from the first
// line of a signature file, or nil when the file does not start with one.
func legacySignature(sigData []byte) []byte {
	line := strings.TrimSpace(strings.SplitN(strings.TrimSpace(string(sigData)), "\n", 2)[0])
	sig, err := base64.StdEncoding.DecodeString(line)
	if err != nil || len(sig) != ed25519.SignatureSize {
		return nil
	}
	return sig
}

// parsedSignature is a signature file read once.
type parsedSignature struct {
	legacy []byte            // earlier format, nil when absent
	hybrid *pqsign.Signature // hybrid block, nil when absent
}

// parseSignatureFile reads both generations out of a signature file. A
// hybrid block that is present and malformed is an error, never "absent":
// a damaged block must not fall back to the earlier format.
func parseSignatureFile(sigData []byte) (parsedSignature, error) {
	var out parsedSignature
	sig, err := pqsign.ParseSignature(sigData)
	switch {
	case err == nil:
		out.hybrid = &sig
	case !errors.Is(err, pqsign.ErrNoSignature):
		return out, fmt.Errorf("invalid signature file: %w", err)
	}
	out.legacy = legacySignature(sigData)
	if out.hybrid == nil && out.legacy == nil {
		return out, errors.New("invalid signature file: no signature found")
	}
	return out, nil
}

// verifyWithKey reports the scheme under which key verifies sig over the
// plugin bytes, or "" when it does not.
func verifyWithKey(key pqsign.PublicKey, pluginData []byte, sig parsedSignature) string {
	if key.Hybrid() {
		if sig.hybrid != nil && pqsign.Verify(key, SignaturePurpose, pluginData, *sig.hybrid) == nil {
			return SchemeHybrid
		}
		return ""
	}
	if sig.legacy != nil && len(key.Ed25519) == ed25519.PublicKeySize {
		digest := sha256.Sum256(pluginData)
		if ed25519.Verify(key.Ed25519, digest[:], sig.legacy) {
			return SchemeClassical
		}
	}
	return ""
}

// signatureFile renders the signature file of a plugin binary: the earlier
// format's line, a comment block, and the hybrid block when key is hybrid.
func signatureFile(key pqsign.PrivateKey, name string, pluginData []byte) ([]byte, error) {
	if len(key.Ed25519) != ed25519.PrivateKeySize {
		return nil, errors.New("signing key has no Ed25519 component")
	}
	digest := sha256.Sum256(pluginData)
	var b strings.Builder
	b.WriteString(base64.StdEncoding.EncodeToString(ed25519.Sign(key.Ed25519, digest[:])))
	b.WriteString("\n")
	if !key.Hybrid() {
		b.WriteString("# chatcli plugin signature (Ed25519 over SHA-256)\n")
		b.WriteString("# plugin: " + name + "\n")
		b.WriteString("# sha256: " + fmt.Sprintf("%x", digest) + "\n")
		return []byte(b.String()), nil
	}
	sig, err := pqsign.Sign(key, SignaturePurpose, pluginData)
	if err != nil {
		return nil, err
	}
	full := pqsign.Digest(pluginData)
	b.WriteString("# chatcli plugin signature (" + pqsign.Scheme + ")\n")
	b.WriteString("# The first line is the Ed25519-over-SHA-256 signature older versions verify.\n")
	b.WriteString("# plugin: " + name + "\n")
	b.WriteString("# sha256: " + fmt.Sprintf("%x", digest) + "\n")
	b.WriteString("# sha512: " + fmt.Sprintf("%x", full) + "\n")
	b.WriteString("# signer: " + key.Public().Fingerprint() + "\n")
	b.Write(sig.Marshal())
	return []byte(b.String()), nil
}

// writeKeyPair writes a signing key and its public half atomically: the
// private key 0600, the public key 0644.
func writeKeyPair(keyPath, pubPath string, key pqsign.PrivateKey) error {
	privPEM, err := pqsign.MarshalPrivateKeyPEM(key)
	if err != nil {
		return err
	}
	pubPEM, err := pqsign.MarshalPublicKeyPEM(key.Public())
	if err != nil {
		return err
	}
	if err := utils.AtomicWriteFile(keyPath, privPEM, 0o600); err != nil {
		return fmt.Errorf("writing %s: %w", keyPath, err)
	}
	if err := utils.AtomicWriteFile(pubPath, pubPEM, 0o644); err != nil {
		return fmt.Errorf("writing %s: %w", pubPath, err)
	}
	return nil
}

// UpgradeSigningKeyPair turns the classical key pair in dir into a hybrid
// one: the Ed25519 key is kept, an ML-DSA-87 key is generated beside it,
// and both files are rewritten. The Ed25519 half is unchanged, so
// signatures already made keep verifying wherever the classical key is
// trusted, and the publisher's identity carries over: a machine that
// pinned the classical key accepts the hybrid one on the next install.
// It reports false, changing nothing, when the pair is already hybrid.
func UpgradeSigningKeyPair(dir string) (keyPath, pubPath string, upgraded bool, err error) {
	keyPath = filepath.Join(dir, SigningKeyFileName)
	pubPath = filepath.Join(dir, SigningPubFileName)
	key, err := loadSigningKey(keyPath)
	if err != nil {
		return "", "", false, err
	}
	if key.Hybrid() {
		return keyPath, pubPath, false, nil
	}
	fresh, err := pqsign.GenerateKey()
	if err != nil {
		return "", "", false, err
	}
	key.MLDSA = fresh.MLDSA
	if err := writeKeyPair(keyPath, pubPath, key); err != nil {
		return "", "", false, err
	}
	return keyPath, pubPath, true, nil
}

// resignSiblings rewrites, with the hybrid key, every signature in dir
// that the same key's Ed25519 half made in the earlier format. It runs
// before a classical key that is trusted on this machine becomes hybrid:
// once the trusted key is hybrid it accepts only hybrid signatures, and
// what the key already signed must not stop loading. Each binary is
// verified under the classical key before it is signed again, so nothing
// that key did not sign gains a signature here.
func resignSiblings(dir string, key pqsign.PrivateKey) error {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	classical := key.Public().Classical()
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), SignatureSuffix) {
			continue
		}
		sigPath := filepath.Join(dir, e.Name())
		binPath := strings.TrimSuffix(sigPath, SignatureSuffix)
		sigData, err := os.ReadFile(sigPath) // #nosec G304 -- signature file enumerated from the plugin directory
		if err != nil {
			continue
		}
		pluginData, err := os.ReadFile(binPath) // #nosec G304 -- plugin binary enumerated from the plugin directory
		if err != nil {
			continue
		}
		parsed, err := parseSignatureFile(sigData)
		if err != nil || parsed.hybrid != nil || verifyWithKey(classical, pluginData, parsed) == "" {
			continue
		}
		fresh, err := signatureFile(key, filepath.Base(binPath), pluginData)
		if err != nil {
			return err
		}
		if err := utils.AtomicWriteFile(sigPath, fresh, 0o644); err != nil {
			return fmt.Errorf("writing %s: %w", sigPath, err)
		}
	}
	return nil
}

// samePublicKeyFile reports whether path already holds key.
func samePublicKeyFile(path string, key pqsign.PublicKey) bool {
	current, err := loadPublicKey(path)
	if err != nil {
		return false
	}
	want, err := pqsign.MarshalPublicKeyPEM(key)
	if err != nil {
		return false
	}
	have, err := pqsign.MarshalPublicKeyPEM(current)
	return err == nil && bytes.Equal(want, have)
}
