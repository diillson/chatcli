/*
 * ChatCLI - Command Line Interface for LLM interaction
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */

package atrest

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hkdf"
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha512"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"strings"
	"sync"

	"golang.org/x/crypto/argon2"
)

// Version 3 of the sealed payload: the symmetric suite of CNSA 2.0
// (AES-256 with SHA-512 for every derivation), which is what keeps data at
// rest confidential against an adversary with a quantum computer. Nothing
// in the format is asymmetric, so there is no key exchange to replace: the
// quantum exposure of a symmetric store is its key size and its hash, and
// both are at the top of what the suite defines.
//
// Layout: MagicV3 + 32-byte salt + AES-256-GCM ciphertext (tag included).
//
// Keys: master = SHA-512(secret) for a random secret; a passphrase is
// stretched first (see v3Master). Each payload then gets a key of its own,
// HKDF-SHA512(master, salt, v3Info) → 32-byte key + 12-byte nonce. A fresh
// key per payload removes the bound a single AES-GCM key has on random
// nonces (2^32 messages, NIST SP 800-38D): a server that seals one journal
// line per turn for every tenant never approaches a limit, however long it
// runs.
//
// The additional authenticated data binds the payload to its store and
// tenant exactly as version 2 does, under its own version label.
const (
	// MagicV3 heads version-3 payloads. Versions 1 and 2 stay readable and
	// are rewritten as version 3 on their next save, reseal or migration.
	MagicV3 = "CHATCLI_ENC_v3\n"

	v3Info     = "chatcli-atrest-v3"
	v3SaltSize = 32
	v3KeySize  = 32
	v3Label    = "v3"

	// v3StretchSalt separates this stretch from any other use of the
	// same passphrase (the secret is per installation).
	v3StretchSalt = "chatcli-atrest-v3-passphrase"
	// v3PBKDF2Iterations is the PBKDF2-HMAC-SHA512 work factor of the
	// passphrase stretch.
	v3PBKDF2Iterations = 210_000
)

var (
	v3StretchMu sync.Mutex
	v3Stretched = map[string][]byte{}
)

func isV3(data []byte) bool {
	return len(data) >= len(MagicV3) && string(data[:len(MagicV3)]) == MagicV3
}

// IsCurrentFormat reports whether data carries the header of the format
// Seal writes today. A sealed payload of an earlier version returns false:
// it still opens, and a reseal rewrites it.
func IsCurrentFormat(data []byte) bool {
	return isV3(data)
}

// v3Master derives the 64-byte master a secret seals with.
//
// A random secret of at least ShortSecretBytes is hashed with SHA-512. A
// shorter one is a passphrase and is stretched by two functions whose
// outputs are combined with HKDF-SHA512: Argon2id, whose memory cost is
// what makes guessing expensive on dedicated hardware, and
// PBKDF2-HMAC-SHA512, a NIST-approved derivation. The result is at least
// as strong as the stronger of the two, so the passphrase path does not
// rest on a single design. The stretch costs real time and is cached per
// secret.
func v3Master(secret string) ([]byte, error) {
	if secret == "" {
		return nil, errors.New("atrest: empty secret")
	}
	if len(secret) >= ShortSecretBytes {
		sum := sha512.Sum512([]byte(secret))
		return sum[:], nil
	}
	v3StretchMu.Lock()
	master, ok := v3Stretched[secret]
	v3StretchMu.Unlock()
	if ok {
		return master, nil
	}
	salt := []byte(v3StretchSalt)
	hard := argon2.IDKey([]byte(secret), salt, 3, 64*1024, 4, sha512.Size)
	approved, err := pbkdf2.Key(sha512.New, secret, salt, v3PBKDF2Iterations, sha512.Size)
	if err != nil {
		return nil, fmt.Errorf("atrest: passphrase stretch failed: %w", err)
	}
	master, err = hkdf.Extract(sha512.New, append(hard, approved...), salt)
	if err != nil {
		return nil, fmt.Errorf("atrest: passphrase stretch failed: %w", err)
	}
	v3StretchMu.Lock()
	v3Stretched[secret] = master
	v3StretchMu.Unlock()
	return master, nil
}

