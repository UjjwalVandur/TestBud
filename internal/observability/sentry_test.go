package observability

import (
	"context"
	"log/slog"
	"testing"
	"time"

	"github.com/getsentry/sentry-go"
)

func TestScrubEventRemovesCredentials(t *testing.T) {
	event := &sentry.Event{Request: &sentry.Request{
		Headers: map[string]string{
			"Authorization": "Bearer secret",
			"X-Api-Key":     "tb_secret",
			"Cookie":        "session=1",
			"Content-Type":  "application/json",
		},
		Cookies: "session=1",
		Data:    `{"password":"x"}`,
	}}
	scrubEvent(event)
	for _, h := range []string{"Authorization", "X-Api-Key", "Cookie"} {
		if event.Request.Headers[h] != "[Filtered]" {
			t.Errorf("header %s = %q, want [Filtered]", h, event.Request.Headers[h])
		}
	}
	if event.Request.Headers["Content-Type"] != "application/json" {
		t.Error("non-credential headers must be kept")
	}
	if event.Request.Cookies != "" || event.Request.Data != "" {
		t.Error("cookies and request bodies must be dropped")
	}
	scrubEvent(&sentry.Event{}) // no request: must not panic
}

type recordingHandler struct {
	slog.Handler
	messages []string
}

func (r *recordingHandler) Enabled(context.Context, slog.Level) bool { return true }
func (r *recordingHandler) Handle(_ context.Context, rec slog.Record) error {
	r.messages = append(r.messages, rec.Message)
	return nil
}

func TestSkipAccessLogsForwardsOnlyServerErrors(t *testing.T) {
	rec := &recordingHandler{}
	logger := slog.New(&skipAccessLogs{Handler: rec})

	logger.Info(AccessLogMessage, "status", 200)
	logger.Info(AccessLogMessage, "status", 404)
	logger.Info(AccessLogMessage, "status", 503)
	logger.Info("migration applied")
	logger.Error("request failed")

	want := []string{AccessLogMessage, "migration applied", "request failed"}
	if len(rec.messages) != len(want) {
		t.Fatalf("forwarded %v, want %v", rec.messages, want)
	}
	for i := range want {
		if rec.messages[i] != want[i] {
			t.Fatalf("forwarded %v, want %v", rec.messages, want)
		}
	}
}

func TestDisabledSentryIsANoOp(t *testing.T) {
	flush, err := Init(Config{})
	if err != nil {
		t.Fatal(err)
	}
	flush(time.Millisecond)
	if h, ok := NewLogger(Config{}).Handler().(*contextAttrs); !ok || h.Handler == nil {
		t.Fatal("without a DSN the logger must be the plain JSON handler (plus request IDs)")
	}
}

func TestRequestIDIsAddedToLogRecords(t *testing.T) {
	rec := &attrRecorder{}
	logger := slog.New(&contextAttrs{Handler: rec})

	logger.InfoContext(WithRequestID(context.Background(), "req-123"), "hello")
	logger.Info("no context")

	if got := rec.attrs[0]["request_id"]; got != "req-123" {
		t.Fatalf("request_id = %q, want req-123", got)
	}
	if _, ok := rec.attrs[1]["request_id"]; ok {
		t.Fatal("records without a request context must not get request_id")
	}
}

type attrRecorder struct {
	slog.Handler
	attrs []map[string]string
}

func (r *attrRecorder) Enabled(context.Context, slog.Level) bool { return true }
func (r *attrRecorder) Handle(_ context.Context, rec slog.Record) error {
	m := map[string]string{}
	rec.Attrs(func(a slog.Attr) bool { m[a.Key] = a.Value.String(); return true })
	r.attrs = append(r.attrs, m)
	return nil
}
