package core

import (
	"errors"
	"net/http"
)

// ErrCode identifies a structured Stile error category.
type ErrCode string

const (
	ErrNotFound     ErrCode = "not_found"
	ErrInvalid      ErrCode = "invalid"
	ErrForbidden    ErrCode = "forbidden"
	ErrConflict     ErrCode = "conflict"
	ErrPrecondition ErrCode = "precondition"
	ErrLocked       ErrCode = "locked"
	ErrUnavailable  ErrCode = "unavailable"
	ErrUnauthorized ErrCode = "unauthorized"
	ErrInternal     ErrCode = "internal"
)

var (
	// ErrNotWritten indicates that Append wrote nothing to the event log.
	ErrNotWritten = errors.New("events were not written")
	// ErrDurabilityUnknown indicates that Append fsync or rollback failed and durability is uncertain.
	ErrDurabilityUnknown = errors.New("events may or may not be on disk")
	// ErrHarnessNoInit indicates that a headless harness exited before emitting its init event.
	ErrHarnessNoInit = errors.New("harness ended before its init event")
)

// HTTPStatus returns the HTTP status code corresponding to c.
func (c ErrCode) HTTPStatus() int {
	switch c {
	case ErrNotFound:
		return http.StatusNotFound
	case ErrInvalid:
		return http.StatusBadRequest
	case ErrForbidden:
		return http.StatusForbidden
	case ErrConflict:
		return http.StatusConflict
	case ErrPrecondition:
		return http.StatusPreconditionFailed
	case ErrLocked:
		return http.StatusLocked
	case ErrUnavailable:
		return http.StatusServiceUnavailable
	case ErrUnauthorized:
		return http.StatusUnauthorized
	case ErrInternal:
		return http.StatusInternalServerError
	default:
		return http.StatusInternalServerError
	}
}

// Error is Stile's structured error carrying an ErrCode and actionable Hint.
type Error struct {
	Code ErrCode
	Msg  string
	Hint string
	Err  error
}

// Error returns the error message without the hint.
func (e *Error) Error() string {
	if e == nil {
		return ""
	}
	if e.Err != nil {
		if e.Msg == "" {
			return e.Err.Error()
		}
		return e.Msg + ": " + e.Err.Error()
	}
	return e.Msg
}

// Unwrap returns the wrapped error.
func (e *Error) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.Err
}

// E constructs a *Error with the given code, message, and hint.
func E(code ErrCode, msg, hint string) *Error {
	return &Error{Code: code, Msg: msg, Hint: hint}
}

// Wrap wraps err with the given code and message, preserving any inner hint.
func Wrap(err error, code ErrCode, msg string) *Error {
	if err == nil {
		return nil
	}
	return &Error{
		Code: code,
		Msg:  msg,
		Hint: HintOf(err),
		Err:  err,
	}
}

// CodeOf returns the ErrCode of the outermost *Error in err, or ErrInternal for non-core errors,
// or "" when err is nil.
func CodeOf(err error) ErrCode {
	if err == nil {
		return ""
	}
	var ce *Error
	if errors.As(err, &ce) {
		return ce.Code
	}
	return ErrInternal
}

// HintOf returns the Hint from the outermost *Error with a non-empty hint, or "".
func HintOf(err error) string {
	for err != nil {
		var ce *Error
		if !errors.As(err, &ce) {
			return ""
		}
		if ce.Hint != "" {
			return ce.Hint
		}
		err = ce.Err
	}
	return ""
}
