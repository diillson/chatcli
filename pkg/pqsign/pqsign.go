/*
 * ChatCLI - Command Line Interface for LLM interaction
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */

// Package pqsign is the hybrid signature ChatCLI authenticates software
// with: releases and plugins. A hybrid key is an Ed25519 key and an
// ML-DSA-87 key (FIPS 204, the signature algorithm of CNSA 2.0), and a
// hybrid signature is one signature from each over the same message. It
// verifies only when both do.
//
// Requiring both is the point. A quantum computer that breaks Ed25519
// still has to forge ML-DSA-87, and a flaw found in the much younger
// ML-DSA still leaves Ed25519 standing, so the pair is at least as strong
// as the stronger of the two for as long as either holds.
//
// What is signed is never the content itself but a short statement about
// it:
//
//	chatcli-signature-v2
//	<purpose>
//	<fingerprint of the signing key>
//	<hex SHA-512 of the content>
//
// The purpose keeps a signature made for one use (a release manifest) from
// being replayed as another (a plugin). The fingerprint covers both public
// keys, so each half of the signature names the pair it belongs to: an
// Ed25519 signature cannot be lifted out and combined with another
// ML-DSA key. ML-DSA additionally receives the purpose as its FIPS 204
// context string.
package pqsign

import (
	"bytes"
	"crypto/ed25519"
	"crypto/mldsa"
	"crypto/rand"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"strings"
)

const (
	// Scheme names the hybrid construction in signature files and status
	// displays.
	Scheme = "ed25519+ml-dsa-87"
	// Header is the first line of a signature block.
	Header = "chatcli-signature-v2"

	fieldEd25519 = "ed25519"
	fieldMLDSA   = "ml-dsa-87"

	statementHeader = Header
	keyDomain       = "chatcli-hybrid-key-v1"
	contextPrefix   = "chatcli/"

	// MLDSASeedSize is the size of an ML-DSA private seed.
	MLDSASeedSize = mldsa.PrivateKeySize
	// DigestSize is the size of the content digest a statement carries.
	DigestSize = sha512.Size
)

var (
	// ErrNotHybrid reports a key that lacks the ML-DSA-87 half where a
	// hybrid key is required.
	ErrNotHybrid = errors.New("pqsign: key has no ML-DSA-87 component")
	// ErrVerification reports a signature that does not verify. Which half
	// failed is deliberately not said: both are required, and telling them
	// apart would only help someone probing one of them.
	ErrVerification = errors.New("pqsign: hybrid signature does not verify")
	// ErrMalformed reports a signature block that cannot be parsed.
	ErrMalformed = errors.New("pqsign: malformed signature")
	// ErrNoSignature reports data that holds no signature block at all.
	ErrNoSignature = errors.New("pqsign: no hybrid signature present")
)

// PublicKey is a verification key. MLDSA is nil for a classical key, which
// identifies a signer of the earlier Ed25519-only formats and can never
// verify a hybrid signature.
type PublicKey struct {
	Ed25519 ed25519.PublicKey
	MLDSA   *mldsa.PublicKey
}

// Hybrid reports whether the key has both halves.
func (k PublicKey) Hybrid() bool {
	return len(k.Ed25519) == ed25519.PublicKeySize && k.MLDSA != nil
}

// Fingerprint renders the key the way people compare it. A classical key
// keeps the form it always had, SHA256:<unpadded base64>, so fingerprints
// already pinned or announced stay valid. A hybrid key is
// SHA512:<unpadded base64> over both public keys.
func (k PublicKey) Fingerprint() string {
	if !k.Hybrid() {
		sum := sha256.Sum256(k.Ed25519)
		return "SHA256:" + base64.RawStdEncoding.EncodeToString(sum[:])
	}
	h := sha512.New()
	h.Write([]byte(keyDomain))
	h.Write([]byte{0})
	h.Write(k.Ed25519)
	h.Write(k.MLDSA.Bytes())
	return "SHA512:" + base64.RawStdEncoding.EncodeToString(h.Sum(nil))
}

// Classical returns the key reduced to its Ed25519 half: the identity the
// same signer had before it became hybrid.
func (k PublicKey) Classical() PublicKey {
	return PublicKey{Ed25519: k.Ed25519}
}

// Equal reports whether two keys have the same halves.
func (k PublicKey) Equal(o PublicKey) bool {
	if !bytes.Equal(k.Ed25519, o.Ed25519) || (k.MLDSA == nil) != (o.MLDSA == nil) {
		return false
	}
	return k.MLDSA == nil || k.MLDSA.Equal(o.MLDSA)
}

