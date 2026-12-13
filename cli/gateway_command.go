/*
 * ChatCLI - Command Line Interface for LLM interaction
 * Copyright (c) 2024 Edilson Freitas
 * License: Apache-2.0
 */
/*
 * ChatCLI - gateway_command.go
 *
 * /gateway [start|stop|status] runs ChatCLI as a messaging daemon. To keep the
 * interactive REPL free, `start` re-execs the binary as a detached child
 * (`chatcli gateway`) — its own process, its own stdout — and tracks it via a
 * pidfile + log under ~/.chatcli/. The child runs RunGatewayForeground.
 *
 * In the daemon, each inbound message runs through the real agent loop fully
 * unattended: no stdin confirmations, so a policy "ask" or a dangerous-command
 * confirmation is declined unless the operator set CHATCLI_POLICY_AUTOMODE=true.
 * Progress streams back as a short, filtered action feed and the run closes
 * with the model's clean prose answer. Access control is at the edge: Telegram
 * allow-list, Slack signing secret, webhook secret, plus the agent security
 * mode (CHATCLI_AGENT_SECURITY_MODE).
 */
package cli

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/diillson/chatcli/cli/agent/mail"
	"github.com/diillson/chatcli/cli/agent/runs"
	"github.com/diillson/chatcli/cli/gateway"
	"github.com/diillson/chatcli/cli/plugins"
	"github.com/diillson/chatcli/i18n"
	"github.com/diillson/chatcli/llm/transcription"
	"github.com/diillson/chatcli/llm/tts"
	"github.com/diillson/chatcli/models"
	"github.com/diillson/chatcli/pkg/pulse"
	"github.com/diillson/chatcli/pkg/stateroot"
	"github.com/diillson/chatcli/server/hub"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
)

// SetUnattended toggles fully non-interactive agent execution (used by the
// gateway daemon). When set, the agent never prompts for confirmation and the
// "thinking" spinner is suppressed — its frames (`model... |/-\`) carry
// alphanumerics, so they slip past gatewayCleanLine and flood the action feed
// when stdout is a captured pipe rather than a TTY. Suppressing at the source
// kills the noise outright instead of trying to filter it downstream.
func (cli *ChatCLI) SetUnattended(v bool) {
	cli.unattended = v
	if cli.animation != nil {
		cli.animation.SetSuppressed(v)
	}
}

func (cli *ChatCLI) handleGatewayCommand(input string) {
	sub := strings.TrimSpace(strings.TrimPrefix(input, "/gateway"))
	switch sub {
	case "", "start":
		cli.gatewayStartDetached()
	case "stop":
		cli.gatewayStop()
	case "status", "platforms":
		cli.gatewayStatus()
	default:
		fmt.Println(colorize("  "+i18n.T("gateway.usage"), ColorGray))
	}
}

// gatewayStatus reports the running daemon (if any) and which platforms are
// registered/configured.
func (cli *ChatCLI) gatewayStatus() { printGatewayStatus() }

// GatewayLightCommand serves the `chatcli gateway <sub>` forms that only
// read or signal the detached gateway: status, platforms and stop. They
// need no provider and no session, so the caller boots neither. It
// reports false for a sub it does not know. Before, every argument was
// ignored and `chatcli gateway status` tried to serve a second gateway in
// the foreground.
func GatewayLightCommand(sub string) bool {
	switch strings.TrimSpace(sub) {
	case "status", "platforms":
		printGatewayStatus()
	case "stop":
		stopGateway()
	default:
		return false
	}
	return true
}

func printGatewayStatus() {
	names := gateway.RegisteredNames()
	adapters, _ := gateway.BuildConfigured()
	if pid, ok := gatewayRunningPID(); ok {
		fmt.Printf("  %s %s\n", colorize("OK", ColorGreen), i18n.T("gateway.status_running", pid))
	} else {
		fmt.Printf("  %s %s\n", colorize("--", ColorGray), i18n.T("gateway.status_stopped"))
	}
	fmt.Printf("  %s %s\n", colorize(i18n.T("gateway.registered"), ColorYellow), strings.Join(names, ", "))
	fmt.Printf("  %s %d\n", colorize(i18n.T("gateway.configured"), ColorYellow), len(adapters))

	// Voice capability probe: same env the daemon reads, quiet logger so the
	// REPL doesn't see provider-selection chatter.
	probe := transcription.NewFromEnv(zap.NewNop())
	if transcription.IsNull(probe) {
		fmt.Printf("  %s %s\n", colorize(i18n.T("gateway.status_voice"), ColorYellow), i18n.T("gateway.status_voice_off"))
		return
	}
	fmt.Printf("  %s %s\n", colorize(i18n.T("gateway.status_voice"), ColorYellow), probe.Name())
	if pf := transcription.PreflightVoice(probe); len(pf.NeedsFFmpegFormats) > 0 {
		fmt.Printf("    %s\n", colorize(
			i18n.T("gateway.status_voice_warn", strings.Join(pf.NeedsFFmpegFormats, ", "), transcription.FFmpegInstallHint()),
			ColorYellow))
	}
}

