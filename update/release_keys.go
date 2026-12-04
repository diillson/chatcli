/*
 * ChatCLI - Command Line Interface for LLM interaction
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */
package update

// releaseKey is one release signing key: the two public halves of a hybrid
// key (pkg/pqsign), each as standard base64.
type releaseKey struct {
	// Ed25519 is the 32-byte Ed25519 public key.
	Ed25519 string
	// MLDSA87 is the 2592-byte ML-DSA-87 public key.
	MLDSA87 string
}

// releaseSigningKeys lists the hybrid keys that sign checksums-sha512.txt
// of every GitHub release. A release is accepted only when both halves of
// one key verify: Ed25519 and ML-DSA-87 (FIPS 204, CNSA 2.0), so forging a
// release takes breaking both.
//
// The private seeds live only as secrets of the production environment of
// the release workflow: CHATCLI_RELEASE_SIGNING_KEY (Ed25519) and
// CHATCLI_RELEASE_SIGNING_KEY_MLDSA87 (ML-DSA-87). The workflow runs
// `releasesign sign-hybrid checksums-sha512.txt` and publishes the
// signature next to the manifest.
//
// The Ed25519 half also signs checksums.txt for binaries released before
// the hybrid signature, which verify that file alone; the workflow reads
// the key for that check from this file.
//
// More than one entry is allowed so a key can be rotated: ship a build that
// trusts old and new keys, switch the workflow to the new seeds, then drop
// the old key in a later release.
//
// The Ed25519 half was generated on 2026-10-11 and the ML-DSA-87 half on
// 2026-12-04.
var releaseSigningKeys = []releaseKey{
	{
		Ed25519: "fGzwHE08ZsW5iNNVnGO23S6dwCi3UHa8SK9+UU7YQQ4=",
		MLDSA87: "" +
			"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" +
			"Ka7K+ZWjnnCwlU0/dmQSPSDbdGDPS3G4JBOY",
	},
}