// PrivateKey is a hybrid signing key.
type PrivateKey struct {
	Ed25519 ed25519.PrivateKey
	MLDSA   *mldsa.PrivateKey
}

// GenerateKey creates a hybrid key from the system's random source.
func GenerateKey() (PrivateKey, error) {
	_, ed, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return PrivateKey{}, fmt.Errorf("pqsign: generating Ed25519 key: %w", err)
	}
	ml, err := mldsa.GenerateKey(mldsa.MLDSA87())
	if err != nil {
		return PrivateKey{}, fmt.Errorf("pqsign: generating ML-DSA-87 key: %w", err)
	}
	return PrivateKey{Ed25519: ed, MLDSA: ml}, nil
}

// NewPrivateKey builds a hybrid key from its two 32-byte seeds.
func NewPrivateKey(ed25519Seed, mldsaSeed []byte) (PrivateKey, error) {
	if len(ed25519Seed) != ed25519.SeedSize {
		return PrivateKey{}, fmt.Errorf("pqsign: Ed25519 seed must be %d bytes", ed25519.SeedSize)
	}
	ml, err := mldsa.NewPrivateKey(mldsa.MLDSA87(), mldsaSeed)
	if err != nil {
		return PrivateKey{}, fmt.Errorf("pqsign: ML-DSA-87 seed: %w", err)
	}
	return PrivateKey{Ed25519: ed25519.NewKeyFromSeed(ed25519Seed), MLDSA: ml}, nil
}

// Hybrid reports whether the key has both halves.
func (k PrivateKey) Hybrid() bool {
	return len(k.Ed25519) == ed25519.PrivateKeySize && k.MLDSA != nil
}

// Public returns the verification key.
func (k PrivateKey) Public() PublicKey {
	pub := PublicKey{}
	if len(k.Ed25519) == ed25519.PrivateKeySize {
		pub.Ed25519 = k.Ed25519.Public().(ed25519.PublicKey)
	}
	if k.MLDSA != nil {
		pub.MLDSA = k.MLDSA.PublicKey()
	}
	return pub
}

// NewPublicKey builds a hybrid verification key from the raw encodings of
// its halves.
func NewPublicKey(ed25519Key, mldsaKey []byte) (PublicKey, error) {
	if len(ed25519Key) != ed25519.PublicKeySize {
		return PublicKey{}, fmt.Errorf("pqsign: Ed25519 public key must be %d bytes", ed25519.PublicKeySize)
	}
	ml, err := mldsa.NewPublicKey(mldsa.MLDSA87(), mldsaKey)
	if err != nil {
		return PublicKey{}, fmt.Errorf("pqsign: ML-DSA-87 public key: %w", err)
	}
	return PublicKey{Ed25519: ed25519.PublicKey(append([]byte(nil), ed25519Key...)), MLDSA: ml}, nil
}

// Signature is a detached hybrid signature.
type Signature struct {
	Ed25519 []byte
	MLDSA   []byte
}

// Digest returns the SHA-512 of content, the digest a statement carries.
func Digest(content []byte) [DigestSize]byte {
	return sha512.Sum512(content)
}

// DigestReader is Digest for content that is streamed.
func DigestReader(r io.Reader) ([DigestSize]byte, error) {
	var out [DigestSize]byte
	h := sha512.New()
	if _, err := io.Copy(h, r); err != nil {
		return out, err
	}
	copy(out[:], h.Sum(nil))
	return out, nil
}

// validPurpose keeps a purpose to what fits a line of the statement and
// the 255-byte ML-DSA context.
func validPurpose(purpose string) bool {
	if purpose == "" || len(purpose) > 64 {
		return false
	}
	for _, r := range purpose {
		if (r < 'a' || r > 'z') && (r < '0' || r > '9') && r != '-' {
			return false
		}
	}
	return true
}

// statement is the message both halves sign.
func statement(purpose, fingerprint string, digest [DigestSize]byte) []byte {
	return []byte(statementHeader + "\n" + purpose + "\n" + fingerprint + "\n" + hex.EncodeToString(digest[:]) + "\n")
}

// Sign signs content for purpose with both halves of key.
func Sign(key PrivateKey, purpose string, content []byte) (Signature, error) {
	return SignDigest(key, purpose, Digest(content))
}

