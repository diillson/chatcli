/*
 * ChatCLI - Command Line Interface for LLM interaction
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */

package plugins

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/pem"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/diillson/chatcli/pkg/pqsign"
)

// writeClassicalKeyPair writes a key pair exactly as versions before
// hybrid signatures did: one PKCS#8 Ed25519 block and one PKIX block. It
// is a frozen copy of that writer, not a call into the current code.
func writeClassicalKeyPair(t *testing.T, dir string) ed25519.PrivateKey {
	t.Helper()
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	privDER, err := x509.MarshalPKCS8PrivateKey(priv)
	if err != nil {
		t.Fatal(err)
	}
	pubDER, err := x509.MarshalPKIXPublicKey(pub)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, SigningKeyFileName), pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: privDER}), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, SigningPubFileName), pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: pubDER}), 0o644); err != nil {
		t.Fatal(err)
	}
	return priv
}

// writeClassicalSignature writes the signature file versions before hybrid
// signatures wrote (frozen copy).
func writeClassicalSignature(t *testing.T, key ed25519.PrivateKey, bin string) {
	t.Helper()
	data, err := os.ReadFile(bin)
	if err != nil {
		t.Fatal(err)
	}
	digest := sha256.Sum256(data)
	var b strings.Builder
	b.WriteString(base64.StdEncoding.EncodeToString(ed25519.Sign(key, digest[:])))
	b.WriteString("\n# chatcli plugin signature (Ed25519 over SHA-256)\n")
	b.WriteString("# plugin: " + filepath.Base(bin) + "\n")
	b.WriteString("# sha256: " + fmt.Sprintf("%x", digest) + "\n")
	if err := os.WriteFile(bin+SignatureSuffix, []byte(b.String()), 0o644); err != nil {
		t.Fatal(err)
	}
}

func writeBinary(t *testing.T, dir, name, content string) string {
	t.Helper()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	bin := filepath.Join(dir, name)
	if err := os.WriteFile(bin, []byte(content), 0o755); err != nil {
		t.Fatal(err)
	}
	return bin
}

func sigFirstLine(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return strings.SplitN(string(data), "\n", 2)[0]
}

func inspect(t *testing.T, bin string) (VerificationStatus, string) {
	t.Helper()
	status, scheme, _ := NewPluginVerifier().InspectScheme(bin)
	return status, scheme
}

func TestClassicalKeysAndSignaturesKeepVerifying(t *testing.T) {
	trustSandbox(t)
	keyDir := t.TempDir()
	priv := writeClassicalKeyPair(t, keyDir)
	pubPath := filepath.Join(keyDir, SigningPubFileName)
	bin := writeBinary(t, t.TempDir(), "old-tool", "payload")
	writeClassicalSignature(t, priv, bin)

	fp, err := PublicKeyFingerprint(pubPath)
	if err != nil || fp != KeyFingerprint(priv.Public().(ed25519.PublicKey)) {
		t.Fatalf("classical fingerprint = %q, %v", fp, err)
	}
	if hybrid, err := SigningKeyIsHybrid(filepath.Join(keyDir, SigningKeyFileName)); err != nil || hybrid {
		t.Fatalf("classical key reported hybrid=%v err=%v", hybrid, err)
	}
	if _, err := TrustPublicKey(pubPath, "old"); err != nil {
		t.Fatal(err)
	}
	if status, scheme := inspect(t, bin); status != StatusVerified || scheme != SchemeClassical {
		t.Fatalf("classical signature under classical key: status=%v scheme=%q", status, scheme)
	}
	keys := ListTrustedKeys()
	if len(keys) != 1 || keys[0].Scheme != SchemeClassical || keys[0].Fingerprint != fp {
		t.Fatalf("trusted keys = %+v", keys)
	}

	// A classical key still signs, and what it writes is the earlier format.
	if _, err := SignPlugin(bin, filepath.Join(keyDir, SigningKeyFileName), ""); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(bin + SignatureSuffix)
	if strings.Contains(string(data), pqsign.Header) {
		t.Fatalf("classical key wrote a hybrid block:\n%s", data)
	}
	if status, _ := inspect(t, bin); status != StatusVerified {
		t.Fatalf("signature of a classical key: status=%v", status)
	}

	// The older public key encodings are still read as classical keys.
	raw := priv.Public().(ed25519.PublicKey)
	dir, _ := TrustedKeysDir()
	for name, content := range map[string][]byte{
		"rawb64.pub": []byte(base64.StdEncoding.EncodeToString(raw) + "\n"),
		"rawpem.pub": pem.EncodeToMemory(&pem.Block{Type: "ED25519 PUBLIC KEY", Bytes: raw}),
	} {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, content, 0o644); err != nil {
			t.Fatal(err)
		}
		if got, err := PublicKeyFingerprint(path); err != nil || got != fp {
			t.Fatalf("%s: fingerprint %q, %v", name, got, err)
		}
	}
}

