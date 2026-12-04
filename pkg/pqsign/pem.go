/*
 * ChatCLI - Command Line Interface for LLM interaction
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */

package pqsign

import (
	"crypto/ed25519"
	"crypto/mldsa"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"fmt"
)

// Key files are PEM with one block per half, Ed25519 first: PKIX
// "PUBLIC KEY" blocks for a verification key, PKCS#8 "PRIVATE KEY" blocks
// for a signing key. A reader of the earlier Ed25519-only format decodes
// the first block and finds the key it expects, so a hybrid key file keeps
// working with it.
const (
	pemPublic  = "PUBLIC KEY"
	pemPrivate = "PRIVATE KEY"
)

// ErrNoKey reports PEM data that holds no usable key.
var ErrNoKey = errors.New("pqsign: no key found")

// MarshalPublicKeyPEM encodes a verification key: one PKIX block for a
// classical key, two for a hybrid one.
func MarshalPublicKeyPEM(key PublicKey) ([]byte, error) {
	if len(key.Ed25519) != ed25519.PublicKeySize {
		return nil, ErrNoKey
	}
	der, err := x509.MarshalPKIXPublicKey(key.Ed25519)
	if err != nil {
		return nil, fmt.Errorf("pqsign: encoding Ed25519 public key: %w", err)
	}
	out := pem.EncodeToMemory(&pem.Block{Type: pemPublic, Bytes: der})
	if key.MLDSA == nil {
		return out, nil
	}
	der, err = x509.MarshalPKIXPublicKey(key.MLDSA)
	if err != nil {
		return nil, fmt.Errorf("pqsign: encoding ML-DSA-87 public key: %w", err)
	}
	return append(out, pem.EncodeToMemory(&pem.Block{Type: pemPublic, Bytes: der})...), nil
}

// ParsePublicKeyPEM decodes a verification key written by
// MarshalPublicKeyPEM. A file with only the Ed25519 block yields a
// classical key. More than one key of a kind, an ML-DSA key of another
// parameter set or a key of any other algorithm is an error: a key file
// says exactly who the signer is, or it says nothing.
func ParsePublicKeyPEM(data []byte) (PublicKey, error) {
	var key PublicKey
	for {
		var block *pem.Block
		block, data = pem.Decode(data)
		if block == nil {
			break
		}
		if block.Type != pemPublic {
			return PublicKey{}, fmt.Errorf("pqsign: unexpected PEM block %q", block.Type)
		}
		parsed, err := x509.ParsePKIXPublicKey(block.Bytes)
		if err != nil {
			return PublicKey{}, fmt.Errorf("pqsign: parsing public key: %w", err)
		}
		switch k := parsed.(type) {
		case ed25519.PublicKey:
			if key.Ed25519 != nil {
				return PublicKey{}, errors.New("pqsign: more than one Ed25519 public key")
			}
			key.Ed25519 = k
		case *mldsa.PublicKey:
			if key.MLDSA != nil {
				return PublicKey{}, errors.New("pqsign: more than one ML-DSA public key")
			}
			if k.Parameters() != mldsa.MLDSA87() {
				return PublicKey{}, fmt.Errorf("pqsign: %s is not accepted, the hybrid key uses ML-DSA-87", k.Parameters())
			}
			key.MLDSA = k
		default:
			return PublicKey{}, fmt.Errorf("pqsign: unsupported public key type %T", parsed)
		}
	}
	if key.Ed25519 == nil {
		return PublicKey{}, ErrNoKey
	}
	return key, nil
}

// MarshalPrivateKeyPEM encodes a signing key as PKCS#8 blocks.
func MarshalPrivateKeyPEM(key PrivateKey) ([]byte, error) {
	if len(key.Ed25519) != ed25519.PrivateKeySize {
		return nil, ErrNoKey
	}
	der, err := x509.MarshalPKCS8PrivateKey(key.Ed25519)
	if err != nil {
		return nil, fmt.Errorf("pqsign: encoding Ed25519 private key: %w", err)
	}
	out := pem.EncodeToMemory(&pem.Block{Type: pemPrivate, Bytes: der})
	if key.MLDSA == nil {
		return out, nil
	}
	der, err = x509.MarshalPKCS8PrivateKey(key.MLDSA)
	if err != nil {
		return nil, fmt.Errorf("pqsign: encoding ML-DSA-87 private key: %w", err)
	}
	return append(out, pem.EncodeToMemory(&pem.Block{Type: pemPrivate, Bytes: der})...), nil
}

// ParsePrivateKeyPEM decodes a signing key written by MarshalPrivateKeyPEM,
// with the same strictness as ParsePublicKeyPEM. A file with only the
// Ed25519 block yields a classical key (Hybrid reports false).
func ParsePrivateKeyPEM(data []byte) (PrivateKey, error) {
	var key PrivateKey
	for {
		var block *pem.Block
		block, data = pem.Decode(data)
		if block == nil {
			break
		}
		if block.Type != pemPrivate && block.Type != "ED25519 PRIVATE KEY" {
			return PrivateKey{}, fmt.Errorf("pqsign: unexpected PEM block %q", block.Type)
		}
		parsed, err := x509.ParsePKCS8PrivateKey(block.Bytes)
		if err != nil {
			return PrivateKey{}, fmt.Errorf("pqsign: parsing private key: %w", err)
		}
		switch k := parsed.(type) {
		case ed25519.PrivateKey:
			if key.Ed25519 != nil {
				return PrivateKey{}, errors.New("pqsign: more than one Ed25519 private key")
			}
			key.Ed25519 = k
		case *mldsa.PrivateKey:
			if key.MLDSA != nil {
				return PrivateKey{}, errors.New("pqsign: more than one ML-DSA private key")
			}
			if k.PublicKey().Parameters() != mldsa.MLDSA87() {
				return PrivateKey{}, fmt.Errorf("pqsign: %s is not accepted, the hybrid key uses ML-DSA-87", k.PublicKey().Parameters())
			}
			key.MLDSA = k
		default:
			return PrivateKey{}, fmt.Errorf("pqsign: unsupported private key type %T", parsed)
		}
	}
	if key.Ed25519 == nil {
		return PrivateKey{}, ErrNoKey
	}
	return key, nil
}