// gatewayStartDetached re-execs `chatcli gateway` as a detached background
// process so the interactive REPL stays free, tracking it via a pidfile.
func (cli *ChatCLI) gatewayStartDetached() {
	if pid, ok := gatewayRunningPID(); ok {
		fmt.Printf("  %s %s\n", colorize("--", ColorYellow), i18n.T("gateway.already_running", pid))
		return
	}

	adapters, err := gateway.BuildConfigured()
	if err != nil {
		fmt.Printf("  %s %v\n", colorize("ERR", ColorRed), err)
		return
	}
	if len(adapters) == 0 {
		fmt.Println(colorize("  "+i18n.T("gateway.no_platforms"), ColorYellow))
		return
	}
	// The detached daemon would refuse to serve (empty sender allowlist,
	// unsigned webhook); say why here instead of reporting a start that
	// exits right away.
	if err := gateway.Preflight(adapters); err != nil {
		fmt.Printf("  %s %v\n", colorize("ERR", ColorRed), err)
		return
	}
	names := make([]string, 0, len(adapters))
	for _, a := range adapters {
		names = append(names, a.Name())
	}

	exe, err := os.Executable()
	if err != nil {
		fmt.Printf("  %s %v\n", colorize("ERR", ColorRed), err)
		return
	}
	logPath := gatewayStatePath("gateway.log")
	_ = os.MkdirAll(filepath.Dir(logPath), 0o750)
	logFile, err := os.OpenFile(logPath, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600) // #nosec G304 -- daemon-scoped
	if err != nil {
		fmt.Printf("  %s %v\n", colorize("ERR", ColorRed), err)
		return
	}
	defer func() { _ = logFile.Close() }()

	// Snapshot the REPL's live model so the detached daemon boots on the model
	// the operator is actually using — not the .env default. A later /switch (or
	// /model) updates this file too, and the daemon re-reads it per message.
	cli.writeRuntimeModelState()

	cmd := exec.Command(exe, "gateway") // #nosec G204 -- exe is self, no user args
	cmd.Stdin = nil
	cmd.Stdout = logFile
	cmd.Stderr = logFile
	cmd.SysProcAttr = gatewayDetachAttr()
	if err := cmd.Start(); err != nil {
		fmt.Printf("  %s %v\n", colorize("ERR", ColorRed), err)
		return
	}
	if err := os.WriteFile(gatewayStatePath("gateway.pid"), []byte(strconv.Itoa(cmd.Process.Pid)), 0o600); err != nil {
		cli.logger.Warn("gateway: could not write pidfile")
	}

	fmt.Printf("  %s %s\n", colorize("OK", ColorGreen),
		i18n.T("gateway.started_detached", cmd.Process.Pid, strings.Join(names, ", "), logPath))
}

// gatewayStop signals the detached daemon to terminate and clears the pidfile.
func (cli *ChatCLI) gatewayStop() { stopGateway() }

func stopGateway() {
	pid, ok := gatewayRunningPID()
	if !ok {
		fmt.Printf("  %s %s\n", colorize("--", ColorGray), i18n.T("gateway.status_stopped"))
		return
	}
	proc, err := os.FindProcess(pid)
	if err != nil {
		fmt.Printf("  %s %v\n", colorize("ERR", ColorRed), err)
		return
	}
	if err := gatewayTerminate(proc); err != nil {
		fmt.Printf("  %s %v\n", colorize("ERR", ColorRed), err)
		return
	}
	_ = os.Remove(gatewayStatePath("gateway.pid"))
	fmt.Printf("  %s %s\n", colorize("OK", ColorGreen), i18n.T("gateway.stopped_pid", pid))
}

// RunGatewayForeground builds the configured adapters and runs the messaging
// runner in the foreground until ctx is canceled. It is the body of the
// detached `chatcli gateway` subcommand; the agent runs fully unattended. It
// opens its own hub database — durable and cross-channel, but live-tail push to
// a remote CLI only spans processes via DB-on-connect/resync. For real-time
// cross-process push, co-locate the gateway in the server via
// RunGatewayWithBroker (see CHATCLI_GATEWAY_IN_SERVER).
func (cli *ChatCLI) RunGatewayForeground(ctx context.Context) error {
	cli.SetUnattended(true)

	// /gateway start advertises ~/.chatcli/gateway.log, but the structured (zap)
	// logs go to app.log — so the advertised file sat empty (a false positive).
	// Tee the daemon's logger into gateway.log so the place we point the operator
	// at actually carries the gateway's activity. Done before adapters/runner/
	// agent are built so they all inherit the teed logger.
	if closeTee := cli.teeLoggerToGatewayLog(); closeTee != nil {
		defer closeTee()
	}

	// Cross-channel continuity: back conversations with the shared hub so a
	// thread started on Telegram continues on the notebook (and vice versa).
	// Disabled by the `enabled` setting / CHATCLI_HUB_ENABLED=false; otherwise a
	// failure to open the DB degrades gracefully to per-message handling rather
	// than failing the daemon. A typed-nil must not reach newHubSessions, so we
	// only assign broker on success.
	var broker hub.Store
	if m, err := hub.OpenDefault(ctx, cli.logger); err != nil {
		cli.logger.Warn("gateway: conversation hub unavailable; continuing without cross-channel continuity", zap.Error(err))
	} else if !resolveHubEnabled(ctx, m) {
		// An explicitly disabled hub must never be silent: it kills
		// cross-channel continuity for every conversation the daemon serves.
		cli.logger.Warn("gateway: conversation hub DISABLED via setting/env; replies have no cross-channel continuity",
			zap.String("source", hubEnabledSource(ctx, m)))
		_ = m.Close()
	} else {
		if n, e := m.PurgeIdle(ctx, resolveHubTTL(ctx, m)); e == nil && n > 0 {
			cli.logger.Info("gateway: purged idle conversations", zap.Int("count", n))
		}
		broker = m
		cli.logger.Info("gateway: conversation hub active",
			zap.String("principal", resolveHubPrincipal(ctx, m)),
			zap.Bool("isolate", resolveHubIsolate(ctx, m)),
			zap.Duration("idle_ttl", resolveHubTTL(ctx, m)))
		defer func() { _ = m.Close() }()
	}
	return cli.runGateway(ctx, broker)
}

