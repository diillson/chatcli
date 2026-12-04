/*
 * ChatCLI - Command Line Interface for LLM interaction
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */
package update

import (
	"context"
	"crypto/sha512"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/diillson/chatcli/pkg/pqsign"
)

func TestAssetNameFor(t *testing.T) {
	cases := map[[2]string]string{
		{"linux", "amd64"}:   "chatcli-linux-amd64",
		{"darwin", "amd64"}:  "chatcli-darwin-amd64",
		{"darwin", "arm64"}:  "chatcli-darwin-arm64",
		{"windows", "amd64"}: "chatcli-windows-amd64.exe",
	}
	for platform, want := range cases {
		got, err := assetNameFor(platform[0], platform[1])
		if err != nil || got != want {
			t.Fatalf("assetNameFor(%s/%s) = %q, %v; esperado %q", platform[0], platform[1], got, err, want)
		}
	}

	_, err := assetNameFor("linux", "arm64")
	var unsupported *UnsupportedPlatformError
	if !errors.As(err, &unsupported) {
		t.Fatalf("plataforma sem asset deve devolver UnsupportedPlatformError, veio %v", err)
	}
}

func TestParseChecksums(t *testing.T) {
	linux, darwin := sha512Hex("linux"), sha512Hex("darwin")
	content := linux + "  chatcli-linux-amd64\n" + strings.ToUpper(darwin) + "  *chatcli-darwin-arm64\n\nlinha invalida\n" +
		sha512Hex("short")[:64] + "  chatcli-short\nnot-hex  chatcli-junk\n"

	if got, err := parseChecksums(content, "chatcli-linux-amd64"); err != nil || got != linux {
		t.Fatalf("parse simples: got %q, %v", got, err)
	}
	// Modo binário do sha512sum prefixa o nome com "*"; o hash normaliza para minúsculas.
	if got, err := parseChecksums(content, "chatcli-darwin-arm64"); err != nil || got != darwin {
		t.Fatalf("parse com asterisco: got %q, %v", got, err)
	}
	if _, err := parseChecksums(content, "chatcli-windows-amd64.exe"); err == nil {
		t.Fatal("asset ausente do manifesto deve ser erro")
	}
	// Um digest de 256 bits (o formato do checksums.txt antigo) ou um valor
	// que não é hexadecimal nunca é aceito no lugar de um SHA-512.
	for _, asset := range []string{"chatcli-short", "chatcli-junk"} {
		if _, err := parseChecksums(content, asset); err == nil {
			t.Fatalf("%s: um digest que não é SHA-512 deve ser erro", asset)
		}
	}
}

// newReleaseServer sobe um servidor fake de release, assina o checksums.txt
// com uma chave de teste gerada aqui (instalada como única chave de release
// confiável) e aponta downloadBaseURL para ele. assets mapeia nome →
// conteúdo; checksums é o corpo publicado (string vazia = 404).
func newReleaseServer(t *testing.T, tag, checksums string, assets map[string]string) {
	t.Helper()
	_, priv := installTestReleaseKey(t)
	sig := signManifest(t, priv, checksums)
	serveRelease(t, tag, checksums, &sig, assets)
}

// installTestReleaseKey gera uma chave híbrida e a instala como a lista de
// chaves de release embutidas durante o teste.
func installTestReleaseKey(t *testing.T) (pqsign.PublicKey, pqsign.PrivateKey) {
	t.Helper()
	priv, err := pqsign.GenerateKey()
	if err != nil {
		t.Fatal(err)
	}
	installReleaseKeys(t, priv.Public())
	return priv.Public(), priv
}

// installReleaseKeys troca a lista de chaves de release embutidas.
func installReleaseKeys(t *testing.T, keys ...pqsign.PublicKey) {
	t.Helper()
	orig := releaseSigningKeys
	releaseSigningKeys = nil
	for _, k := range keys {
		releaseSigningKeys = append(releaseSigningKeys, encodeReleaseKey(k))
	}
	t.Cleanup(func() { releaseSigningKeys = orig })
}

func encodeReleaseKey(k pqsign.PublicKey) releaseKey {
	return releaseKey{
		Ed25519: base64.StdEncoding.EncodeToString(k.Ed25519),
		MLDSA87: base64.StdEncoding.EncodeToString(k.MLDSA.Bytes()),
	}
}