// v3AEAD derives the key and nonce of one payload from its salt.
func v3AEAD(master, salt []byte) (cipher.AEAD, []byte, error) {
	okm, err := hkdf.Key(sha512.New, master, salt, v3Info, v3KeySize+12)
	if err != nil {
		return nil, nil, fmt.Errorf("atrest: key derivation failed: %w", err)
	}
	block, err := aes.NewCipher(okm[:v3KeySize])
	if err != nil {
		return nil, nil, fmt.Errorf("atrest: cipher init failed: %w", err)
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, nil, fmt.Errorf("atrest: GCM init failed: %w", err)
	}
	return gcm, okm[v3KeySize:], nil
}

// sealV3 returns MagicV3 + salt + ciphertext for plaintext, authenticated
// with aad.
func sealV3(secret string, plaintext, aad []byte) ([]byte, error) {
	master, err := v3Master(secret)
	if err != nil {
		return nil, err
	}
	salt := make([]byte, v3SaltSize)
	if _, err := io.ReadFull(rand.Reader, salt); err != nil {
		return nil, fmt.Errorf("atrest: salt generation failed: %w", err)
	}
	gcm, nonce, err := v3AEAD(master, salt)
	if err != nil {
		return nil, err
	}
	out := make([]byte, 0, len(MagicV3)+len(salt)+len(plaintext)+gcm.Overhead())
	out = append(out, MagicV3...)
	out = append(out, salt...)
	return gcm.Seal(out, nonce, plaintext, aad), nil
}

// openV3 opens a version-3 payload sealed with secret and aad.
func openV3(secret string, data, aad []byte) ([]byte, error) {
	if !isV3(data) {
		return nil, errors.New("atrest: not a version-3 payload")
	}
	body := data[len(MagicV3):]
	if len(body) < v3SaltSize {
		return nil, errors.New("atrest: payload too short for salt")
	}
	master, err := v3Master(secret)
	if err != nil {
		return nil, err
	}
	gcm, nonce, err := v3AEAD(master, body[:v3SaltSize])
	if err != nil {
		return nil, err
	}
	plain, err := gcm.Open(nil, nonce, body[v3SaltSize:], aad)
	if err != nil {
		return nil, fmt.Errorf("atrest: decryption failed (tampered, wrong key, or moved between stores): %w", err)
	}
	return plain, nil
}

// openV2 opens a version-2 payload sealed with secret and aad.
func openV2(secret string, data, aad []byte) ([]byte, error) {
	enc, err := v2Encryptor(secret)
	if err != nil {
		return nil, err
	}
	return enc.decryptV2(data, aad)
}

// boundFormat returns the opener and the binding label of a payload bound
// to its store (versions 2 and 3); ok is false for anything else.
func boundFormat(data []byte) (open func(secret string, data, aad []byte) ([]byte, error), label string, ok bool) {
	switch {
	case isV3(data):
		return openV3, v3Label, true
	case isV2(data):
		return openV2, v2Label, true
	}
	return nil, "", false
}

// Suite names the algorithms Seal uses, for status displays.
const Suite = "AES-256-GCM, HKDF-SHA512 (CNSA 2.0)"

// SealedMarker is what the marker of a state root holds once every store
// in it is sealed with the current key in the current format: the key
// fingerprint and the format label. "" when encryption is off. A marker
// left by a release that wrote an earlier format does not match, which is
// what sends an upgraded installation through one more migration pass.
func SealedMarker() string {
	fp := KeyFingerprint()
	if fp == "" {
		return ""
	}
	return fp + " " + v3Label
}

// v3LineHead is how the base64 of every version-3 payload starts: the
// header is 15 bytes, which encode to exactly 20 characters.
var v3LineHead = base64.StdEncoding.EncodeToString([]byte(MagicV3))

// LineIsCurrentFormat reports, without decrypting, whether a record of a
// line-oriented store (linePrefix + base64 payload) is sealed in the
// current format.
func LineIsCurrentFormat(line, linePrefix string) bool {
	return strings.HasPrefix(line, linePrefix) && strings.HasPrefix(line[len(linePrefix):], v3LineHead)
}