// RunGatewayWithBroker runs the gateway sharing an existing hub broker (the gRPC
// server's). Because the fan-out Manager is in-memory, sharing one broker in a
// single process is what makes a Telegram message push live to a connected
// notebook in real time. The caller owns the broker's lifecycle.
func (cli *ChatCLI) RunGatewayWithBroker(ctx context.Context, broker hub.Broker) error {
	cli.SetUnattended(true)
	return cli.runGateway(ctx, broker)
}

// runGateway builds the configured adapters and runs the messaging runner until
// ctx is canceled, backing conversations with the given hub store (nil = no
// cross-channel continuity).
func (cli *ChatCLI) runGateway(ctx context.Context, broker hub.Store) error {
	// Adopt the interactive session's live model before serving (the daemon is a
	// separate process that snapshotted .env at boot). Per-message refresh in
	// gatewayAgentFunc keeps it current after a /switch while the daemon runs.
	cli.refreshGatewayModel()

	// Squad mail flows through the shared hub store: directives sent from
	// the REPL process (/mail send) reach agents running in this daemon and
	// vice versa. No-op when a bridge is already active in this process.
	stopMailBridge := startMailHubBridge(ctx, broker, mail.Default(), cli.logger)
	defer stopMailBridge()

	// Mirror this daemon's agent runs into the hub so a REPL's /agents can
	// watch (and cancel) them live. No-op when the store lacks the
	// capability or CHATCLI_HUB_RUNS is off.
	stopRunsBridge := startRunsHubBridge(ctx, broker, runs.Default(), cli.logger)
	defer stopRunsBridge()

	// Mirror the parks taken on this daemon's turns so a REPL's @park cancel
	// wakes the in-turn waiter here instead of resuming the park twice.
	stopParkBridge := startParkHubBridge(ctx, broker, cli, "gateway", cli.logger)
	defer stopParkBridge()

	adapters, err := gateway.BuildConfigured()
	if err != nil {
		return err
	}
	if len(adapters) == 0 {
		return fmt.Errorf("%s", i18n.T("gateway.no_platforms"))
	}
	names := make([]string, 0, len(adapters))
	for _, a := range adapters {
		names = append(names, a.Name())
		// Builders create adapters with a no-op logger (they run at import
		// time). Inject the daemon's real logger now so adapter events and
		// every external API request land in the log.
		if la, ok := a.(gateway.LoggerAware); ok {
			la.SetLogger(cli.logger)
		}
	}
	// Startup line so gateway.log is never empty while the daemon is live —
	// immediate proof the advertised log is the one actually being written.
	cli.logger.Info("gateway started",
		zap.Strings("platforms", names), zap.Int("adapters", len(adapters)))

	sessions := newHubSessions(broker, cli.logger)
	sessions.loadBindings(ctx)

	// Voice support: build the transcription provider once (self-hosted-first,
	// per CHATCLI_TRANSCRIPTION_*). Null when nothing is usable — voice
	// messages then get a friendly "enable transcription" reply instead of
	// being silently dropped.
	transcriber := transcription.NewFromEnv(cli.logger)
	if !transcription.IsNull(transcriber) {
		cli.logger.Info("gateway: voice transcription enabled", zap.String("provider", transcriber.Name()))
		logVoicePreflight(cli.logger, transcriber)
	}
	// Self-provisioning backends (embedded whisper) download their engine and
	// model on first use; kick that off now, tied to the daemon lifetime, so
	// the one-time fetch races startup instead of the first voice note.
	if prov, ok := transcriber.(transcription.Provisioner); ok {
		go func() {
			if err := prov.EnsureReady(ctx); err != nil {
				cli.logger.Warn("gateway: transcription engine provisioning failed", zap.Error(err))
			}
		}()
	}

	imgOutbox := newGatewayImageOutbox()
	// The daemon lives for days: re-run retention periodically (the REPL
	// runs it once at boot) so tenant parks, sessions, transcripts and the
	// memory queue actually expire.
	go cli.runRetentionLoop(ctx, retentionInterval)
	runner := gateway.NewRunner(adapters, cli.gatewayAgentFunc(sessions, transcriber, imgOutbox), cli.logger, 0)
	runner.SetThinkingNotice(i18n.T("gateway.thinking"))
	runner.SetVoicePrefs(gateway.SharedVoicePrefs())
	cli.maybeEnableVoiceReplies(runner)
	cli.maybeEnableImageReplies(runner, imgOutbox)
	defer cli.settleSpendOnExit(context.WithoutCancel(ctx))
	return runner.Run(ctx)
}

// Voice reply policy values parsed from CHATCLI_GATEWAY_VOICE_REPLY.
const (
	voiceReplyAuto   = "auto"   // reply in kind: voice in → voice out (default)
	voiceReplyAlways = "always" // every final reply carries audio
	voiceReplyNever  = "never"  // replies stay text-only
)

// speechReplyDirective is appended to the task when the answer will also be
// delivered as synthesized audio, so the model writes for the ear. English on
// purpose: models follow English instructions most reliably, and the reply
// language is driven by the conversation, not by this note.
const speechReplyDirective = "[voice] This reply will also be spoken aloud as synthesized audio. " +
	"Write it to be heard: natural conversational prose in the user's language, short sentences, " +
	"no emojis or emoticons, no markdown formatting, no bullet lists or tables, " +
	"and avoid URLs or code unless the user explicitly asked for them."

// voiceReplyMode parses CHATCLI_GATEWAY_VOICE_REPLY. Empty and "auto" reply in
// kind; legacy boolean values keep their meaning: true → always, false → never.
// Unrecognized values fall back to auto so a typo never silences the gateway.
func voiceReplyMode(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", voiceReplyAuto, "in-kind", "inkind":
		return voiceReplyAuto
	case voiceReplyAlways:
		return voiceReplyAlways
	case voiceReplyNever, "off":
		return voiceReplyNever
	}
	if enabled, err := strconv.ParseBool(strings.TrimSpace(raw)); err == nil {
		if enabled {
			return voiceReplyAlways
		}
		return voiceReplyNever
	}
	return voiceReplyAuto
}