// signManifest devolve o bloco de assinatura híbrida do manifesto.
func signManifest(t *testing.T, priv pqsign.PrivateKey, checksums string) string {
	t.Helper()
	sig, err := pqsign.Sign(priv, ReleaseChecksumsPurpose, []byte(checksums))
	if err != nil {
		t.Fatal(err)
	}
	return string(sig.Marshal())
}

// serveRelease publica o manifesto, a sua assinatura (nil = 404) e os
// assets sob /<tag>/, contando os downloads de asset em hits.
func serveRelease(t *testing.T, tag, checksums string, sig *string, assets map[string]string) *int {
	t.Helper()
	hits := new(int)
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		prefix := "/" + tag + "/"
		if !strings.HasPrefix(r.URL.Path, prefix) {
			http.NotFound(w, r)
			return
		}
		name := strings.TrimPrefix(r.URL.Path, prefix)
		switch name {
		case checksumsAsset:
			if checksums == "" {
				http.NotFound(w, r)
				return
			}
			fmt.Fprint(w, checksums)
			return
		case checksumsSigAsset:
			if sig == nil {
				http.NotFound(w, r)
				return
			}
			fmt.Fprint(w, *sig)
			return
		}
		body, ok := assets[name]
		if !ok {
			http.NotFound(w, r)
			return
		}
		*hits++
		fmt.Fprint(w, body)
	})
	srv := httptest.NewServer(mux)
	orig := downloadBaseURL
	downloadBaseURL = srv.URL
	t.Cleanup(func() {
		downloadBaseURL = orig
		srv.Close()
	})
	return hits
}

func sha512Hex(s string) string {
	sum := sha512.Sum512([]byte(s))
	return hex.EncodeToString(sum[:])
}

func TestSelfReplaceEndToEnd(t *testing.T) {
	asset, err := AssetName()
	if err != nil {
		t.Skipf("plataforma de teste sem asset de release: %v", err)
	}

	const newBinary = "novo binario v2"
	newReleaseServer(t, "v2.0.0",
		fmt.Sprintf("%s  %s\n", sha512Hex(newBinary), asset),
		map[string]string{asset: newBinary})

	dir := t.TempDir()
	target := filepath.Join(dir, "chatcli")
	if err := os.WriteFile(target, []byte("binario antigo v1"), 0o755); err != nil { // #nosec G306
		t.Fatal(err)
	}

	// Tag sem prefixo "v" cobre a normalização.
	if err := SelfReplace(context.Background(), target, "2.0.0"); err != nil {
		t.Fatalf("SelfReplace: %v", err)
	}

	got, err := os.ReadFile(target) // #nosec G304
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != newBinary {
		t.Fatalf("binário não foi substituído: %q", got)
	}
	// Nenhum staging file pode sobrar.
	leftovers, _ := filepath.Glob(filepath.Join(dir, ".chatcli-update-*"))
	if len(leftovers) != 0 {
		t.Fatalf("staging files órfãos: %v", leftovers)
	}
}

func TestSelfReplaceRejectsChecksumMismatch(t *testing.T) {
	asset, err := AssetName()
	if err != nil {
		t.Skipf("plataforma de teste sem asset de release: %v", err)
	}

	newReleaseServer(t, "v2.0.0",
		fmt.Sprintf("%s  %s\n", sha512Hex("conteudo esperado"), asset),
		map[string]string{asset: "conteudo adulterado"})

	dir := t.TempDir()
	target := filepath.Join(dir, "chatcli")
	const original = "binario antigo"
	if err := os.WriteFile(target, []byte(original), 0o755); err != nil { // #nosec G306
		t.Fatal(err)
	}

	err = SelfReplace(context.Background(), target, "v2.0.0")
	var mismatch *ChecksumMismatchError
	if !errors.As(err, &mismatch) {
		t.Fatalf("esperado ChecksumMismatchError, veio %v", err)
	}
	// O binário original permanece intacto e o download é descartado.
	got, _ := os.ReadFile(target) // #nosec G304
	if string(got) != original {
		t.Fatal("binário original foi tocado num download inválido")
	}
	leftovers, _ := filepath.Glob(filepath.Join(dir, ".chatcli-update-*"))
	if len(leftovers) != 0 {
		t.Fatalf("staging files órfãos após mismatch: %v", leftovers)
	}
}

