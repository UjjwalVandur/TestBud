package observability

import (
	"context"
	"log/slog"
)

type requestIDKey struct{}

// WithRequestID returns a context carrying the request ID; log records made
// with it (slog.*Context) get a request_id attribute.
func WithRequestID(ctx context.Context, id string) context.Context {
	return context.WithValue(ctx, requestIDKey{}, id)
}

// RequestID returns the request ID stored in ctx, or "".
func RequestID(ctx context.Context) string {
	id, _ := ctx.Value(requestIDKey{}).(string)
	return id
}

// contextAttrs adds request-scoped attributes (the request ID) to every record.
type contextAttrs struct{ slog.Handler }

func (h *contextAttrs) Handle(ctx context.Context, r slog.Record) error {
	if id := RequestID(ctx); id != "" {
		r.AddAttrs(slog.String("request_id", id))
	}
	return h.Handler.Handle(ctx, r)
}

func (h *contextAttrs) WithAttrs(attrs []slog.Attr) slog.Handler {
	return &contextAttrs{Handler: h.Handler.WithAttrs(attrs)}
}

func (h *contextAttrs) WithGroup(name string) slog.Handler {
	return &contextAttrs{Handler: h.Handler.WithGroup(name)}
}
