package handlers

import (
	"errors"
	"log/slog"
	"net/http"

	sentrygin "github.com/getsentry/sentry-go/gin"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/UjjwalVandur/TestBud/internal/api/middleware"
	"github.com/UjjwalVandur/TestBud/internal/service"
)

// errNotConfigured is an internal error for handlers built without a service.
var errNotConfigured = errors.New("handler service is not configured")

// errorBody is the JSON shape of every error response.
//
//	{"error": "human readable message", "code": "machine_readable_code"}
type errorBody struct {
	Error string `json:"error"`
	Code  string `json:"code"`
	// RequestID is set on internal errors so users can quote it in bug reports.
	RequestID string `json:"request_id,omitempty"`
}

// respondError writes a client-safe error response. Errors classified by the
// service layer are returned with their message; anything else is logged and
// reported as a generic internal error so implementation details never leak.
func respondError(c *gin.Context, err error) {
	if e := service.AsError(err); e != nil {
		c.AbortWithStatusJSON(statusForKind(e.Kind), errorBody{Error: e.Message, Code: e.Code})
		return
	}
	slog.Default().ErrorContext(c.Request.Context(), "request failed",
		"method", c.Request.Method,
		"path", c.FullPath(),
		"error", err,
	)
	// Report unexpected errors to Sentry Issues (no-op when Sentry is off).
	if hub := sentrygin.GetHubFromContext(c); hub != nil {
		hub.CaptureException(err)
	}
	c.AbortWithStatusJSON(http.StatusInternalServerError, errorBody{Error: "internal server error", Code: "internal_error", RequestID: c.GetString(middleware.RequestIDKey)})
}

func respondBadRequest(c *gin.Context, msg string) {
	c.AbortWithStatusJSON(http.StatusBadRequest, errorBody{Error: msg, Code: "invalid_request"})
}

func statusForKind(kind service.ErrorKind) int {
	switch kind {
	case service.KindInvalid:
		return http.StatusBadRequest
	case service.KindNotFound:
		return http.StatusNotFound
	case service.KindForbidden:
		return http.StatusForbidden
	case service.KindConflict:
		return http.StatusConflict
	case service.KindQuota:
		return http.StatusTooManyRequests
	default:
		return http.StatusInternalServerError
	}
}

// requireUser returns the authenticated user ID or writes a 401 and returns false.
func requireUser(c *gin.Context) (uuid.UUID, bool) {
	id := middleware.AuthenticatedUserID(c.Request.Context())
	if id == uuid.Nil {
		c.AbortWithStatusJSON(http.StatusUnauthorized, errorBody{Error: "authentication required", Code: "unauthenticated"})
		return uuid.Nil, false
	}
	return id, true
}

// uuidParam parses a UUID path parameter or writes a 400 and returns false.
func uuidParam(c *gin.Context, name string) (uuid.UUID, bool) {
	id, err := uuid.Parse(c.Param(name))
	if err != nil {
		respondBadRequest(c, name+" must be a valid UUID")
		return uuid.Nil, false
	}
	return id, true
}