// maybeEnableVoiceReplies wires a TTS-backed voice synthesizer onto the runner
// according to CHATCLI_GATEWAY_VOICE_REPLY: auto (default) answers voice
// messages with voice, always speaks every final reply, never keeps replies
// text-only. Any configured TTS backend works — the synthesizer is provider
// agnostic. The clip is requested as ogg/opus so Telegram delivers a native
// voice note; other formats degrade to an audio file, and text-only adapters
// ignore it.
func (cli *ChatCLI) maybeEnableVoiceReplies(runner *gateway.Runner) {
	mode := voiceReplyMode(os.Getenv("CHATCLI_GATEWAY_VOICE_REPLY"))
	if mode == voiceReplyNever {
		return
	}
	provider := tts.NewFromEnv(cli.logger)
	if tts.IsNull(provider) {
		// In auto mode the absence of a backend is the unconfigured default —
		// stay quiet. Only an explicit "always" earns a warning.
		if mode == voiceReplyAlways {
			cli.logger.Warn("gateway: voice reply requested but no TTS backend configured; replies stay text-only")
		}
		return
	}
	format := strings.TrimSpace(os.Getenv("CHATCLI_TTS_VOICE_FORMAT"))
	if format == "" {
		format = "ogg"
	}
	voice := strings.TrimSpace(os.Getenv("CHATCLI_TTS_VOICE"))
	cli.logger.Info("gateway: voice replies enabled",
		zap.String("tts", provider.Name()), zap.String("mode", mode), zap.String("format", format))

	if mode == voiceReplyAlways {
		runner.SetVoiceMode(gateway.VoiceModeAlways)
	}
	runner.SetVoiceSynthesizer(func(ctx context.Context, text string) *gateway.OutboundAudio {
		// Replies are markdown; flatten to plain prose so no backend reads
		// asterisks and pipes out loud.
		spoken := tts.StripForSpeech(text)
		if spoken == "" {
			return nil
		}
		audio, err := tts.SynthesizeTraced(ctx, provider, spoken, voice, format)
		if err != nil {
			cli.logger.Warn("gateway: TTS synthesis failed; sending text", zap.Error(err))
			return nil
		}
		// Backends that ignore the format hint emit raw wav/aiff, which
		// Telegram shows as a dead file. Convert to a playable OGG/Opus voice
		// note whenever that is what was asked for.
		if format == "ogg" || format == "opus" {
			audio = tts.ToVoiceNote(ctx, audio, cli.logger)
		}
		return &gateway.OutboundAudio{Data: audio.Data, Mime: audio.Mime, FileName: "reply." + audio.Ext}
	})
}

// Image reply policy values parsed from CHATCLI_GATEWAY_IMAGE_REPLY.
const (
	imageReplyAuto  = "auto"  // attach a picture whenever the agent produced one (default)
	imageReplyNever = "never" // never send pictures, even if generated
)

// imageReplyMode parses CHATCLI_GATEWAY_IMAGE_REPLY. Empty/"auto"/truthy →
// auto; "never"/"off"/falsey → never. Unknown values fall back to auto.
func imageReplyMode(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", imageReplyAuto, "always", "on":
		return imageReplyAuto
	case imageReplyNever, "off":
		return imageReplyNever
	}
	if enabled, err := strconv.ParseBool(strings.TrimSpace(raw)); err == nil && !enabled {
		return imageReplyNever
	}
	return imageReplyAuto
}

// gatewayImageOutbox holds, per session, the picture the agent produced during
// the just-finished run until the runner attaches it to the final reply. Runs
// are serialized in the agent func, but the runner sends concurrently, so the
// per-session map is mutex-guarded and keyed to avoid cross-session bleed.
type gatewayImageOutbox struct {
	mu sync.Mutex
	m  map[string]*gateway.OutboundImage
}

func newGatewayImageOutbox() *gatewayImageOutbox {
	return &gatewayImageOutbox{m: make(map[string]*gateway.OutboundImage)}
}

func (o *gatewayImageOutbox) put(session string, img *gateway.OutboundImage) {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.m[session] = img
}

func (o *gatewayImageOutbox) take(session string) *gateway.OutboundImage {
	o.mu.Lock()
	defer o.mu.Unlock()
	img := o.m[session]
	delete(o.m, session)
	return img
}

// maybeEnableImageReplies wires the runner to attach a generated/edited image
// to the final reply per CHATCLI_GATEWAY_IMAGE_REPLY (auto default, never off).
func (cli *ChatCLI) maybeEnableImageReplies(runner *gateway.Runner, outbox *gatewayImageOutbox) {
	if imageReplyMode(os.Getenv("CHATCLI_GATEWAY_IMAGE_REPLY")) == imageReplyNever {
		return
	}
	cli.logger.Info("gateway: image replies enabled")
	runner.SetImageProvider(func(_ context.Context, session string) *gateway.OutboundImage {
		return outbox.take(session)
	})
}

// loadFirstGeneratedImage reads the first existing image path into an
// OutboundImage. Returns nil when there is nothing to send or it is unreadable.
func loadFirstGeneratedImage(paths []string) *gateway.OutboundImage {
	for _, p := range paths {
		data, err := os.ReadFile(p) //#nosec G304 -- path written by the @image tool during this run, not external input
		if err != nil || len(data) == 0 {
			continue
		}
		mime, ok := models.DetectImageMediaType(data)
		if !ok {
			mime = "image/png"
		}
		return &gateway.OutboundImage{Data: data, Mime: mime, FileName: filepath.Base(p)}
	}
	return nil
}

