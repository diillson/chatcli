# Security Policy

ChatCLI runs commands, reads files, holds provider credentials and can be exposed to other people through its server, gateway and Kubernetes operator. We treat security reports as the highest-priority work in the project.

## Supported versions

Security fixes ship in a new release of the current line. Older releases do not get backports: upgrade to the latest release (`chatcli update`, `brew upgrade diillson/chatcli/chatcli`, or the matching container image and Helm chart).

| Version | Supported |
|---------|-----------|
| 1.248.0 (latest release) and later <!-- x-release-please-version --> | ✅ |
| Any earlier release | ❌ upgrade |

The version above is updated automatically by the release pipeline.

## Reporting a vulnerability

**Do not open a public issue, pull request or discussion for a security problem.**

Report it privately, in either of these ways:

1. **GitHub private vulnerability reporting** (preferred): [open a report](https://github.com/diillson/chatcli/security/advisories/new). It creates a private advisory where we can talk, share a fix and credit you.
2. **Email** the maintainer at the address listed on the [GitHub profile](https://github.com/diillson).

Please include:

- the affected component (CLI, `/coder` agent, server, gateway, operator, Helm chart, container image, plugin system, a provider integration) and version;
- the steps to reproduce, ideally a minimal proof of concept;
- the impact you see, and the configuration it needs (default settings or an opt-in);
- a suggested fix, if you have one.

## What happens next

| Step | Target |
|------|--------|
| Acknowledgment | within 48 hours |
| Initial assessment and severity (CVSS) | within 5 business days |
| Fix released: critical | within 7 days |
| Fix released: high | within 14 days |
| Fix released: medium | in the next release |
| Fix released: low | best effort |

For a confirmed vulnerability:

1. We open a private GitHub Security Advisory, develop the fix in its private fork and request a CVE.
2. We agree the disclosure date with you. We publish within 90 days of the report at the latest, and earlier once a fixed release is out.
3. The fixed release ships, then the advisory is published with the patched version, and the documentation describes any upgrade step.
4. With your consent, you are credited in the advisory and in this file.

## Scope

In scope:

- the `chatcli` binary in every mode: chat, `/coder` and agents, one-shot, the web UI, MCP and ACP servers;
- server mode (gRPC), the chat gateway and its channels, webhooks, the Kubernetes operator;
- the plugin system (signature verification, quarantine, provider plugins), skills, hooks and MCP integration;
- the official release artifacts: binaries, container images on `ghcr.io/diillson`, Helm charts;
- encryption at rest and key handling: sealed data read without the key, a store written in plaintext where it should be sealed, a key replaced or regenerated so that sealed data is orphaned, a recovery file that opens without its passphrase;
- a bypass of a security boundary through model output: a prompt injection that makes the agent run, read or send something the [coder policy](https://chatcli.edilsonfreitas.com/coder/coder-security), workspace trust or an allowlist should have stopped.

Out of scope:

- vulnerabilities in third-party LLM providers, MCP servers or plugins we do not ship;
- model output that is wrong, harmful or manipulated but crosses no security boundary;
- attacks that need the victim to have already granted the access in question (for example, an `allow` rule the user wrote, or `CHATCLI_POLICY_AUTOMODE` turned on);
- denial of service by a local user against their own session;
- reports from automated scanners without a demonstrated impact.

## Safe harbor

We will not pursue legal action against research that:

- follows this policy;
- is done in good faith;
- tests only against your own installation and accounts;
- avoids privacy violations, data destruction and service disruption;
- gives us a reasonable time to fix the problem before you disclose it.

If you are unsure whether something is in scope, ask us first through a private report.

## Verifying what you install

- **Release binaries**:
  - Each release publishes `checksums-sha512.txt` (the SHA-512 of every binary) with a **hybrid signature** in `checksums-sha512.txt.sig`: Ed25519 and ML-DSA-87 (FIPS 204, the post-quantum signature of CNSA 2.0). Both must verify, so forging a release takes breaking both algorithms.
  - `chatcli update` verifies that signature against the key pair embedded in the binary (`update/release_keys.go`) before checking a download's SHA-512, and refuses a release without a valid signature. A signature with only one valid half is refused.
  - `checksums.txt` (SHA-256) and `checksums.txt.sig` (Ed25519 alone) are still published for binaries released before the hybrid signature, which know only those files. Current binaries do not use them.
  - The release pipeline runs the updater's own verification on what it signed and refuses to publish unsigned.
  - To verify a download by hand, run `go run ./tools/releasesign verify-embedded checksums-sha512.txt checksums-sha512.txt.sig` from a checkout of the release tag, then `sha512sum -c checksums-sha512.txt`.
- **Plugins**:
  - `chatcli plugin keygen` creates a hybrid key (Ed25519 + ML-DSA-87) and `chatcli plugin sign` writes both signatures. A plugin verified under a hybrid key needs both to be valid; a signature with the post-quantum half removed is refused.
  - A key created before hybrid signatures (Ed25519 alone) keeps verifying what it signed. `chatcli plugin keygen --upgrade` adds the ML-DSA-87 half and keeps the Ed25519 key, so installs that pinned the publisher accept the hybrid key on the next update and, from then on, refuse to go back.
  - `chatcli plugin verify` and `chatcli plugin trust list` say which of the two a plugin or key is.
- **Container images** (`ghcr.io/diillson/chatcli`, `ghcr.io/diillson/chatcli-operator`):
  - They are signed with Cosign (keyless, GitHub OIDC), shipped with an SBOM and scanned with Trivy before publishing.
  - To verify an image:

    ```bash
    cosign verify ghcr.io/diillson/chatcli:<version> \
      --certificate-oidc-issuer https://token.actions.githubusercontent.com \
      --certificate-identity-regexp '^https://github.com/diillson/chatcli/'
    ```

## Your data

ChatCLI has no backend of its own. Your prompts, the files it reads and the answers go to the LLM providers, MCP servers and tools you configure.

- **No telemetry by default.**
  - Metrics leave the machine only when you set `OTEL_EXPORTER_OTLP_ENDPOINT` to your own collector.
  - ChatCLI checks the GitHub API for a newer release; `CHATCLI_DISABLE_VERSION_CHECK=true` turns that check off.
- **The live views record metadata, and only while you watch.**
  - `/dash` and `/mind` read a local spool that processes write only while one of those pages is open (or `CHATCLI_DASH=1` is set). The web UI shows the same pages under **Views**: opening that tab records nothing, the recording starts when you press **Turn on** or type the command, and it lasts until you turn it off or close the web UI. There the pages are served by the web UI's own server, behind its token and `Host` checks, and only its pages may frame them. The memory and conversation graphs shown there carry content, so their page itself requires the token. It holds names, counts, timings and reason tags: never prompts, tool arguments, tool output or the text retrieved from memory and knowledge bases. The pages are served on `127.0.0.1` with a one-time token and a read-only API.
  - The model's reasoning text and the names you gave to knowledge bases and attachments are content. They are recorded only after you type `/mind thoughts on` at the interactive terminal (or start `chatcli mind --thoughts`); no page, tool, environment variable or headless surface can turn that on. While on, they are sealed with the at-rest key before reaching the spool, shown only by the decisions page of the server you asked, and never by the dashboard or the `@dash` tool. `/mind thoughts off` or closing the page ends it within 30 seconds.
- **Local data is encrypted at rest by default** (AES-256-GCM, with every key derived by HKDF-SHA512: the symmetric suite of CNSA 2.0, which is what protects stored data against a quantum computer). This covers:
  - sessions, transcripts and prompt history;
  - long-term memory, knowledge contexts and their vectors;
  - attachments, archives, park snapshots and cost snapshots;
  - stored OAuth credentials.

  A sealed file is bound to its store and tenant, so a file copied into another tenant's directory does not open there. Each file and each journal line is sealed under a key of its own, so no single key ever approaches the AES-GCM usage limit.

  Stores written by earlier releases (format versions 1 and 2, HKDF-SHA256) keep opening and are rewritten in the current format in the background, with nothing to do; `/config security reseal` does it on request where a key from `CHATCLI_ENCRYPTION_KEY` is in use.
- **The key lives in the OS keychain**: macOS Keychain, Linux secret-service or Windows Credential Manager.
  - One root secret protects both credentials and data. The data secret is derived from it once (HKDF-SHA256, unchanged so that recovery keys already saved keep working), and every key that seals data is derived from that secret with HKDF-SHA512.
  - The key stays in a `0600` file only where no keychain is available.
- **It fails closed.**
  - Once the key is in the keychain, no process creates a new one for that installation.
  - A keychain that cannot be read gives an error, never a fresh key.
  - A sealed file opened without the key gives an error and is never treated as empty.
  - A memory store this process cannot open becomes read-only, so a process without the key cannot overwrite it.
- **Keep a recovery key.** If you lose the keychain, sealed data cannot be recovered, by you or by us.
  - `/config security recovery-key` prints the key.
  - `--save <file>` writes the key sealed with a passphrase of at least 12 characters (Argon2id and PBKDF2-HMAC-SHA512 combined with HKDF-SHA512, then AES-256-GCM). Recovery files written by earlier releases keep opening.
  - `--restore <file>` brings the key back on a new machine.
- **Server and Kubernetes.**
  - `chatcli server` never creates a key on its own.
  - The Helm chart and the operator keep the key in a Secret (`<release>-atrest-key`, `<instance>-atrest-key`). The Secret survives `helm uninstall` and the deletion of the Instance.
  - A missing Secret is never recreated over volumes that already hold sealed data.
- **Not sealed yet:**
  - the conversation hub database (SQLite) and the scheduler and reflexion queues: keep them on an encrypted volume;
  - the audit trail, which is sealed only under a key from `CHATCLI_ENCRYPTION_KEY`, because operators ship it to log pipelines.
- **Plaintext by design: the memory vault.** ChatCLI keeps an Obsidian-style vault of the memory graph (one Markdown note per fact, topic, project, episode, journal note and context document) in `~/.chatcli/vault`, so it can be opened in an editor. It is written in plaintext (files `0600`, directories `0700`) whatever the at-rest setting; profile fields flagged sensitive, or whose key marks them as private, are masked (a private name becomes `user`), secrets inside documents and journal notes are masked by the same redactor the model path uses, and session transcripts never enter it. `CHATCLI_MEMORY_VAULT=false` stops generating it (an existing vault is left in place for you to delete).
- **Turning it off.** `CHATCLI_ENCRYPTION_KEY=off` stops sealing new writes and still opens what is sealed. `/config security reseal` then writes the stores back in plaintext. To read a single sealed file without that, `/config security reveal <file>` opens it in memory (or writes a `0600` copy outside the state root with `--out`); it runs only in an interactive terminal, so the plaintext never leaves the machine over ACP, the server or the web UI.

[Encryption at Rest](https://chatcli.edilsonfreitas.com/security/encryption-at-rest) has the full details: migration from older versions, key rotation and backing up the key in Kubernetes.

## Security controls

ChatCLI applies defense in depth across its components. The [security overview](https://chatcli.edilsonfreitas.com/security/overview) documents each control.

**Agent and tools**
- A security policy (allow, ask, deny) gates every tool call.
- Workspace trust: a project's `.env`, hooks and policy load only after `chatcli trust`, which records a SHA-512 fingerprint of those files; any change to them asks again.
- A command allowlist of more than 200 commands.
- Blocking of reads of sensitive paths.
- Redaction of secrets in command output.
- Unattended surfaces turn `ask` into a refusal rather than an approval.
- An operator web blocklist (`CHATCLI_WEB_BLOCKLIST`) keeps the web tools away from named sites and content: addresses, redirect hops, search queries, search results and fetched page text. It fails closed, and refused calls can be logged with the rule that matched (`CHATCLI_WEB_BLOCKLIST_LOG`).

**Server**
- Bearer tokens or JWT with roles, compared in constant time. JWT algorithms: ML-DSA-87 (post-quantum, FIPS 204) and RS256 with public keys, HS512 and HS256 with a shared secret. The configured material decides what is accepted, never the token. `chatcli jwt keygen` and `chatcli jwt sign` create an ML-DSA-87 key pair and issue tokens with it.
- TLS 1.3 minimum, with a hybrid post-quantum key exchange (ML-KEM, FIPS 203) whenever the client offers one. `CHATCLI_TLS_PQ` makes it mandatory: see [Post-quantum TLS](#post-quantum-tls).
- Per-client rate limiting, request validation and audit logging. The audit trail is a SHA-512 hash chain; entries written with SHA-256 by earlier versions keep verifying, and `/config security verify-audit` reports how many of each a trail holds.
- SSRF protection on outbound fetches.

**Gateway**
- A sender allowlist that fails closed: a channel with an empty allowlist refuses to start.
- HMAC verification of signed webhooks. ChatCLI's own webhook signs with SHA-512 and SHA-256 (`X-ChatCLI-Signature-512` beside `X-ChatCLI-Signature`) and accepts either; a request that carries the SHA-512 header is judged by it alone. Slack, WhatsApp and the other platforms use the algorithm each one dictates.

**Operator**
- Fail-closed authorization, a resource allowlist, least-privilege RBAC and log scrubbing.

**Credentials and data**
- OAuth with PKCE.
- Encryption at rest on by default, with the key in the OS keychain or, in Kubernetes, in a Secret. A recovery key can be saved to a passphrase-protected file. See [Your data](#your-data).
- Outbound TLS 1.2 or later, with a hybrid post-quantum key exchange whenever the other side supports one.

**Plugins**
- Hybrid signature verification (Ed25519 + ML-DSA-87, both required), publisher trust and quarantine.

## Post-quantum TLS

A recorded TLS session can be decrypted later if the key exchange that protected it is broken, which is what a quantum computer does to today's elliptic curves. ChatCLI therefore negotiates a hybrid key exchange, a classical curve combined with ML-KEM (FIPS 203), on every connection where the other side supports one. `CHATCLI_TLS_PQ` decides what happens when it does not:

| Value | Between ChatCLI components (client, server, operator, health probe) | To other services (LLM providers, webhooks, SMTP) |
|---|---|---|
| `prefer` (default) | hybrid when available, classical otherwise | hybrid when available, classical otherwise |
| `require` | classical key exchange refused | as `prefer` |
| `cnsa` | only `SecP384r1MLKEM1024`: ML-KEM-1024, the CNSA 2.0 parameter set, with P-384 | as `prefer` |
| `require-all` | as `require` | classical key exchange refused |
| `cnsa-all` | as `cnsa` | classical key exchange refused |

- The variable is read by the CLI, the server and the operator. In Kubernetes it is `security.tlsPostQuantum` in both charts and `spec.server.security.tlsPostQuantum` on an Instance.
- One end is enough: a `cnsa` server and a client on the default negotiate ML-KEM-1024, and the reverse. Rolling a strict mode out does not need both ends changed at once.
- A strict mode applies to whatever terminates TLS. An ingress, mesh sidecar or load balancer in front of the server must support the groups the mode demands, or connections through it are refused.
- A strict mode has no plaintext between ChatCLI components: the server and the operator's REST API refuse to start without a certificate, a client refuses `CHATCLI_ALLOW_INSECURE=true`, and the health probe refuses to run without one.
- `chatcli healthcheck -show-tls` prints the TLS version, the key exchange group and the cipher a server negotiated: the way to confirm the mode from outside.
- A value that does not parse is an error at server and operator startup. In the CLI it is reported on screen and the strictest mode applies.
- `/config security` shows the mode in effect.
- What this does not change: certificates are still signed with classical algorithms, since the public CAs and the TLS ecosystem do not issue post-quantum certificates yet. That protects against impersonation today; the hybrid key exchange is what protects recorded traffic against decryption later. The TLS 1.3 record cipher is chosen by the Go TLS stack and cannot be pinned.

## Automated scanning

- **Every pull request:**
  - `govulncheck`, `gosec`, CodeQL and Trivy filesystem scans;
  - dependency review;
  - secret scanning with gitleaks.
- **Weekly:** `govulncheck`, `gosec`, CodeQL and Trivy run again on `main`.
- **Every release:** image scanning with Trivy, an SBOM and Cosign signatures.
- **Dependencies:** Dependabot proposes updates weekly. An update is merged automatically only when it is a plain minor or patch version bump and every check above passes on it; major versions, pre-releases and new dependencies wait for a maintainer.

## Published advisories

All advisories are listed at [github.com/diillson/chatcli/security/advisories](https://github.com/diillson/chatcli/security/advisories).

## Acknowledgments

We thank the researchers who reported vulnerabilities responsibly:

- **Theodoros Lampropoulos** ([@GimmyDatBeeR](https://github.com/GimmyDatBeeR)): MCP OAuth resource indicator binding, [GHSA-95vg-3r9c-2v5q](https://github.com/diillson/chatcli/security/advisories/GHSA-95vg-3r9c-2v5q).
