/*
 * ChatCLI - Command Line Interface for LLM interaction
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */
package plugins

import (
	"crypto/ed25519"
	"encoding/base64"
	"encoding/pem"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"github.com/diillson/chatcli/pkg/pqsign"
	"github.com/diillson/chatcli/pkg/stateroot"
)

var (
	// ErrNoSignature indicates the plugin has no .sig file.
	ErrNoSignature = errors.New("plugin signature file not found")
	// ErrInvalidSignature indicates the signature verification failed.
	ErrInvalidSignature = errors.New("plugin signature verification failed")
	// ErrNoTrustedKeys indicates no trusted public keys were found.
	ErrNoTrustedKeys = errors.New("no trusted public keys found")
)

// PluginVerifier verifies the signatures of plugin binaries against the
// trusted keys of this machine: hybrid keys (Ed25519 and ML-DSA-87, both
// required) and classical Ed25519 keys from before hybrid signatures. See
// hybrid_signing.go for how the two generations coexist.
type PluginVerifier struct {
	trustedKeys   []pqsign.PublicKey
	allowUnsigned bool

	pinsOnce   sync.Once
	hybridPins map[string][]string
}

// NewPluginVerifier creates a verifier that loads trusted keys from ~/.chatcli/trusted-keys/.
// Set CHATCLI_ALLOW_UNSIGNED_PLUGINS=true to allow unsigned plugins (dev only).
func NewPluginVerifier() *PluginVerifier {
	v := &PluginVerifier{
		allowUnsigned: strings.EqualFold(os.Getenv("CHATCLI_ALLOW_UNSIGNED_PLUGINS"), "true"),
	}

	// The administrator's keys apply whatever happens below — a managed
	// machine where the user never created a trusted-keys directory is the
	// case they exist for.
	defer v.loadManagedKeys()

	// Load trusted public keys
	home, err := os.UserHomeDir()
	if err != nil {
		return v
	}

	keysDir := filepath.Join(stateroot.Under(home), "trusted-keys")
	entries, err := os.ReadDir(keysDir)
	if err != nil {
		return v // no keys directory is fine
	}

	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".pub") {
			continue
		}
		keyPath := filepath.Join(keysDir, entry.Name())
		key, err := loadPublicKey(keyPath)
		if err != nil {
			continue
		}
		v.trustedKeys = append(v.trustedKeys, key)
	}

	return v
}

// loadManagedKeys adds the administrator's keys (ManagedTrustedKeysDir):
// every user of the machine trusts them without copying anything.
func (v *PluginVerifier) loadManagedKeys() {
	for _, k := range readKeyDir(ManagedTrustedKeysDir(), "managed") {
		v.trustedKeys = append(v.trustedKeys, k.key)
	}
}

// VerificationStatus is what inspecting a plugin's signature concluded.
//
// The three outcomes call for different handling and must not collapse into
// one error value: a verified plugin loads, an unsigned one is subject to
// whatever policy covers unsigned plugins, and one whose signature does not
// check out is refused outright.
type VerificationStatus int

const (
	// StatusVerified means a signature was present and matched a trusted key.
	StatusVerified VerificationStatus = iota
	// StatusUnsigned means no signature file sits beside the binary.
	StatusUnsigned
	// StatusUntrusted means a signature was present and did not verify: a
	// malformed file, or a mismatch against keys this machine does trust.
	StatusUntrusted
	// StatusUnverifiable means a signature was present and this machine has
	// no trusted key to check it against. It is distinct from
	// StatusUntrusted because nothing here contradicts anything: signatures
	// simply are not in use on this machine, which makes such a plugin no
	// more suspect than an unsigned one.
	StatusUnverifiable
)

// Inspect reports what the signature says, without consulting policy.
//
// VerifyPlugin folds "unsigned, and unsigned is allowed" into a nil error,
// which is the right answer to "may this load?" and the wrong one for a
// caller that needs to treat unsigned plugins differently — quarantine, or
// a status display. Inspect answers the factual question and leaves the
// policy to the caller.
func (v *PluginVerifier) Inspect(pluginPath string) (VerificationStatus, error) {
	status, _, err := v.inspectWithBytes(pluginPath)
	return status, err
}

// InspectScheme is Inspect that also says how a verified plugin was
// verified: SchemeHybrid (both signatures, quantum-resistant) or
// SchemeClassical (Ed25519 alone, under a key from before hybrid
// signatures). The scheme is "" for any status but StatusVerified.
func (v *PluginVerifier) InspectScheme(pluginPath string) (VerificationStatus, string, error) {
	status, _, scheme, err := v.inspectFully(pluginPath)
	return status, scheme, err
}

// inspectWithBytes is Inspect that also returns the exact bytes a StatusVerified
// verdict is about. The binary is read once; the signature is checked over
// those bytes, and the loader executes a private copy of those same bytes —
// never the path again, which could have been swapped in between.
func (v *PluginVerifier) inspectWithBytes(pluginPath string) (VerificationStatus, []byte, error) {
	status, data, _, err := v.inspectFully(pluginPath)
	return status, data, err
}

// inspectFully is inspectWithBytes plus the scheme of a verified plugin.
func (v *PluginVerifier) inspectFully(pluginPath string) (VerificationStatus, []byte, string, error) {
	sigPath := filepath.Clean(pluginPath + SignatureSuffix)

	sigData, err := os.ReadFile(sigPath) // #nosec G304 -- path derived from plugin dir, validated by manager
	if err != nil {
		if os.IsNotExist(err) {
			return StatusUnsigned, nil, "", ErrNoSignature
		}
		return StatusUntrusted, nil, "", fmt.Errorf("failed to read signature file: %w", err)
	}
	pluginData, err := os.ReadFile(filepath.Clean(pluginPath)) // #nosec G304 -- path derived from plugin dir, validated by manager
	if err != nil {
		return StatusUntrusted, nil, "", fmt.Errorf("failed to read plugin binary: %w", err)
	}
	scheme, err := v.verifySignature(filepath.Base(pluginPath), pluginData, sigData)
	if err != nil {
		if errors.Is(err, ErrNoTrustedKeys) {
			return StatusUnverifiable, nil, "", err
		}
		return StatusUntrusted, nil, "", err
	}
	return StatusVerified, pluginData, scheme, nil
}