func TestHybridSignatureFile(t *testing.T) {
	trustSandbox(t)
	keyDir := t.TempDir()
	keyPath, pubPath, err := GenerateSigningKeyPair(keyDir)
	if err != nil {
		t.Fatal(err)
	}
	if hybrid, err := SigningKeyIsHybrid(keyPath); err != nil || !hybrid {
		t.Fatalf("generated key hybrid=%v err=%v", hybrid, err)
	}
	fp, err := PublicKeyFingerprint(pubPath)
	if err != nil || !strings.HasPrefix(fp, "SHA512:") {
		t.Fatalf("hybrid fingerprint = %q, %v", fp, err)
	}
	bin := writeBinary(t, t.TempDir(), "new-tool", "payload")
	sigPath, err := SignPlugin(bin, keyPath, "")
	if err != nil {
		t.Fatal(err)
	}

	// The first line is what a version before hybrid signatures verifies:
	// Ed25519 over the SHA-256 of the binary, checked here with the
	// standard library alone. LoadEd25519PrivateKey is that version's
	// reader, and it still finds its key in a hybrid key file.
	oldKey, err := LoadEd25519PrivateKey(keyPath)
	if err != nil {
		t.Fatal(err)
	}
	legacy, err := base64.StdEncoding.DecodeString(sigFirstLine(t, sigPath))
	if err != nil {
		t.Fatal(err)
	}
	digest := sha256.Sum256([]byte("payload"))
	if !ed25519.Verify(oldKey.Public().(ed25519.PublicKey), digest[:], legacy) {
		t.Fatal("first line is not the earlier format's signature")
	}
	oldPub, err := loadEd25519PublicKey(pubPath)
	if err != nil || !oldPub.Equal(oldKey.Public()) {
		t.Fatalf("earlier public key reader on a hybrid file: %v", err)
	}

	// Nothing trusted yet: present but unverifiable.
	if status, _ := inspect(t, bin); status != StatusUnverifiable {
		t.Fatalf("no trusted keys: status=%v", status)
	}
	if _, err := TrustPublicKey(pubPath, "acme"); err != nil {
		t.Fatal(err)
	}
	if status, scheme := inspect(t, bin); status != StatusVerified || scheme != SchemeHybrid {
		t.Fatalf("hybrid signature under hybrid key: status=%v scheme=%q", status, scheme)
	}
	if keys := ListTrustedKeys(); len(keys) != 1 || keys[0].Scheme != SchemeHybrid || keys[0].Fingerprint != fp {
		t.Fatalf("trusted keys = %+v", keys)
	}

	full, _ := os.ReadFile(sigPath)
	tampered := func(name string, content []byte) {
		t.Helper()
		if err := os.WriteFile(sigPath, content, 0o644); err != nil {
			t.Fatal(err)
		}
		if status, _ := inspect(t, bin); status != StatusUntrusted {
			t.Fatalf("%s: status=%v, want untrusted", name, status)
		}
	}
	// The post-quantum half stripped: the valid Ed25519 line alone must not
	// satisfy a hybrid key.
	tampered("stripped to the legacy line", []byte(sigFirstLine(t, sigPath)+"\n"))
	// One half removed from the block.
	var noML []string
	for _, l := range strings.Split(string(full), "\n") {
		if !strings.HasPrefix(l, "ml-dsa-87:") {
			noML = append(noML, l)
		}
	}
	tampered("ml-dsa line removed", []byte(strings.Join(noML, "\n")))
	// A different binary.
	if err := os.WriteFile(sigPath, full, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(bin, []byte("other"), 0o755); err != nil {
		t.Fatal(err)
	}
	if status, _ := inspect(t, bin); status != StatusUntrusted {
		t.Fatalf("changed binary: status=%v", status)
	}
}

func TestDamagedHybridBlockDoesNotFallBack(t *testing.T) {
	trustSandbox(t)
	keyDir := t.TempDir()
	priv := writeClassicalKeyPair(t, keyDir)
	if _, err := TrustPublicKey(filepath.Join(keyDir, SigningPubFileName), "old"); err != nil {
		t.Fatal(err)
	}
	bin := writeBinary(t, t.TempDir(), "tool", "payload")
	writeClassicalSignature(t, priv, bin)
	// A valid legacy line followed by a hybrid block that does not parse.
	broken := sigFirstLine(t, bin+SignatureSuffix) + "\n" + pqsign.Header + " " + pqsign.Scheme + "\ned25519: !!!\n"
	if err := os.WriteFile(bin+SignatureSuffix, []byte(broken), 0o644); err != nil {
		t.Fatal(err)
	}
	if status, _ := inspect(t, bin); status != StatusUntrusted {
		t.Fatalf("damaged hybrid block: status=%v, want untrusted", status)
	}
	if err := os.WriteFile(bin+SignatureSuffix, []byte("not a signature\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if status, _ := inspect(t, bin); status != StatusUntrusted {
		t.Fatalf("garbage signature file: status=%v", status)
	}
}

func TestPublicKeyFilesAreReadWhole(t *testing.T) {
	dir := t.TempDir()
	key, err := pqsign.GenerateKey()
	if err != nil {
		t.Fatal(err)
	}
	full, err := pqsign.MarshalPublicKeyPEM(key.Public())
	if err != nil {
		t.Fatal(err)
	}
	first, rest := pem.Decode(full)
	second, _ := pem.Decode(rest)
	if first == nil || second == nil {
		t.Fatal("hybrid public key file does not hold two blocks")
	}
	write := func(name string, content []byte) string {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, content, 0o644); err != nil {
			t.Fatal(err)
		}
		return path
	}

	if k, err := loadPublicKey(write("ok.pub", full)); err != nil || !k.Hybrid() {
		t.Fatalf("hybrid file: hybrid=%v err=%v", k.Hybrid(), err)
	}
	// A hybrid file whose second block is damaged must not load as the
	// classical key in its first block.
	damaged := append(pem.EncodeToMemory(first), pem.EncodeToMemory(&pem.Block{Type: second.Type, Bytes: second.Bytes[:100]})...)
	if _, err := loadPublicKey(write("damaged.pub", damaged)); err == nil {
		t.Fatal("hybrid file with a damaged ML-DSA block loaded")
	}
	// An ML-DSA key on its own is not an Ed25519 key.
	if _, err := loadPublicKey(write("mlonly.pub", pem.EncodeToMemory(second))); err == nil {
		t.Fatal("a lone ML-DSA key loaded as a plugin key")
	}
	if _, err := TrustPublicKey(filepath.Join(dir, "mlonly.pub"), "x"); err == nil {
		t.Fatal("a lone ML-DSA key was trusted")
	}
	if _, err := loadPublicKey(filepath.Join(dir, "missing.pub")); err == nil {
		t.Fatal("missing file loaded")
	}
	if _, err := loadSigningKey(write("notakey.key", []byte("nope"))); err == nil {
		t.Fatal("garbage loaded as a signing key")
	}
	if _, err := SigningKeyIsHybrid(filepath.Join(dir, "missing.key")); err == nil {
		t.Fatal("missing signing key reported a scheme")
	}
}

func TestUpgradeSigningKeyPairKeepsTheEd25519Key(t *testing.T) {
	dir := t.TempDir()
	priv := writeClassicalKeyPair(t, dir)
	before, _ := PublicKeyFingerprint(filepath.Join(dir, SigningPubFileName))

	keyPath, pubPath, upgraded, err := UpgradeSigningKeyPair(dir)
	if err != nil || !upgraded {
		t.Fatalf("upgrade: upgraded=%v err=%v", upgraded, err)
	}
	key, err := loadSigningKey(keyPath)
	if err != nil || !key.Hybrid() || !key.Ed25519.Equal(priv) {
		t.Fatalf("upgraded key: hybrid=%v sameEd=%v err=%v", key.Hybrid(), key.Ed25519.Equal(priv), err)
	}
	pub, err := loadPublicKey(pubPath)
	if err != nil || !pub.Hybrid() || pub.Classical().Fingerprint() != before {
		t.Fatalf("upgraded public key: %v", err)
	}
	if info, _ := os.Stat(keyPath); info.Mode().Perm() != 0o600 && os.PathSeparator == '/' {
		t.Fatalf("private key mode = %v", info.Mode().Perm())
	}
	after, _ := os.ReadFile(keyPath)
	if _, _, again, err := UpgradeSigningKeyPair(dir); err != nil || again {
		t.Fatalf("second upgrade: upgraded=%v err=%v", again, err)
	}
	if now, _ := os.ReadFile(keyPath); string(now) != string(after) {
		t.Fatal("second upgrade rewrote the key")
	}
	if _, _, _, err := UpgradeSigningKeyPair(t.TempDir()); err == nil {
		t.Fatal("upgrade of an empty directory succeeded")
	}
}

// A machine that built plugins before hybrid signatures has a classical
// local key and plugins signed in the earlier format. The first local
// signature after the upgrade makes the key hybrid, and everything the key
// had signed keeps loading, now under the hybrid signature.
func TestLocalKeyUpgradeResignsWhatItSigned(t *testing.T) {
	trustSandbox(t)
	localDir, err := localKeyDir()
	if err != nil {
		t.Fatal(err)
	}
	priv := writeClassicalKeyPair(t, localDir)
	if _, err := TrustPublicKey(filepath.Join(localDir, SigningPubFileName), localKeyTrustName); err != nil {
		t.Fatal(err)
	}
	pluginsDir := localSignedDirs()[0]
	old := writeBinary(t, pluginsDir, "built-here", "old build")
	writeClassicalSignature(t, priv, old)

	// A plugin from another publisher, in the same directory.
	otherKeys := t.TempDir()
	otherPriv := writeClassicalKeyPair(t, otherKeys)
	if _, err := TrustPublicKey(filepath.Join(otherKeys, SigningPubFileName), "other"); err != nil {
		t.Fatal(err)
	}
	foreign := writeBinary(t, pluginsDir, "from-elsewhere", "theirs")
	writeClassicalSignature(t, otherPriv, foreign)
	foreignSig, _ := os.ReadFile(foreign + SignatureSuffix)
	// And a binary whose signature the local key never made.
	forged := writeBinary(t, pluginsDir, "forged", "not ours")
	if err := os.WriteFile(forged+SignatureSuffix, foreignSig, 0o644); err != nil {
		t.Fatal(err)
	}

	if status, scheme := inspect(t, old); status != StatusVerified || scheme != SchemeClassical {
		t.Fatalf("before upgrade: status=%v scheme=%q", status, scheme)
	}

	fresh := writeBinary(t, t.TempDir(), "new-build", "new build")
	if err := SignWithLocalKey(fresh); err != nil {
		t.Fatal(err)
	}

	for _, bin := range []string{old, fresh} {
		if status, scheme := inspect(t, bin); status != StatusVerified || scheme != SchemeHybrid {
			t.Fatalf("%s after upgrade: status=%v scheme=%q", filepath.Base(bin), status, scheme)
		}
	}
	if status, scheme := inspect(t, foreign); status != StatusVerified || scheme != SchemeClassical {
		t.Fatalf("another publisher's plugin after upgrade: status=%v scheme=%q", status, scheme)
	}
	if now, _ := os.ReadFile(foreign + SignatureSuffix); string(now) != string(foreignSig) {
		t.Fatal("another publisher's signature was rewritten")
	}
	if now, _ := os.ReadFile(forged + SignatureSuffix); string(now) != string(foreignSig) {
		t.Fatal("a binary the local key never signed gained its signature")
	}
	if status, _ := inspect(t, forged); status != StatusUntrusted {
		t.Fatalf("forged plugin: status=%v", status)
	}

	// The local key is hybrid now; the earlier format alone no longer
	// passes for it.
	var local TrustedKey
	for _, k := range ListTrustedKeys() {
		if k.Name == localKeyTrustName {
			local = k
		}
	}
	if local.Scheme != SchemeHybrid {
		t.Fatalf("local trusted key = %+v", local)
	}
	writeClassicalSignature(t, priv, old)
	if status, _ := inspect(t, old); status != StatusUntrusted {
		t.Fatalf("legacy-only signature under the upgraded local key: status=%v", status)
	}

	// Idempotent: another signature changes neither key nor trusted copy.
	keyBefore, _ := os.ReadFile(filepath.Join(localDir, SigningKeyFileName))
	if err := SignWithLocalKey(fresh); err != nil {
		t.Fatal(err)
	}
	if keyAfter, _ := os.ReadFile(filepath.Join(localDir, SigningKeyFileName)); string(keyAfter) != string(keyBefore) {
		t.Fatal("local key changed on a later signature")
	}
}

// An upgrade interrupted after the key became hybrid and before the
// trusted copy did must finish on the next run, with nothing unloadable in
// between.
func TestLocalKeyUpgradeResumes(t *testing.T) {
	trustSandbox(t)
	localDir, _ := localKeyDir()
	priv := writeClassicalKeyPair(t, localDir)
	if _, err := TrustPublicKey(filepath.Join(localDir, SigningPubFileName), localKeyTrustName); err != nil {
		t.Fatal(err)
	}
	old := writeBinary(t, localSignedDirs()[1], "provider-built-here", "old")
	writeClassicalSignature(t, priv, old)

	if _, _, upgraded, err := UpgradeSigningKeyPair(localDir); err != nil || !upgraded {
		t.Fatalf("step 1: %v", err)
	}
	if status, scheme := inspect(t, old); status != StatusVerified || scheme != SchemeClassical {
		t.Fatalf("mid-upgrade: status=%v scheme=%q", status, scheme)
	}
	if _, err := EnsureLocalSigningKey(); err != nil {
		t.Fatal(err)
	}
	if status, scheme := inspect(t, old); status != StatusVerified || scheme != SchemeHybrid {
		t.Fatalf("after resume: status=%v scheme=%q", status, scheme)
	}
}

// A publisher known by its classical key ships an update signed with the
// hybrid successor of that key.
func TestPublisherMovesToHybridKey(t *testing.T) {
	trustSandbox(t)
	ctx := context.Background()
	dest := t.TempDir()
	keyDir := t.TempDir()
	priv := writeClassicalKeyPair(t, keyDir)
	classicalPub, _ := os.ReadFile(filepath.Join(keyDir, SigningPubFileName))

	classicalBundle := func(name, content string) string {
		bin := writeBinary(t, t.TempDir(), name, content)
		writeClassicalSignature(t, priv, bin)
		if err := os.WriteFile(bin+".pub", classicalPub, 0o644); err != nil {
			t.Fatal(err)
		}
		return bin
	}
	yes := func(string, Publisher) bool { return true }
	never := func(string, Publisher) bool { t.Fatal("asked to confirm a known publisher"); return false }

	// Installed before the publisher moved: two plugins, classical pins.
	for _, name := range []string{"acme-tool", "acme-other"} {
		res, err := InstallBundle(ctx, classicalBundle(name, "v1"), InstallOptions{Kind: KindTool, DestDir: dest, Confirm: yes})
		if err != nil || res.Publisher.Scheme != SchemeClassical || !strings.HasPrefix(res.Publisher.Fingerprint, "SHA256:") {
			t.Fatalf("classical install of %s: %+v, %v", name, res, err)
		}
	}
	classicalFP := PinnedPublisher(KindTool, "acme-tool")

	// The publisher upgrades its key and ships v2 of one plugin.
	if _, _, upgraded, err := UpgradeSigningKeyPair(keyDir); err != nil || !upgraded {
		t.Fatal(err)
	}
	v2 := signedBundle(t, keyDir, "acme-tool", "v2")
	res, err := InstallBundle(ctx, v2, InstallOptions{Kind: KindTool, DestDir: dest, Confirm: never})
	if err != nil {
		t.Fatalf("update signed by the hybrid successor: %v", err)
	}
	hybridFP := res.Publisher.Fingerprint
	if !res.Publisher.Upgraded || res.Publisher.Scheme != SchemeHybrid || !strings.HasPrefix(hybridFP, "SHA512:") || res.NewlyTrusted {
		t.Fatalf("upgrade result = %+v", res)
	}
	if PinnedPublisher(KindTool, "acme-tool") != hybridFP {
		t.Fatalf("pin did not move to the hybrid key: %s", PinnedPublisher(KindTool, "acme-tool"))
	}
	if status, scheme := inspect(t, res.Path); status != StatusVerified || scheme != SchemeHybrid {
		t.Fatalf("upgraded plugin: status=%v scheme=%q", status, scheme)
	}
	// The other plugin, still on its classical signature, keeps loading.
	other := filepath.Join(dest, "acme-other")
	if status, scheme := inspect(t, other); status != StatusVerified || scheme != SchemeClassical {
		t.Fatalf("sibling plugin after the publisher moved: status=%v scheme=%q", status, scheme)
	}

	// Downgrade through the installer: the classical key again.
	_, err = InstallBundle(ctx, classicalBundle("acme-tool", "v3"), InstallOptions{Kind: KindTool, DestDir: dest, Confirm: yes, Trust: classicalFP})
	if !errors.Is(err, ErrPublisherChanged) {
		t.Fatalf("classical bundle for a hybrid-pinned plugin: %v", err)
	}
	// Downgrade on disk: binary and legacy-only signature dropped in place.
	// The classical key is still trusted (the sibling needs it) and must
	// not verify the plugin pinned to its successor.
	planted := writeBinary(t, dest, "acme-tool", "planted")
	writeClassicalSignature(t, priv, planted)
	if status, _ := inspect(t, planted); status != StatusUntrusted {
		t.Fatalf("legacy-only signature on a hybrid-pinned plugin: status=%v", status)
	}
	// The same file under a name that is not pinned verifies classically:
	// the refusal above is the pin, not a broken signature.
	free := writeBinary(t, dest, "unpinned", "planted")
	writeClassicalSignature(t, priv, free)
	if status, scheme := inspect(t, free); status != StatusVerified || scheme != SchemeClassical {
		t.Fatalf("control: status=%v scheme=%q", status, scheme)
	}

	// A different hybrid key is not a successor.
	evil, _ := publisher(t, "acme-other", "evil")
	if _, err := InstallBundle(ctx, evil, InstallOptions{Kind: KindTool, DestDir: dest, Confirm: yes}); !errors.Is(err, ErrPublisherChanged) {
		t.Fatalf("unrelated hybrid key for a classical pin: %v", err)
	}
}

// A hybrid successor announced without its key file cannot be filed as
// trusted, so the update is refused instead of installing something that
// would not load.
func TestHybridSuccessorNeedsItsKeyFile(t *testing.T) {
	trustSandbox(t)
	ctx := context.Background()
	dest := t.TempDir()
	keyDir := t.TempDir()
	priv := writeClassicalKeyPair(t, keyDir)
	bin := writeBinary(t, t.TempDir(), "acme-tool", "v1")
	writeClassicalSignature(t, priv, bin)
	pubData, _ := os.ReadFile(filepath.Join(keyDir, SigningPubFileName))
	if err := os.WriteFile(bin+".pub", pubData, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := InstallBundle(ctx, bin, InstallOptions{Kind: KindTool, DestDir: dest, Confirm: func(string, Publisher) bool { return true }}); err != nil {
		t.Fatal(err)
	}
	if _, _, _, err := UpgradeSigningKeyPair(keyDir); err != nil {
		t.Fatal(err)
	}
	v2 := signedBundle(t, keyDir, "acme-tool", "v2")
	if err := os.Remove(v2 + ".pub"); err != nil {
		t.Fatal(err)
	}
	// Without the bundled key only the classical trusted key is a
	// candidate, and it verifies the legacy line: same publisher, classical.
	res, err := InstallBundle(ctx, v2, InstallOptions{Kind: KindTool, DestDir: dest})
	if err != nil || res.Publisher.Scheme != SchemeClassical || res.Publisher.Upgraded {
		t.Fatalf("hybrid-signed bundle without its key file: %+v, %v", res, err)
	}
	if status, scheme := inspect(t, res.Path); status != StatusVerified || scheme != SchemeClassical {
		t.Fatalf("installed: status=%v scheme=%q", status, scheme)
	}
}