func TestSelfReplaceRefusesReleaseWithoutChecksums(t *testing.T) {
	asset, err := AssetName()
	if err != nil {
		t.Skipf("plataforma de teste sem asset de release: %v", err)
	}
	newReleaseServer(t, "v1.0.0", "", map[string]string{asset: "qualquer"})

	target := filepath.Join(t.TempDir(), "chatcli")
	if err := os.WriteFile(target, []byte("antigo"), 0o755); err != nil { // #nosec G306
		t.Fatal(err)
	}

	err = SelfReplace(context.Background(), target, "v1.0.0")
	var unavailable *ChecksumsUnavailableError
	if !errors.As(err, &unavailable) {
		t.Fatalf("esperado ChecksumsUnavailableError, veio %v", err)
	}
}

func TestSwapViaOldRename(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "chatcli.exe")
	staged := filepath.Join(dir, ".chatcli-update-1")
	if err := os.WriteFile(target, []byte("atual"), 0o755); err != nil { // #nosec G306
		t.Fatal(err)
	}
	if err := os.WriteFile(staged, []byte("novo"), 0o755); err != nil { // #nosec G306
		t.Fatal(err)
	}

	if err := swapViaOldRename(target, staged); err != nil {
		t.Fatalf("swap: %v", err)
	}
	if got, _ := os.ReadFile(target); string(got) != "novo" { // #nosec G304
		t.Fatalf("target não recebeu o staged: %q", got)
	}
	if got, _ := os.ReadFile(target + ".old"); string(got) != "atual" { // #nosec G304
		t.Fatal("binário anterior deveria estar parkeado em .old")
	}
}

func TestSwapViaOldRenameRollsBackOnFailure(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "chatcli.exe")
	if err := os.WriteFile(target, []byte("atual"), 0o755); err != nil { // #nosec G306
		t.Fatal(err)
	}

	// staged inexistente força a segunda rename a falhar → rollback.
	if err := swapViaOldRename(target, filepath.Join(dir, "nao-existe")); err == nil {
		t.Fatal("swap com staged inexistente deveria falhar")
	}
	if got, _ := os.ReadFile(target); string(got) != "atual" { // #nosec G304
		t.Fatal("rollback deveria restaurar o binário original")
	}
	if _, err := os.Stat(target + ".old"); err == nil {
		t.Fatal(".old não deveria sobrar após rollback")
	}
}

func TestCleanupStaleArtifacts(t *testing.T) {
	dir := t.TempDir()
	exec := filepath.Join(dir, "chatcli")
	oldFile := exec + ".old"
	stale := filepath.Join(dir, ".chatcli-update-stale")
	fresh := filepath.Join(dir, ".chatcli-update-fresh")
	for _, f := range []string{exec, oldFile, stale, fresh} {
		if err := os.WriteFile(f, []byte("x"), 0o644); err != nil { // #nosec G306
			t.Fatal(err)
		}
	}
	past := time.Now().Add(-2 * time.Hour)
	if err := os.Chtimes(stale, past, past); err != nil {
		t.Fatal(err)
	}

	CleanupStaleArtifacts(exec)

	if _, err := os.Stat(oldFile); err == nil {
		t.Fatal(".old deveria ter sido removido")
	}
	if _, err := os.Stat(stale); err == nil {
		t.Fatal("staging velho deveria ter sido removido")
	}
	// Staging recente pode pertencer a outro processo no meio de um update.
	if _, err := os.Stat(fresh); err != nil {
		t.Fatal("staging recente não pode ser removido")
	}
	if _, err := os.Stat(exec); err != nil {
		t.Fatal("o binário em si nunca pode ser tocado pelo cleanup")
	}
}

func TestManualDownloadURL(t *testing.T) {
	asset, err := AssetName()
	if err != nil {
		t.Skipf("plataforma de teste sem asset de release: %v", err)
	}
	url, err := ManualDownloadURL("1.2.3")
	if err != nil {
		t.Fatal(err)
	}
	want := downloadBaseURL + "/v1.2.3/" + asset
	if url != want {
		t.Fatalf("ManualDownloadURL = %q, esperado %q", url, want)
	}
}