// teeLoggerToGatewayLog adds a JSON sink at gatewayStatePath("gateway.log") to
// cli.logger so the daemon's structured logs land in the file /gateway start
// advertises (in addition to app.log). Returns a closer for the file, or nil
// when it can't be opened (logging then stays app.log-only — no false promise
// is broken because the tee simply didn't attach).
func (cli *ChatCLI) teeLoggerToGatewayLog() func() {
	path := gatewayStatePath("gateway.log")
	_ = os.MkdirAll(filepath.Dir(path), 0o750)
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600) // #nosec G304 -- daemon-scoped
	if err != nil {
		cli.logger.Warn("gateway: could not open gateway.log for tee", zap.Error(err))
		return nil
	}
	encCfg := zap.NewProductionEncoderConfig()
	encCfg.EncodeTime = zapcore.ISO8601TimeEncoder
	enc := zapcore.NewJSONEncoder(encCfg)
	extra := zapcore.NewCore(enc, zapcore.AddSync(f), zapcore.InfoLevel)
	cli.logger = cli.logger.WithOptions(zap.WrapCore(func(c zapcore.Core) zapcore.Core {
		return zapcore.NewTee(c, extra)
	}))
	return func() { _ = f.Close() }
}

// gatewayAgentFunc returns an AgentFunc that runs each inbound message through
// the real (unattended) coder ReAct loop, streaming a short filtered action
// feed via the ctx emitter and returning the model's clean prose answer. The
// coder engine — not the legacy ```execute one-shot — gives the daemon real
// tool capability: it can read/create/edit files, run commands and iterate,
// while the gateway persona keeps the reply concise and chat-friendly. Runs
// serialize because the loop mutates shared ChatCLI state (history,
// lastAgentReply) and redirects os.Stdout for capture.
func (cli *ChatCLI) gatewayAgentFunc(sessions *hubSessions, transcriber transcription.Provider, imgOutbox *gatewayImageOutbox) gateway.AgentFunc {
	var mu sync.Mutex

	imageRepliesOn := imageReplyMode(os.Getenv("CHATCLI_GATEWAY_IMAGE_REPLY")) != imageReplyNever

	transcribeLang := strings.TrimSpace(os.Getenv("CHATCLI_TRANSCRIPTION_LANG"))

	// Voice output posture, resolved once: whether a synthesizer exists and the
	// global mode. Per message this combines with the session preference so the
	// model can be told its reply will be spoken (nil logger: the synthesizer
	// wired in maybeEnableVoiceReplies already logged the backend).
	globalVoiceMode := gateway.VoiceModeInKind
	if voiceReplyMode(os.Getenv("CHATCLI_GATEWAY_VOICE_REPLY")) == voiceReplyAlways {
		globalVoiceMode = gateway.VoiceModeAlways
	}
	voiceConfigured := voiceReplyMode(os.Getenv("CHATCLI_GATEWAY_VOICE_REPLY")) != voiceReplyNever &&
		!tts.IsNull(tts.NewFromEnv(nil))

	return func(ctx context.Context, session, text string) (string, error) {
		mu.Lock()
		defer mu.Unlock()

		// Stamp the session being served so the @voice tool knows which
		// conversation asked to start/stop audio replies. Runs are serialized
		// by mu, so exactly one session is active at a time.
		prefs := gateway.SharedVoicePrefs()
		prefs.SetActiveSession(session)
		defer prefs.SetActiveSession("")

		// Mirror the operator's current model: a /switch (or /model) in the REPL
		// while the daemon runs lands here as a runtime-state change. Done under
		// the lock so the client swap can't race a concurrent run.
		cli.refreshGatewayModel()

		if cli.Client == nil {
			return "", fmt.Errorf("no active model")
		}

		// Recover the originating message (Platform/UserID drive cross-channel
		// identity). The Runner always installs it; the fallback derives a best-
		// effort identity from the session key so the agent still works.
		msg, ok := gateway.InboundFromContext(ctx)
		if !ok {
			platform, chatID, _ := strings.Cut(session, ":")
			msg = gateway.InboundMessage{Platform: platform, ChatID: chatID, UserID: chatID, Text: text}
		}

		// Voice message: transcribe to text before anything else, so the hub
		// records the transcript and the engine sees a normal text request.
		if msg.Audio != nil && len(msg.Audio.Data) > 0 {
			transcript, handled, reply := cli.transcribeInbound(ctx, transcriber, transcribeLang, &msg)
			if handled {
				return reply, nil // disabled / failed / empty — answered directly
			}
			msg.Text = transcript
		}

		// Multi-tenant gateway: with hub isolation on, this sender's own
		// store set (sessions, memory, contexts, CCR, costs, transcript and
		// live history) is installed for the turn and the shared set is
		// restored afterwards. No-op for the shared principal.
		leave, tenantErr := cli.enterGatewayTenant(ctx, sessions, msg.Platform, msg.UserID)
		if tenantErr != nil {
			// Isolation is a promise: a principal whose store set cannot be
			// built is answered with an error, never served from the
			// shared stores.
			return i18n.T("gateway.tenant_unavailable"), nil
		}
		if leave != nil {
			defer leave()
		}
		// An isolated principal's agent sees only the background processes
		// it started, like the rest of its stores.
		ctx = cli.withTenantProcOwner(ctx)

		// Session control from the channel: "/session attach|detach|status|
		// save|list|new" binds this sender's principal to a named saved
		// session (cross-surface continuity with the REPL/MCP/ACP). Handled
		// before image staging (so an image captioned "/session …" cannot
		// leak its attachment into the next run) and before the engine ever
		// sees the text; anything else falls through untouched.
		if reply, handled := cli.handleGatewaySessionCommand(ctx, sessions, msg); handled {
			return reply, nil
		}

		// Slash-command expansion: a channel message invoking "/deploy prod"
		// expands to its template before the coder engine sees it. Gateway is
		// unattended — the pre-exec gate resolves through policy/automode,
		// never a prompt.
		if expanded, isCmd := cli.expandSlashCommandInput(ctx, msg.Text, false); isCmd {
			msg.Text = expanded
		}

		// Attachments (an image, a PDF) are staged for the run; a message
		// that is only an attachment gets a default instruction.
		cli.stageInboundAttachments(ctx, &msg)

		// Resolve the sender's shared conversation and record the incoming turn
		// before running, so the message survives even if the run fails. preamble
		// carries the prior dialog (across every channel) as context.
		conv := sessions.begin(ctx, msg)
		// Bound principal: the named session file (which carries the turns
		// other surfaces wrote through) replaces the hub backlog as context,
		// so the two threads are never interleaved.
		boundSession := sessions.sessionBindingFor(ctx, conv.principal)
		if boundSession != "" {
			if pre := cli.renderNamedSessionPreamble(boundSession); pre != "" {
				conv.preamble = pre
			}
		}
		task := msg.Text
		if pre := conv.preamble; pre != "" {
			task = pre + "\n\nCurrent request: " + msg.Text
		}

		// When this reply will be synthesized to audio, tell the model up
		// front: emojis, bullet lists and tables read terribly out loud, and
		// only the model can phrase for the ear.
		if voiceConfigured && gateway.PlatformRepliesWithAudio(msg.Platform) &&
			gateway.VoiceDecision(gateway.SharedVoicePrefs(), session, globalVoiceMode, msg.Audio != nil) {
			task += "\n\n" + speechReplyDirective
		}

		// Discard any stale generated-image paths from a prior run so this
		// reply only carries pictures produced now. Runs are serialized by mu.
		if imageRepliesOn {
			_ = plugins.TakeGeneratedImages()
		}

		emit := gateway.Progress(ctx)
		if gatewayStructuredProgressEnabled() {
			// Structured telemetry: typed agent events (reasoning, tool
			// start/end, plan) plus per-worker run progress from the run
			// registry replace stdout scraping. Install/restore of the
			// event sink is safe here: mu serializes every gateway turn
			// and the daemon runs no other event consumer.
			sink := newGatewayEventsSink(emit)
			prevSink := cli.agentEventSink
			cli.agentEventSink = sink
			stopWatch := watchRunsProgress(ctx, runs.Default(), emit, gatewayRunsWatchInterval)
			_, err := cli.RunGatewayCoderStreaming(ctx, task, nil)
			stopWatch()
			cli.agentEventSink = prevSink
			if err != nil {
				return "", err
			}
		} else {
			// Legacy path: scrape the rendered stdout line by line.
			var lastSent string
			stream := func(line string) {
				s := gatewayCleanLine(line)
				if s == "" || s == lastSent { // drop noise and consecutive duplicates
					return
				}
				lastSent = s
				emit(s)
			}
			if _, err := cli.RunGatewayCoderStreaming(ctx, task, stream); err != nil {
				return "", err
			}
		}

		// If the agent generated/edited an image during the run, stash it for
		// the runner to attach to the final reply on photo-capable adapters.
		if imageRepliesOn {
			if img := loadFirstGeneratedImage(plugins.TakeGeneratedImages()); img != nil {
				imgOutbox.put(session, img)
			}
		}

		// The clean prose answer was captured (and not printed) during the run.
		reply := strings.TrimSpace(cli.lastAgentReply)
		if reply == "" {
			reply = "✅ " + i18n.T("gateway.task_done")
		}
		conv.finish(ctx, reply)
		// Bound principal: write the completed turn through to the named
		// session file so the REPL/MCP/ACP pick the thread up from the store.
		if boundSession != "" {
			cli.appendNamedSessionTurn(boundSession, msg.Text, reply)
		}
		return reply, nil
	}
}

