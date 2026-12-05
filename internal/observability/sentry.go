// Package observability wires error monitoring, tracing and log forwarding
// (Sentry). Everything is optional: without SENTRY_DSN nothing is sent and the
// app behaves exactly as before.
package observability

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"strings"
	"time"

	"github.com/getsentry/sentry-go"
	sentryslog "github.com/getsentry/sentry-go/slog"
)

// Config controls Sentry. Zero value = disabled.
type Config struct {
	DSN              string
	Environment      string
	Release          string
	TracesSampleRate float64
}

// Enabled reports whether events will be sent.
func (c Config) Enabled() bool { return c.DSN != "" }

// credentialHeaders never leave the process, even if SDK defaults change.
var credentialHeaders = map[string]bool{
	"authorization":       true,
	"proxy-authorization": true,
	"x-api-key":           true,
	"cookie":              true,
	"set-cookie":          true,
}

// Init initialises the Sentry SDK. It returns a flush function to call on
// shutdown (a no-op when Sentry is disabled).
func Init(cfg Config) (flush func(time.Duration), err error) {
	if !cfg.Enabled() {
		return func(time.Duration) {}, nil
	}
	err = sentry.Init(sentry.ClientOptions{
		Dsn:              cfg.DSN,
		Environment:      cfg.Environment,
		Release:          cfg.Release,
		EnableTracing:    true,
		TracesSampleRate: cfg.TracesSampleRate,
		// Don't attach user info (IP addresses etc.); credentials are
		// additionally scrubbed below.
		DataCollection: &sentry.DataCollection{UserInfo: sentry.Set(false)},
		BeforeSend: func(event *sentry.Event, _ *sentry.EventHint) *sentry.Event {
			scrubEvent(event)
			return event
		},
		BeforeSendTransaction: func(event *sentry.Event, _ *sentry.EventHint) *sentry.Event {
			scrubEvent(event)
			return event
		},
	})
	if err != nil {
		return func(time.Duration) {}, fmt.Errorf("sentry init: %w", err)
	}
	return func(d time.Duration) { sentry.Flush(d) }, nil
}

func scrubEvent(event *sentry.Event) {
	if event == nil || event.Request == nil {
		return
	}
	for k := range event.Request.Headers {
		if credentialHeaders[strings.ToLower(k)] {
			event.Request.Headers[k] = "[Filtered]"
		}
	}
	event.Request.Cookies = ""
	event.Request.Data = ""
}

// NewLogger builds the application logger: JSON to stdout always (records
// made with a request context carry request_id), plus —
// when Sentry is enabled — Info and above forwarded to Sentry Logs. Routine
// per-request access logs are not forwarded (tracing covers requests) unless
// they record a server error.
func NewLogger(cfg Config) *slog.Logger {
	stdout := slog.NewJSONHandler(os.Stdout, nil)
	if !cfg.Enabled() {
		return slog.New(&contextAttrs{Handler: stdout})
	}
	toSentry := sentryslog.Option{
		LogLevel: []slog.Level{slog.LevelInfo, slog.LevelWarn, slog.LevelError},
	}.NewSentryHandler(context.Background())
	return slog.New(&contextAttrs{Handler: slog.NewMultiHandler(stdout, &skipAccessLogs{Handler: toSentry})})
}

// AccessLogMessage is the message of the per-request log line (see api.requestLogger).
const AccessLogMessage = "request completed"

// skipAccessLogs drops successful access-log records before they reach Sentry.
type skipAccessLogs struct{ slog.Handler }

func (h *skipAccessLogs) Handle(ctx context.Context, r slog.Record) error {
	if r.Message == AccessLogMessage {
		serverError := false
		r.Attrs(func(a slog.Attr) bool {
			if a.Key == "status" && a.Value.Kind() == slog.KindInt64 && a.Value.Int64() >= 500 {
				serverError = true
				return false
			}
			return true
		})
		if !serverError {
			return nil
		}
	}
	return h.Handler.Handle(ctx, r)
}

func (h *skipAccessLogs) WithAttrs(attrs []slog.Attr) slog.Handler {
	return &skipAccessLogs{Handler: h.Handler.WithAttrs(attrs)}
}

func (h *skipAccessLogs) WithGroup(name string) slog.Handler {
	return &skipAccessLogs{Handler: h.Handler.WithGroup(name)}
}
