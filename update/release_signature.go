/*
 * ChatCLI - Command Line Interface for LLM interaction
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */
package update

import (
	"encoding/base64"
	"errors"
	"fmt"

	"github.com/diillson/chatcli/pkg/pqsign"
)

const (
	// ReleaseChecksumsPurpose is the purpose the hybrid signature of the
	// release manifest is made for (pkg/pqsign): a signature made for any
	// other use does not verify as a release.
	ReleaseChecksumsPurpose = "release-checksums"

	// checksumsAsset is the release manifest the self-updater trusts: the
	// SHA-512 of every binary, in the sha512sum format.
	checksumsAsset = "checksums-sha512.txt"
	// checksumsSigAsset is its hybrid signature.
	checksumsSigAsset = checksumsAsset + ".sig"
)

// errMalformedSignature marks a signature asset that is not a well-formed
// hybrid signature block.
var errMalformedSignature = errors.New("malformed release signature")

// errUntrustedSignature: well-formed, but no embedded key verifies it.
var errUntrustedSignature = errors.New("no trusted release key verifies the signature")

// trustedReleaseKeys decodes the embedded release keys. A malformed entry is
// a build defect and is reported rather than skipped, so a broken key list
// can never degrade into "trust whatever key decoded".
func trustedReleaseKeys() ([]pqsign.PublicKey, error) {
	if len(releaseSigningKeys) == 0 {
		return nil, ErrNoReleaseKeys
	}
	keys := make([]pqsign.PublicKey, 0, len(releaseSigningKeys))
	for i, enc := range releaseSigningKeys {
		ed, err := base64.StdEncoding.DecodeString(enc.Ed25519)
		if err != nil {
			return nil, fmt.Errorf("update: embedded release key %d: Ed25519 half is not base64", i)
		}
		ml, err := base64.StdEncoding.DecodeString(enc.MLDSA87)
		if err != nil {
			return nil, fmt.Errorf("update: embedded release key %d: ML-DSA-87 half is not base64", i)
		}
		key, err := pqsign.NewPublicKey(ed, ml)
		if err != nil {
			return nil, fmt.Errorf("update: embedded release key %d: %w", i, err)
		}
		keys = append(keys, key)
	}
	return keys, nil
}

// verifyReleaseSignature checks sigFile, a hybrid signature block, over the
// exact bytes of content against every trusted key. Both halves (Ed25519
// and ML-DSA-87) must verify under the same key; any one key is enough.
func verifyReleaseSignature(content, sigFile []byte, keys []pqsign.PublicKey) error {
	sig, err := pqsign.ParseSignature(sigFile)
	if err != nil {
		return errMalformedSignature
	}
	digest := pqsign.Digest(content)
	for _, k := range keys {
		if pqsign.VerifyDigest(k, ReleaseChecksumsPurpose, digest, sig) == nil {
			return nil
		}
	}
	return errUntrustedSignature
}

// VerifyReleaseChecksums reports whether sigFile is a hybrid signature of
// content under a release key embedded in this build: the check the
// self-updater runs before it reads a single digest. The release workflow
// calls it (tools/releasesign verify-embedded) so a release whose
// signature the shipped binaries would refuse is never published.
func VerifyReleaseChecksums(content, sigFile []byte) error {
	keys, err := trustedReleaseKeys()
	if err != nil {
		return err
	}
	return verifyReleaseSignature(content, sigFile, keys)
}
