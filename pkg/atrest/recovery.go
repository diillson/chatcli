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
	"encoding/json"
	"errors"
	"fmt"

	"golang.org/x/crypto/argon2"
)

// A recovery file holds the recovery key (RecoveryKey) sealed with a
// passphrase the user chooses, so it can be kept anywhere — a USB stick, a
// cloud drive — without exposing the key: the file alone opens nothing.
//
// The passphrase is stretched into an AES-256-GCM key with a random salt
// per file and the parameters stored in the file, so they can be raised
// later. Version 2 (written today) stretches with Argon2id and with
// PBKDF2-HMAC-SHA512 and combines both with HKDF-SHA512, the same
// construction the at-rest passphrase path uses (v3Master): memory-hard
// against guessing hardware, and derived by NIST-approved functions over
// SHA-512. Version 1 (Argon2id alone) keeps opening. The format name and
// the parameters are authenticated data, so tampering with either fails
// the open.

const (
	// RecoveryFileFormat names version 1 of the recovery file.
	RecoveryFileFormat = "chatcli-recovery-v1"
	// MinRecoveryPassphrase is the shortest passphrase a recovery file
	// accepts: the file may end up anywhere, and only the passphrase and
	// Argon2id stand between it and the data.
	MinRecoveryPassphrase = 12
	// RecoveryFileFormatV2 names version 2 of the recovery file, the one
	// SealRecoveryKey writes.
	RecoveryFileFormatV2 = "chatcli-recovery-v2"

	recoveryKDFV1 = "argon2id"
	recoveryKDFV2 = "argon2id+pbkdf2-hmac-sha512"
	// recoveryIterations is the PBKDF2 work factor of new files, heavier
	// than the at-rest stretch for the same reason the Argon2id cost is.
	recoveryIterations = 600_000
	// recoveryMaxIterations bounds what a file may ask of the opener.
	recoveryMaxIterations = 10_000_000
)

// Argon2id parameters for recovery files: deliberately heavier than the
// at-rest passphrase stretch, since a recovery file is opened once in a
// while and is the copy most likely to leave the machine.
const (
	recoveryTime    = 4
	recoveryMemory  = 128 * 1024
	recoveryThreads = 4
)

// ErrRecoveryPassphrase reports a passphrase that does not open the file
// (or a file that was modified).
var ErrRecoveryPassphrase = errors.New("wrong passphrase, or the recovery file was modified")

// recoveryFile is the on-disk JSON.
type recoveryFile struct {
	Format      string `json:"format"`
	KDF         string `json:"kdf"`
	Time        uint32 `json:"time"`
	Memory      uint32 `json:"memory_kib"`
	Threads     uint8  `json:"threads"`
	Iterations  uint32 `json:"pbkdf2_iterations,omitempty"`
	Salt        []byte `json:"salt"`
	Nonce       []byte `json:"nonce"`
	Ciphertext  []byte `json:"ciphertext"`
	Fingerprint string `json:"fingerprint,omitempty"`
}

// SealRecoveryKey seals key with passphrase into a recovery file.
// fingerprint (the key's display fingerprint) is stored in clear so the
// user can tell which installation a file belongs to.
func SealRecoveryKey(key, passphrase, fingerprint string) ([]byte, error) {
	if len(passphrase) < MinRecoveryPassphrase {
		return nil, fmt.Errorf("passphrase shorter than %d characters", MinRecoveryPassphrase)
	}
	if key == "" {
		return nil, errors.New("empty recovery key")
	}
	f := recoveryFile{
		Format: RecoveryFileFormatV2, KDF: recoveryKDFV2,
		Time: recoveryTime, Memory: recoveryMemory, Threads: recoveryThreads,
		Iterations: recoveryIterations,
		Salt:       make([]byte, 32), Fingerprint: fingerprint,
	}
	if _, err := rand.Read(f.Salt); err != nil {
		return nil, err
	}
	gcm, err := recoveryAEAD(passphrase, f)
	if err != nil {
		return nil, err
	}
	f.Nonce = make([]byte, gcm.NonceSize())
	if _, err := rand.Read(f.Nonce); err != nil {
		return nil, err
	}
	f.Ciphertext = gcm.Seal(nil, f.Nonce, []byte(key), recoveryAAD(f))
	return json.MarshalIndent(f, "", "  ")
}