// inboundImageToModels converts a hydrated gateway image attachment into the
// provider-agnostic models.ImageContent carried on a user turn. It returns a
// 0- or 1-element slice (downstream callers carry a slice): an attachment
// without bytes or with an unsupported media type yields none.
func inboundImageToModels(im *gateway.InboundImage) []models.ImageContent {
	if im == nil || len(im.Data) == 0 {
		return nil
	}
	mime := im.MimeType
	if _, ok := models.NormalizeImageMediaType(mime); !ok {
		// Fall back to sniffing when the platform sent no/!supported MIME.
		if sniffed, ok2 := models.DetectImageMediaType(im.Data); ok2 {
			mime = sniffed
		} else {
			return nil
		}
	}
	return []models.ImageContent{{
		MediaType: mime,
		Data:      im.Data,
		FileName:  im.FileName,
	}}
}

// transcribeInbound converts a voice message to text. It returns handled=true
// with a user-facing reply when transcription is unavailable, fails, or yields
// nothing — those cases are answered directly without running the engine.
// Otherwise it returns the transcript, merged with any caption already on the
// message, for the caller to use as the request text.
func (cli *ChatCLI) transcribeInbound(ctx context.Context, t transcription.Provider, lang string, msg *gateway.InboundMessage) (transcript string, handled bool, reply string) {
	if transcription.IsNull(t) {
		return "", true, i18n.T("gateway.audio.disabled")
	}
	gateway.Progress(ctx)(i18n.T("gateway.audio.transcribing"))

	tctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	out, err := transcription.TranscribeTraced(tctx, t, msg.Audio.Data, msg.Audio.MimeType, msg.Audio.FileName, lang)
	if err != nil {
		cli.logger.Warn("gateway: transcription failed", zap.Error(err))
		return "", true, transcriptionFailureReply(err)
	}
	out = strings.TrimSpace(out)
	if out == "" {
		return "", true, i18n.T("gateway.audio.empty")
	}
	cli.logger.Info("gateway: voice transcribed", zap.Int("chars", len(out)))

	if caption := strings.TrimSpace(msg.Text); caption != "" {
		return caption + "\n\n[voice transcript] " + out, false, ""
	}
	return out, false, ""
}

