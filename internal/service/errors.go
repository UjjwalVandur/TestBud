package service

import (
	"errors"
	"fmt"
)

// ErrorKind classifies errors that are safe to show to API clients. Any error
// without a Kind is treated as internal: clients see a generic message and
// the details are only logged.
type ErrorKind int

const (
	KindInternal  ErrorKind = iota
	KindInvalid             // client sent bad input (400)
	KindNotFound            // resource missing OR not owned by caller (404)
	KindForbidden           // action not allowed for this caller/target (403)
	KindConflict            // state conflict, e.g. run already in progress (409)
	KindQuota               // plan/usage limit reached (429)
)

// Error is a client-safe error. Message is shown to the client verbatim and
// Code is a stable machine-readable identifier for the frontend/CLI.
type Error struct {
	Kind    ErrorKind
	Code    string
	Message string
	Err     error // optional wrapped cause (logged, never shown)
}

func (e *Error) Error() string {
	if e.Err != nil {
		return e.Message + ": " + e.Err.Error()
	}
	return e.Message
}

func (e *Error) Unwrap() error { return e.Err }

// Is lets errors.Is(err, ErrNotFound) match any *Error of the same kind and code.
func (e *Error) Is(target error) bool {
	t, ok := target.(*Error)
	if !ok {
		return false
	}
	return e.Kind == t.Kind && (t.Code == "" || e.Code == t.Code)
}

// ErrNotFound matches every not-found error (use errors.Is).
var ErrNotFound = &Error{Kind: KindNotFound}

// ErrSchemaNotFound is kept for existing callers; it matches schema not-found errors.
var ErrSchemaNotFound = &Error{Kind: KindNotFound, Code: "schema_not_found", Message: "schema not found"}

func Invalid(format string, args ...any) error {
	return &Error{Kind: KindInvalid, Code: "invalid_request", Message: fmt.Sprintf(format, args...)}
}

func InvalidWithCause(msg string, cause error) error {
	return &Error{Kind: KindInvalid, Code: "invalid_request", Message: msg + ": " + cause.Error(), Err: cause}
}

func NotFound(what string) error {
	return &Error{Kind: KindNotFound, Code: what + "_not_found", Message: what + " not found"}
}

func Forbidden(code, msg string) error {
	return &Error{Kind: KindForbidden, Code: code, Message: msg}
}

func Conflict(code, msg string) error {
	return &Error{Kind: KindConflict, Code: code, Message: msg}
}

func QuotaExceeded(code, msg string) error {
	return &Error{Kind: KindQuota, Code: code, Message: msg}
}

// AsError returns the client-safe *Error in err's chain, or nil if err is internal.
func AsError(err error) *Error {
	var e *Error
	if errors.As(err, &e) {
		return e
	}
	return nil
}
