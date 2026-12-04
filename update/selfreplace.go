/*
 * ChatCLI - Command Line Interface for LLM interaction
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */
package update

import (
	"context"
	"crypto/sha512"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/diillson/chatcli/pkg/pqsign"
	"github.com/diillson/chatcli/pkg/pulse"
	"github.com/diillson/chatcli/version"
)

// downloadBaseURL é a raiz dos assets de release; var (não const) para os
// testes apontarem para um httptest.Server.
var downloadBaseURL = "https://github.com/diillson/chatcli/releases/download"

const (
	downloadTimeout = 5 * time.Minute
	// maxAssetSize é um teto de sanidade contra resposta malformada — os
	// binários reais ficam na casa de dezenas de MB.
	maxAssetSize = 512 << 20
	updaterUA    = "ChatCLI-Updater"
)

// AssetName resolve o nome do asset publicado na release para a plataforma
// atual. As quatro plataformas abaixo são exatamente as que o workflow de
// release compila e sobe.
func AssetName() (string, error) {
	return assetNameFor(runtime.GOOS, runtime.GOARCH)
}

func assetNameFor(goos, goarch string) (string, error) {
	switch goos + "/" + goarch {
	case "linux/amd64":
		return "chatcli-linux-amd64", nil
	case "darwin/amd64":
		return "chatcli-darwin-amd64", nil
	case "darwin/arm64":
		return "chatcli-darwin-arm64", nil
	case "windows/amd64":
		return "chatcli-windows-amd64.exe", nil
	}
	return "", &UnsupportedPlatformError{OS: goos, Arch: goarch}
}

// SelfReplace baixa o asset da release tag para a plataforma atual, valida o
// SHA-512 contra o checksums-sha512.txt publicado e troca o binário em
// execPath de forma atômica. Em Unix o rename por cima é suficiente (o processo em
// execução segue no inode antigo); em Windows o binário atual é renomeado
// para .old antes — CleanupStaleArtifacts remove o resto no próximo boot.
// O manifesto só é aceito com checksums-sha512.txt.sig válido contra uma das
// chaves de release embutidas (release_keys.go): uma assinatura híbrida, em
// que Ed25519 e ML-DSA-87 precisam verificar as duas. Sem chave embutida,
// sem .sig, com assinatura inválida, sem manifesto ou com tag fora do semver
// estrito a instalação é recusada.
func SelfReplace(ctx context.Context, execPath, tag string) error {
	return selfReplaceWithOptions(ctx, execPath, tag, Options{})
}

// selfReplaceWithOptions is SelfReplace with the caller's Options: each network step
// (the checksums manifest, its signature, the binary) is retried with the update's
// policy and every retry reaches opts.Notify.
func selfReplaceWithOptions(ctx context.Context, execPath, tag string, opts Options) error {
	if execPath == "" {
		return fmt.Errorf("update: executable path unresolved")
	}
	tag, err := releaseTag(tag)
	if err != nil {
		return err
	}
	asset, err := AssetName()
	if err != nil {
		return err
	}
	// Fail closed before touching the network: without an embedded release
	// key there is nothing that could authenticate the checksums manifest.
	keys, err := trustedReleaseKeys()
	if err != nil {
		return err
	}

	// Metered so the release download shows on the live dashboard, with its
	// real size: the body is counted as it is read, never buffered.
	client := &http.Client{Timeout: downloadTimeout, Transport: pulse.MeterTransport(nil)}

	expected, err := fetchExpectedChecksum(ctx, client, tag, asset, keys, opts.Notify)
	if err != nil {
		return err
	}

	dir := filepath.Dir(execPath)
	tmp, err := os.CreateTemp(dir, ".chatcli-update-*")
	if err != nil {
		if os.IsPermission(err) {
			return &NotWritableError{Dir: dir}
		}
		return fmt.Errorf("update: creating staging file: %w", err)
	}
	tmpName := tmp.Name()
	cleanup := func() {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
	}

	// A failed attempt may have written part of the binary: every new one
	// starts from an empty staging file.
	var actual string
	err = Retry(ctx, opts.Notify, "download", func() error {
		if err := tmp.Truncate(0); err != nil {
			return permanent(fmt.Errorf("update: resetting staging file: %w", err))
		}
		if _, err := tmp.Seek(0, io.SeekStart); err != nil {
			return permanent(fmt.Errorf("update: resetting staging file: %w", err))
		}
		var derr error
		actual, derr = downloadWithChecksum(ctx, client, tag, asset, tmp)
		return derr
	})
	if err != nil {
		cleanup()
		return err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpName)
		return fmt.Errorf("update: finishing staging file: %w", err)
	}
	if actual != expected {
		_ = os.Remove(tmpName)
		return &ChecksumMismatchError{Asset: asset, Expected: expected, Actual: actual}
	}

	if err := os.Chmod(tmpName, 0o755); err != nil { // #nosec G302 -- binário executável
		_ = os.Remove(tmpName)
		return fmt.Errorf("update: marking staged binary executable: %w", err)
	}
	if err := replaceBinary(execPath, tmpName); err != nil {
		_ = os.Remove(tmpName)
		return err
	}
	return nil
}