// VerifyPlugin checks the signature of a plugin binary.
// The .sig file must be adjacent to the plugin (e.g., myplugin.sig for myplugin).
// See SignPlugin for the format.
func (v *PluginVerifier) VerifyPlugin(pluginPath string) error {
	status, err := v.Inspect(pluginPath)
	if v.allowUnsigned && (status == StatusUnsigned || status == StatusUnverifiable) {
		return nil // development mode
	}
	return err
}

// verifySignature checks a signature file against the plugin bytes and the
// trusted keys, and returns the scheme it verified under. A hybrid key
// verifies only the hybrid signature; a classical key verifies the earlier
// format.
//
// A publisher that moved to a hybrid key may still have its classical key
// trusted here, because other plugins of theirs were installed under it.
// For a plugin pinned to the hybrid key, that classical predecessor is
// skipped: otherwise a signature with the post-quantum half stripped would
// verify under the old key and the pin would protect nothing.
func (v *PluginVerifier) verifySignature(name string, pluginData, sigData []byte) (string, error) {
	parsed, err := parseSignatureFile(sigData)
	if err != nil {
		return "", err
	}
	if len(v.trustedKeys) == 0 {
		return "", ErrNoTrustedKeys
	}
	pinned := v.hybridPinsFor(name)
	for _, key := range v.trustedKeys {
		if v.superseded(key, pinned) {
			continue
		}
		if scheme := verifyWithKey(key, pluginData, parsed); scheme != "" {
			return scheme, nil
		}
	}
	return "", ErrInvalidSignature
}

// hybridPinsFor returns the hybrid publisher fingerprints pinned for a
// plugin file name, of either kind. Pins are read once per verifier.
func (v *PluginVerifier) hybridPinsFor(name string) []string {
	v.pinsOnce.Do(func() {
		v.hybridPins = map[string][]string{}
		for key, pin := range ListPins() {
			_, plugin, ok := strings.Cut(key, ":")
			if !ok || !isHybridFingerprint(pin.Fingerprint) {
				continue
			}
			v.hybridPins[plugin] = append(v.hybridPins[plugin], pin.Fingerprint)
		}
	})
	return v.hybridPins[name]
}

// superseded reports whether key is the classical predecessor of a trusted
// hybrid key that one of the pinned fingerprints names.
func (v *PluginVerifier) superseded(key pqsign.PublicKey, pinned []string) bool {
	if key.Hybrid() || len(pinned) == 0 {
		return false
	}
	for _, h := range v.trustedKeys {
		if h.Hybrid() && slices.Contains(pinned, h.Fingerprint()) && h.Classical().Equal(key) {
			return true
		}
	}
	return false
}

// isHybridFingerprint reports whether fp is the fingerprint of a hybrid
// key (pqsign.PublicKey.Fingerprint).
func isHybridFingerprint(fp string) bool {
	return strings.HasPrefix(fp, "SHA512:")
}

// AllowsUnsigned returns whether unsigned plugins are permitted.
func (v *PluginVerifier) AllowsUnsigned() bool {
	return v.allowUnsigned
}

// HasTrustedKeys returns whether any trusted public keys are loaded.
func (v *PluginVerifier) HasTrustedKeys() bool {
	return len(v.trustedKeys) > 0
}

// loadEd25519PublicKey loads an Ed25519 public key from a PEM file.
func loadEd25519PublicKey(path string) (ed25519.PublicKey, error) {
	data, err := os.ReadFile(filepath.Clean(path)) // #nosec G304 -- path from trusted-keys dir
	if err != nil {
		return nil, err
	}

	block, _ := pem.Decode(data)
	if block == nil {
		// Try raw base64 (32 bytes = Ed25519 public key)
		decoded, err := base64.StdEncoding.DecodeString(strings.TrimSpace(string(data)))
		if err != nil {
			return nil, fmt.Errorf("failed to decode key file %s", path)
		}
		if len(decoded) == ed25519.PublicKeySize {
			return ed25519.PublicKey(decoded), nil
		}
		return nil, fmt.Errorf("invalid key size in %s: expected %d bytes, got %d", path, ed25519.PublicKeySize, len(decoded))
	}

	if block.Type != "PUBLIC KEY" && block.Type != "ED25519 PUBLIC KEY" {
		return nil, fmt.Errorf("unexpected PEM type %q in %s", block.Type, path)
	}

	// Ed25519 public key is 32 bytes; in PKIX format it has an ASN.1 wrapper
	// For simplicity, accept both raw 32-byte and PKIX-wrapped keys
	if len(block.Bytes) == ed25519.PublicKeySize {
		return ed25519.PublicKey(block.Bytes), nil
	}

	// Try PKIX format (ASN.1 wrapper adds 12 bytes prefix)
	if len(block.Bytes) > ed25519.PublicKeySize {
		// The last 32 bytes of PKIX-encoded Ed25519 key are the raw key
		rawKey := block.Bytes[len(block.Bytes)-ed25519.PublicKeySize:]
		return ed25519.PublicKey(rawKey), nil
	}

	return nil, fmt.Errorf("invalid key data in %s", path)
}