// transcriptionFailureReply maps a transcription error onto the user-facing
// reply, surfacing actionable causes (a missing ffmpeg gets the per-platform
// install command) instead of a generic failure.
func transcriptionFailureReply(err error) string {
	if errors.Is(err, transcription.ErrNeedsFFmpeg) {
		return i18n.T("gateway.audio.needs_ffmpeg", transcription.FFmpegInstallHint())
	}
	return i18n.T("gateway.audio.failed")
}

// logVoicePreflight warns the operator at daemon startup about degraded voice
// decoding, so the discovery moment is the log line — not the first user
// voice note that fails.
func logVoicePreflight(logger *zap.Logger, t transcription.Provider) {
	pf := transcription.PreflightVoice(t)
	if len(pf.NeedsFFmpegFormats) == 0 {
		return
	}
	logger.Warn("gateway: voice preflight — ffmpeg not found; OGG/Opus voice notes decode in pure Go, other formats will be rejected",
		zap.Strings("needs_ffmpeg", pf.NeedsFFmpegFormats),
		zap.String("install", transcription.FFmpegInstallHint()))
}

// gatewayStructuredProgressEnabled reports whether gateway turns emit
// structured agent-event telemetry (default) instead of scraping stdout.
// CHATCLI_GATEWAY_STRUCTURED_PROGRESS=false restores the legacy path.
func gatewayStructuredProgressEnabled() bool {
	v := strings.ToLower(strings.TrimSpace(os.Getenv("CHATCLI_GATEWAY_STRUCTURED_PROGRESS")))
	return v != "false" && v != "0" && v != "off"
}

// gatewayCleanLine trims a streamed line, strips box-drawing/decorative runes,
// and drops anything left without letters or digits, so the chat sees concise
// action lines instead of UI chrome.
func gatewayCleanLine(line string) string {
	// Strip box-drawing, block and arrow decoration that surrounds agent UI.
	cleaned := strings.Map(func(r rune) rune {
		if r == '\r' {
			return -1
		}
		if r >= 0x2500 && r <= 0x259F { // box drawing + block elements
			return -1
		}
		return r
	}, line)

	s := strings.TrimSpace(cleaned)
	if s == "" {
		return ""
	}
	for _, r := range s {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return s
		}
	}
	return ""
}

// ── daemon state helpers ───────────────────────────────────────

// gatewayStatePath returns ~/.chatcli/<name>, falling back to the temp dir.
func gatewayStatePath(name string) string {
	home, err := os.UserHomeDir()
	if err != nil {
		return filepath.Join(os.TempDir(), name)
	}
	return filepath.Join(stateroot.Under(home), name)
}

// gatewayRunningPID returns the daemon PID if the pidfile points at a live
// process, clearing a stale pidfile otherwise.
func gatewayRunningPID() (int, bool) {
	data, err := os.ReadFile(gatewayStatePath("gateway.pid")) // #nosec G304 -- daemon-scoped
	if err != nil {
		return 0, false
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(data)))
	if err != nil || pid <= 0 {
		return 0, false
	}
	if !gatewayProcessAlive(pid) {
		_ = os.Remove(gatewayStatePath("gateway.pid"))
		return 0, false
	}
	return pid, true
}

// gatewayContextTurns bounds how many prior dialog turns are fed back as
// context per run, keeping the prompt bounded on a long-lived daemon.
const gatewayContextTurns = 12

// hubSessions backs gateway conversations with the shared conversation hub, so
// a thread is the same across Telegram/Slack/WhatsApp and the notebook CLI. A
// sender (platform,userID) is mapped to a principal: an explicit binding merges
// channels into one named identity (shared with the connected CLI), while an
// unbound sender falls back to an isolated per-channel principal — the daemon
// still works for everyone, and no message leaks across identities.
type hubSessions struct {
	store  hub.Store // nil when the hub could not be opened (degrade to no continuity)
	logger *zap.Logger

	// noStoreOnce rate-limits the "serving without hub" warning to one line
	// per daemon run instead of one per message.
	noStoreOnce sync.Once
}

func newHubSessions(store hub.Store, logger *zap.Logger) *hubSessions {
	if logger == nil {
		logger = zap.NewNop()
	}
	return &hubSessions{store: store, logger: logger}
}

// loadBindings seeds the store with explicit channel→principal bindings from
// CHATCLI_HUB_BINDINGS, formatted as "telegram:123=alice;slack:U1=alice"
// (entries separated by ';' or ','). Malformed entries are skipped with a warn.
func (s *hubSessions) loadBindings(ctx context.Context) {
	if s.store == nil {
		return
	}
	raw := strings.TrimSpace(os.Getenv("CHATCLI_HUB_BINDINGS"))
	if raw == "" {
		return
	}
	for _, entry := range strings.FieldsFunc(raw, func(r rune) bool { return r == ';' || r == ',' }) {
		entry = strings.TrimSpace(entry)
		if entry == "" {
			continue
		}
		left, principal, ok := strings.Cut(entry, "=")
		platform, userID, ok2 := strings.Cut(strings.TrimSpace(left), ":")
		principal = strings.TrimSpace(principal)
		if !ok || !ok2 || platform == "" || userID == "" || principal == "" {
			s.logger.Warn("gateway: skipping malformed hub binding", zap.String("entry", entry))
			continue
		}
		if err := s.store.Bind(ctx, platform, userID, principal); err != nil {
			s.logger.Warn("gateway: failed to apply hub binding", zap.String("entry", entry), zap.Error(err))
		}
	}
}