// fetchExpectedChecksum baixa o checksums-sha512.txt da release e a sua
// assinatura, verifica a assinatura híbrida (Ed25519 e ML-DSA-87) contra as
// chaves de release embutidas ANTES de interpretar o conteúdo, e só então
// extrai o hash do asset desta plataforma. 404 no manifesto vira
// ChecksumsUnavailableError; 404 no .sig vira SignatureUnavailableError —
// em nenhum dos casos há instalação não verificada.
func fetchExpectedChecksum(ctx context.Context, client *http.Client, tag, asset string, keys []pqsign.PublicKey, notify Notifier) (string, error) {
	var body, sig []byte
	err := Retry(ctx, notify, "checksums", func() error {
		b, status, err := httpGet(ctx, client, releaseAssetURL(tag, checksumsAsset))
		switch {
		case err != nil:
			return fmt.Errorf("update: fetching %s: %w", checksumsAsset, err)
		case status == http.StatusNotFound:
			return &ChecksumsUnavailableError{Tag: tag}
		case status != http.StatusOK:
			return statusFailure(checksumsAsset, status)
		}
		body = b
		return nil
	})
	if err != nil {
		return "", err
	}

	err = Retry(ctx, notify, "signature", func() error {
		b, status, err := httpGet(ctx, client, releaseAssetURL(tag, checksumsSigAsset))
		switch {
		case err != nil:
			return fmt.Errorf("update: fetching %s: %w", checksumsSigAsset, err)
		case status == http.StatusNotFound:
			return &SignatureUnavailableError{Tag: tag}
		case status != http.StatusOK:
			return statusFailure(checksumsSigAsset, status)
		}
		sig = b
		return nil
	})
	if err != nil {
		return "", err
	}
	if err := verifyReleaseSignature(body, sig, keys); err != nil {
		return "", &SignatureInvalidError{Tag: tag}
	}
	return parseChecksums(string(body), asset)
}

// downloadWithChecksum baixa o asset direto para dst calculando o SHA-512 em
// streaming, sem segurar o binário inteiro em memória.
func downloadWithChecksum(ctx context.Context, client *http.Client, tag, asset string, dst io.Writer) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, releaseAssetURL(tag, asset), nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", updaterUA)

	resp, err := client.Do(req)
	if err != nil {
		return "", fmt.Errorf("update: downloading %s: %w", asset, err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return "", statusFailure(asset, resp.StatusCode)
	}

	hasher := sha512.New()
	n, err := io.Copy(io.MultiWriter(dst, hasher), io.LimitReader(resp.Body, maxAssetSize+1))
	if err != nil {
		return "", fmt.Errorf("update: downloading %s: %w", asset, err)
	}
	if n > maxAssetSize {
		return "", permanent(fmt.Errorf("update: asset %s exceeds size limit", asset))
	}
	return hex.EncodeToString(hasher.Sum(nil)), nil
}

// httpGet executa um GET simples devolvendo corpo e status; 404 não é erro
// (o chamador decide), demais falhas de transporte são.
func httpGet(ctx context.Context, client *http.Client, url string) ([]byte, int, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, 0, err
	}
	req.Header.Set("User-Agent", updaterUA)
	resp, err := client.Do(req)
	if err != nil {
		return nil, 0, err
	}
	defer func() { _ = resp.Body.Close() }()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return nil, resp.StatusCode, err
	}
	return body, resp.StatusCode, nil
}

