package utils

import (
	"context"
	"errors"
	"fmt"
	"net"
	"strconv"
	"time"

	"github.com/diillson/chatcli/i18n"
	"github.com/diillson/chatcli/pkg/pulse"
	"go.uber.org/zap"
)

// APIError é um erro estruturado para respostas HTTP com status code.
type APIError struct {
	StatusCode int
	Message    string
}

func (e *APIError) Error() string {
	return fmt.Sprintf("API error: status %d - %s", e.StatusCode, e.Message)
}

// maxBackoff is the maximum backoff duration between retry attempts.
const maxBackoff = 30 * time.Second

// slowTimeoutNoRetry is how long an attempt may run before a timeout stops
// being worth a second try. A timeout that fires within seconds is a dial or
// handshake hiccup and the next attempt usually goes through. One that fires
// after minutes means the whole request budget ran out: sending the same
// request again spends the same minutes again, in silence, and with the
// default five attempts turned a ten-minute limit into most of an hour.
var slowTimeoutNoRetry = 2 * time.Minute

// RetryNotice describes one retry that is about to happen.
type RetryNotice struct {
	// Attempt is the attempt that just failed, MaxAttempts the ceiling.
	Attempt, MaxAttempts int
	// Backoff is the wait before the next attempt.
	Backoff time.Duration
	// Cause is "timeout" or the HTTP status code; the error text never travels.
	Cause string
}

type retryObserverKey struct{}

// WithRetryObserver returns a context whose retries are reported to fn before
// each wait. It is how an interactive surface tells the person waiting that
// the request failed and is going out again; a background caller leaves it
// unset and its retries stay in the log.
func WithRetryObserver(ctx context.Context, fn func(RetryNotice)) context.Context {
	if fn == nil {
		return ctx
	}
	return context.WithValue(ctx, retryObserverKey{}, fn)
}

func notifyRetry(ctx context.Context, n RetryNotice) {
	if fn, _ := ctx.Value(retryObserverKey{}).(func(RetryNotice)); fn != nil {
		fn(n)
	}
}

// Retry executa uma função com retry exponencial para erros temporários.
// - maxAttempts: Número máximo de tentativas (lido de ENV ou default).
// - initialBackoff: Tempo inicial de espera entre tentativas (lido de ENV ou default).
// - fn: Função a executar, que recebe ctx e retorna um resultado genérico T e erro.
//
// Three failures end the loop at once, whatever attempts remain: an error
// that is not temporary, a context that is already done (the caller gave up
// or its own deadline passed, so every further attempt would fail the same
// way), and a timeout that took longer than slowTimeoutNoRetry to fire.
func Retry[T any](ctx context.Context, logger *zap.Logger, maxAttempts int, initialBackoff time.Duration, fn func(context.Context) (T, error)) (T, error) {
	var result T
	backoff := initialBackoff

	for attempt := 1; attempt <= maxAttempts; attempt++ {
		started := time.Now()
		res, err := fn(ctx)
		if err == nil {
			logger.Debug("Requisição bem-sucedida na tentativa",
				zap.Int("attempt", attempt))
			return res, nil
		}

		took := time.Since(started)
		if why := noRetryReason(ctx, err, took); why != "" {
			if why == reasonSlowTimeout {
				// The raw cause is a bare "context deadline exceeded" on most
				// providers; say how long the wait was and that it is over.
				err = fmt.Errorf("%s: %w", i18n.T("llm.retry.timeout_final", took.Round(time.Second).String()), err)
			}
			logger.Error("Erro permanente na requisição, abortando",
				zap.Int("attempt", attempt),
				zap.String("reason", why),
				zap.Error(err))
			return result, err
		}
		if attempt == maxAttempts {
			logger.Error("Máximo de tentativas excedido",
				zap.Int("attempt", attempt),
				zap.Error(err))
			return result, err
		}

		logger.Warn("Erro temporário detectado, retentando",
			zap.Int("attempt", attempt),
			zap.Int("max_attempts", maxAttempts),
			zap.Error(err),
			zap.Duration("backoff", backoff))
		notifyRetry(ctx, RetryNotice{Attempt: attempt, MaxAttempts: maxAttempts, Backoff: backoff, Cause: retryCause(err)})
		pulseRetry(ctx, attempt, maxAttempts, backoff, err)
		if !sleepCtx(ctx, backoff) {
			// Cancelled while waiting: report what failed, not the wait.
			logger.Error("Erro permanente na requisição, abortando",
				zap.Int("attempt", attempt),
				zap.String("reason", "context done during backoff"),
				zap.Error(err))
			return result, err
		}
		backoff *= 2 // Backoff exponencial
		if backoff > maxBackoff {
			backoff = maxBackoff
		}
	}
	return result, fmt.Errorf("falha após %d tentativas", maxAttempts)
}

const reasonSlowTimeout = "timeout after a long attempt"

// noRetryReason says why err must not be retried, or "" when it may be.
func noRetryReason(ctx context.Context, err error, took time.Duration) string {
	switch {
	case ctx.Err() != nil:
		return "context done"
	case !IsTemporaryError(err):
		return "not temporary"
	case took >= slowTimeoutNoRetry && retryCause(err) == "timeout":
		return reasonSlowTimeout
	}
	return ""
}

// sleepCtx waits d, or returns false as soon as ctx is done.
func sleepCtx(ctx context.Context, d time.Duration) bool {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-t.C:
		return true
	case <-ctx.Done():
		return false
	}
}

// retryCause names a temporary failure: the status code, or "timeout".
func retryCause(err error) string {
	var apiErr *APIError
	if errors.As(err, &apiErr) {
		return strconv.Itoa(apiErr.StatusCode)
	}
	return "timeout"
}

// IsTemporaryError verifica se o erro é temporário e pode ser retryado.
// Agora usa errors.Unwrap para desembrulhar e As para checar APIError com status 429 ou 5xx, além de timeouts.
func IsTemporaryError(err error) bool {
	// Desembrulha o erro se for wrapped
	for err != nil {
		var ne net.Error
		if errors.As(err, &ne) && ne.Timeout() {
			return true
		}
		var apiErr *APIError
		if errors.As(err, &apiErr) {
			// Retry para Rate Limit (429) e Server Errors (5xx)
			return apiErr.StatusCode == 429 || (apiErr.StatusCode >= 500 && apiErr.StatusCode < 600)
		}
		err = errors.Unwrap(err) // Desembrulha para checar inner errors
	}
	return false
}

// pulseRetry reports a retried request on the live dashboard, hung from the
// node that made it: which attempt failed, the wait before the next one and
// what kind of failure it was (the status code, or "timeout"). The error
// text never travels.
func pulseRetry(ctx context.Context, attempt, maxAttempts int, backoff time.Duration, err error) {
	if !pulse.Enabled() {
		return
	}
	class := retryCause(err)
	pulse.Point(pulse.KindPattern, "retry", pulse.ParentFrom(ctx), pulse.StatusError, map[string]string{
		"attempt":    strconv.Itoa(attempt) + "/" + strconv.Itoa(maxAttempts),
		"backoff_ms": strconv.FormatInt(backoff.Milliseconds(), 10),
		"cause":      class,
	})
}