// principalFor maps a sender to its principal. An explicit binding always wins.
// By default (single-user), unbound senders collapse to the shared principal so
// the bot and the local CLI share one conversation with zero config. A
// multi-user or public bot sets CHATCLI_HUB_ISOLATE=true to keep each channel
// identity in its own conversation, so one user never sees another's thread.
func (s *hubSessions) principalFor(ctx context.Context, platform, userID string) string {
	if s.store != nil {
		if p, err := s.store.ResolvePrincipal(ctx, platform, userID); err == nil {
			return p
		}
	}
	if resolveHubIsolate(ctx, s.store) {
		return platform + ":" + userID
	}
	return resolveHubPrincipal(ctx, s.store)
}

// gatewayTurn is the per-message handle returned by begin: it carries the
// preamble to feed the run and knows where to record the assistant reply.
type gatewayTurn struct {
	sessions  *hubSessions
	convID    string
	principal string
	channel   string
	preamble  string
}

// begin resolves the sender's shared conversation, records the incoming user
// turn, and builds the preamble from prior dialog. It never fails the run:
// hub errors degrade to an empty preamble.
func (s *hubSessions) begin(ctx context.Context, msg gateway.InboundMessage) *gatewayTurn {
	turn := &gatewayTurn{sessions: s, channel: msg.Platform}
	if s.store == nil {
		pulse.Point(pulse.KindBackground, "hub:begin", pulse.ParentFrom(ctx), pulse.StatusBlocked, map[string]string{"reason": "no_store"})
		s.noStoreOnce.Do(func() {
			s.logger.Warn("gateway: serving WITHOUT conversation hub — replies have no dialog context and are not shared with the CLI")
		})
		return turn
	}
	ctx, span := pulseBeginHub(ctx, "hub:begin")
	span.With("channel", msg.Platform)
	turn.principal = s.principalFor(ctx, msg.Platform, msg.UserID)
	convID, err := s.store.Resolve(ctx, turn.principal)
	if err != nil {
		span.EndErr(err)
		s.logger.Warn("gateway: hub resolve failed; no continuity this turn", zap.Error(err))
		return turn
	}
	turn.convID = convID

	// Context first, from the dialog so far (before this message lands).
	recent, readErr := s.store.Read(ctx, convID, 0, 0)
	if readErr != nil {
		s.logger.Warn("gateway: hub read failed", zap.Error(readErr))
	}
	turn.preamble = renderGatewayPreamble(recent)

	_, appendErr := s.store.Append(ctx, models.ConversationEvent{
		ConvID:    convID,
		Principal: turn.principal,
		Channel:   msg.Platform,
		Role:      models.ConvRoleUser,
		Content:   msg.Text,
	})
	if appendErr != nil {
		s.logger.Warn("gateway: hub append (user) failed", zap.Error(appendErr))
	}
	span.With("history", strconv.Itoa(len(recent))).EndErr(errors.Join(readErr, appendErr))
	return turn
}

// finish records the assistant reply on the shared conversation.
func (t *gatewayTurn) finish(ctx context.Context, reply string) {
	if t.sessions == nil || t.sessions.store == nil || t.convID == "" || reply == "" {
		return
	}
	ctx, span := pulseBeginHub(ctx, "hub:finish")
	span.With("channel", t.channel)
	_, err := t.sessions.store.Append(ctx, models.ConversationEvent{
		ConvID:    t.convID,
		Principal: t.principal,
		Channel:   t.channel,
		Role:      models.ConvRoleAssistant,
		Content:   reply,
	})
	span.EndErr(err)
	if err != nil {
		t.sessions.logger.Warn("gateway: hub append (assistant) failed", zap.Error(err))
	}
}

// renderGatewayPreamble turns the most recent dialog turns into a compact
// context block, or "" when the conversation is new. tool_summary/checkpoint
// events are surfaced as system context (see ConversationEvent.ToMessage).
func renderGatewayPreamble(events []models.ConversationEvent) string {
	if len(events) == 0 {
		return ""
	}
	if len(events) > gatewayContextTurns {
		events = events[len(events)-gatewayContextTurns:]
	}
	var b strings.Builder
	b.WriteString("Earlier in this conversation (across all channels):")
	for _, ev := range events {
		text := strings.TrimSpace(ev.Content)
		if text == "" {
			continue
		}
		switch ev.Role {
		case models.ConvRoleUser:
			b.WriteString("\n- user: ")
		case models.ConvRoleAssistant:
			b.WriteString("\n- assistant: ")
		default:
			b.WriteString("\n- note: ")
		}
		b.WriteString(text)
	}
	return b.String()
}

// stageInboundAttachments stages a channel message's image and PDF for the
// coder run. The run's model gating decides native input vs the fallbacks
// (vision describe, PDF text). An attachment without a caption still gets a
// default instruction so the engine has a task.
func (cli *ChatCLI) stageInboundAttachments(ctx context.Context, msg *gateway.InboundMessage) {
	if imgs := inboundImageToModels(msg.Image); len(imgs) > 0 {
		cli.pendingInboundImages = imgs
		if strings.TrimSpace(msg.Text) == "" {
			msg.Text = i18n.T("gateway.image.default_prompt")
		}
	}
	if msg.Document != nil && len(msg.Document.Data) > 0 {
		name := msg.Document.FileName
		if strings.TrimSpace(name) == "" {
			name = "document.pdf"
		}
		cli.pendingInboundDocuments = []models.DocumentContent{cli.readPDF(ctx, msg.Document.Data, name)}
		if strings.TrimSpace(msg.Text) == "" {
			msg.Text = i18n.T("gateway.document.default_prompt")
		}
	}
}