// OpenRecoveryKey opens a recovery file with passphrase and returns the
// recovery key.
func OpenRecoveryKey(data []byte, passphrase string) (string, error) {
	var f recoveryFile
	if err := json.Unmarshal(data, &f); err != nil {
		return "", fmt.Errorf("not a ChatCLI recovery file: %w", err)
	}
	if err := f.check(); err != nil {
		return "", err
	}
	gcm, err := recoveryAEAD(passphrase, f)
	if err != nil {
		return "", err
	}
	if len(f.Nonce) != gcm.NonceSize() {
		return "", errors.New("recovery file nonce has the wrong size")
	}
	plain, err := gcm.Open(nil, f.Nonce, f.Ciphertext, recoveryAAD(f))
	if err != nil {
		return "", ErrRecoveryPassphrase
	}
	return string(plain), nil
}

// check validates the format and bounds the parameters before any KDF
// runs: a crafted file must not make the opener allocate gigabytes or spin
// for minutes.
func (f recoveryFile) check() error {
	v1 := f.Format == RecoveryFileFormat && f.KDF == recoveryKDFV1
	v2 := f.Format == RecoveryFileFormatV2 && f.KDF == recoveryKDFV2
	if !v1 && !v2 {
		return fmt.Errorf("unsupported recovery file format %q", f.Format)
	}
	if f.Time == 0 || f.Time > 16 || f.Memory < 8*1024 || f.Memory > 1024*1024 || f.Threads == 0 || len(f.Salt) < 16 || len(f.Salt) > 64 {
		return errors.New("recovery file parameters out of range")
	}
	if v1 && f.Iterations != 0 {
		return errors.New("recovery file parameters out of range")
	}
	if v2 && (f.Iterations < 100_000 || f.Iterations > recoveryMaxIterations) {
		return errors.New("recovery file parameters out of range")
	}
	return nil
}

// recoveryFileKey derives the file key from the passphrase: Argon2id alone for
// version 1, Argon2id and PBKDF2-HMAC-SHA512 combined by HKDF-SHA512 for
// version 2.
func recoveryFileKey(passphrase string, f recoveryFile) ([]byte, error) {
	if f.Format == RecoveryFileFormat {
		return argon2.IDKey([]byte(passphrase), f.Salt, f.Time, f.Memory, f.Threads, 32), nil
	}
	hard := argon2.IDKey([]byte(passphrase), f.Salt, f.Time, f.Memory, f.Threads, sha512.Size)
	approved, err := pbkdf2.Key(sha512.New, passphrase, f.Salt, int(f.Iterations), sha512.Size)
	if err != nil {
		return nil, err
	}
	return hkdf.Key(sha512.New, append(hard, approved...), f.Salt, RecoveryFileFormatV2, 32)
}

// recoveryAEAD builds the cipher that seals the recovery key.
func recoveryAEAD(passphrase string, f recoveryFile) (cipher.AEAD, error) {
	key, err := recoveryFileKey(passphrase, f)
	if err != nil {
		return nil, err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(block)
}

// recoveryAAD binds the format, the KDF parameters, the salt and the
// fingerprint: changing any of them makes the file fail to open.
func recoveryAAD(f recoveryFile) []byte {
	if f.Format == RecoveryFileFormatV2 {
		return []byte(fmt.Sprintf("%s|%s|%d|%d|%d|%d|%x|%s", f.Format, f.KDF, f.Time, f.Memory, f.Threads, f.Iterations, f.Salt, f.Fingerprint))
	}
	return []byte(fmt.Sprintf("%s|%s|%d|%d|%d|%x|%s", f.Format, f.KDF, f.Time, f.Memory, f.Threads, f.Salt, f.Fingerprint))
}