func releaseAssetURL(tag, name string) string {
	return fmt.Sprintf("%s/%s/%s", downloadBaseURL, tag, name)
}

// ManualDownloadURL devolve a URL pública do asset desta plataforma na
// release tag — a camada cli usa para compor instruções de update manual
// (ex.: diretório do binário sem permissão de escrita).
func ManualDownloadURL(tag string) (string, error) {
	asset, err := AssetName()
	if err != nil {
		return "", err
	}
	tag, err = releaseTag(tag)
	if err != nil {
		return "", err
	}
	return releaseAssetURL(tag, asset), nil
}

// releaseTag normalizes tag to the "vX.Y.Z" form of the release and
// rejects anything that is not strict semver, so the value spliced into a
// download URL can never carry a path separator, "..", or a query.
func releaseTag(tag string) (string, error) {
	if !version.IsValidTag(tag) {
		return "", &InvalidTagError{Tag: tag}
	}
	if !strings.HasPrefix(tag, "v") {
		tag = "v" + tag
	}
	return tag, nil
}

// parseChecksums lê o formato do sha512sum ("<hex>  <arquivo>", um por
// linha, com "*" opcional antes do nome no modo binário). Um digest que
// não seja um SHA-512 em hexadecimal é recusado: o manifesto está assinado,
// mas um hash mais curto nunca deve ser comparado no lugar dele.
func parseChecksums(content, asset string) (string, error) {
	for _, line := range strings.Split(content, "\n") {
		fields := strings.Fields(strings.TrimSpace(line))
		if len(fields) != 2 {
			continue
		}
		name := strings.TrimPrefix(fields[1], "*")
		if name != asset {
			continue
		}
		digest := strings.ToLower(fields[0])
		if raw, err := hex.DecodeString(digest); err != nil || len(raw) != sha512.Size {
			return "", fmt.Errorf("update: %s entry for %s is not a SHA-512 digest", checksumsAsset, asset)
		}
		return digest, nil
	}
	return "", fmt.Errorf("update: %s has no entry for %s", checksumsAsset, asset)
}

// replaceBinary efetiva a troca. Unix: rename atômico por cima do alvo — o
// processo em execução continua válido no inode antigo. Windows: não se
// sobrescreve um executável em uso, mas PODE-SE renomeá-lo — o dance move o
// atual para .old e põe o novo no lugar, desfazendo em caso de falha.
func replaceBinary(target, staged string) error {
	if runtime.GOOS == "windows" {
		return swapViaOldRename(target, staged)
	}
	return os.Rename(staged, target)
}

// swapViaOldRename é o dance de troca do Windows, separado (e sem depender
// de runtime.GOOS) para ser testável em qualquer plataforma.
func swapViaOldRename(target, staged string) error {
	old := target + ".old"
	// Um .old de um update anterior já não está mais em execução; remove
	// para o rename abaixo não falhar.
	_ = os.Remove(old)
	if err := os.Rename(target, old); err != nil {
		return fmt.Errorf("update: parking current binary: %w", err)
	}
	if err := os.Rename(staged, target); err != nil {
		// Desfaz para nunca deixar o usuário sem binário no lugar.
		_ = os.Rename(old, target)
		return fmt.Errorf("update: activating staged binary: %w", err)
	}
	return nil
}

// CleanupStaleArtifacts remove restos de updates anteriores: o .old do dance
// do Windows e staging files órfãos com mais de uma hora (nunca os recentes —
// outro processo pode estar no meio de um update). Best-effort, para o boot.
func CleanupStaleArtifacts(execPath string) {
	if execPath == "" {
		return
	}
	_ = os.Remove(execPath + ".old")
	stale, err := filepath.Glob(filepath.Join(filepath.Dir(execPath), ".chatcli-update-*"))
	if err != nil {
		return
	}
	for _, f := range stale {
		if info, err := os.Stat(f); err == nil && time.Since(info.ModTime()) > time.Hour {
			_ = os.Remove(f)
		}
	}
}