// SignDigest is Sign for content already hashed with Digest.
func SignDigest(key PrivateKey, purpose string, digest [DigestSize]byte) (Signature, error) {
	if !key.Hybrid() {
		return Signature{}, ErrNotHybrid
	}
	if !validPurpose(purpose) {
		return Signature{}, fmt.Errorf("pqsign: invalid purpose %q", purpose)
	}
	pub := key.Public()
	msg := statement(purpose, pub.Fingerprint(), digest)
	ml, err := key.MLDSA.Sign(nil, msg, &mldsa.Options{Context: contextPrefix + purpose})
	if err != nil {
		return Signature{}, fmt.Errorf("pqsign: ML-DSA-87 signing: %w", err)
	}
	sig := Signature{Ed25519: ed25519.Sign(key.Ed25519, msg), MLDSA: ml}
	// A signature that does not verify must never be published: check the
	// pair against the public key before handing it out.
	if err := VerifyDigest(pub, purpose, digest, sig); err != nil {
		return Signature{}, fmt.Errorf("pqsign: signature self-check failed: %w", err)
	}
	return sig, nil
}

// Verify checks that sig is a hybrid signature of content for purpose
// under key. Both halves must verify.
func Verify(key PublicKey, purpose string, content []byte, sig Signature) error {
	return VerifyDigest(key, purpose, Digest(content), sig)
}

// VerifyDigest is Verify for content already hashed with Digest.
func VerifyDigest(key PublicKey, purpose string, digest [DigestSize]byte, sig Signature) error {
	if !key.Hybrid() {
		return ErrNotHybrid
	}
	if !validPurpose(purpose) {
		return fmt.Errorf("pqsign: invalid purpose %q", purpose)
	}
	if len(sig.Ed25519) != ed25519.SignatureSize || len(sig.MLDSA) != mldsa.MLDSA87SignatureSize {
		return ErrMalformed
	}
	msg := statement(purpose, key.Fingerprint(), digest)
	// Both halves are always evaluated, so the time taken does not say
	// which one failed.
	edOK := ed25519.Verify(key.Ed25519, msg, sig.Ed25519)
	mlErr := mldsa.Verify(key.MLDSA, msg, sig.MLDSA, &mldsa.Options{Context: contextPrefix + purpose})
	if !edOK || mlErr != nil {
		return ErrVerification
	}
	return nil
}

// Marshal renders the signature block:
//
//	chatcli-signature-v2 ed25519+ml-dsa-87
//	ed25519: <base64>
//	ml-dsa-87: <base64>
func (s Signature) Marshal() []byte {
	var b strings.Builder
	b.WriteString(Header + " " + Scheme + "\n")
	b.WriteString(fieldEd25519 + ": " + base64.StdEncoding.EncodeToString(s.Ed25519) + "\n")
	b.WriteString(fieldMLDSA + ": " + base64.StdEncoding.EncodeToString(s.MLDSA) + "\n")
	return []byte(b.String())
}

// ParseSignature reads the signature block out of data. The block may be
// preceded by other lines (a plugin signature file starts with the
// signature of the earlier format, kept for older verifiers); comment
// lines starting with '#' are skipped. ErrNoSignature means there is no
// block; ErrMalformed means there is one and it is not well formed.
func ParseSignature(data []byte) (Signature, error) {
	var sig Signature
	lines := strings.Split(strings.ReplaceAll(string(data), "\r\n", "\n"), "\n")
	start := -1
	for i, line := range lines {
		if strings.HasPrefix(line, Header+" ") || line == Header {
			start = i
			break
		}
	}
	if start < 0 {
		return sig, ErrNoSignature
	}
	if strings.TrimSpace(strings.TrimPrefix(lines[start], Header)) != Scheme {
		return sig, fmt.Errorf("%w: unsupported scheme", ErrMalformed)
	}
	for _, line := range lines[start+1:] {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		name, value, ok := strings.Cut(line, ":")
		if !ok {
			return sig, fmt.Errorf("%w: unexpected line", ErrMalformed)
		}
		raw, err := base64.StdEncoding.DecodeString(strings.TrimSpace(value))
		if err != nil {
			return sig, fmt.Errorf("%w: %s is not base64", ErrMalformed, name)
		}
		switch name {
		case fieldEd25519:
			if sig.Ed25519 != nil {
				return sig, fmt.Errorf("%w: duplicate %s", ErrMalformed, name)
			}
			sig.Ed25519 = raw
		case fieldMLDSA:
			if sig.MLDSA != nil {
				return sig, fmt.Errorf("%w: duplicate %s", ErrMalformed, name)
			}
			sig.MLDSA = raw
		default:
			return sig, fmt.Errorf("%w: unknown field %q", ErrMalformed, name)
		}
	}
	if len(sig.Ed25519) != ed25519.SignatureSize || len(sig.MLDSA) != mldsa.MLDSA87SignatureSize {
		return sig, fmt.Errorf("%w: a hybrid signature needs both halves at full size", ErrMalformed)
	}
	return sig, nil
}
