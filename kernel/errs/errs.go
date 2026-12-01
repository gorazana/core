package errs

import (
	"context"
	"errors"
	"time"
)

// Kind classifies a failure independently of its delivery channel.
type Kind uint8

const (
	Internal Kind = iota // An unknown failure or a bug; details stay private.
	Invalid              // Input failed validation.
	Unauthenticated
	Forbidden
	NotFound
	Conflict
	RateLimited
	Unavailable
	Timeout
	Unsupported
)

// Field describes a validation failure at an input path.
type Field struct {
	Path    string
	Code    string
	Message string // A translation key safe to show to the caller.
}

// Error carries a stable code, a safe message, and optional validation or retry
// metadata. A wrapped cause is available through Unwrap and is never included in
// Error's text. Callers must keep Message, Params, and Fields safe for display.
type Error struct {
	Kind    Kind
	Code    string
	Message string
	Params  map[string]string
	Fields  []Field
	After   time.Duration
	cause   error
}

// New constructs an error with a stable code and a safe translation key.
func New(kind Kind, code, message string) *Error {
	return &Error{Kind: kind, Code: code, Message: message}
}

// Wrap classifies err without copying its private text into a public message.
// The returned error retains err as its cause. Nil stays nil.
func Wrap(err error, kind Kind, code string) *Error {
	if err == nil {
		return nil
	}
	return &Error{Kind: kind, Code: code, cause: err}
}

// With appends a copy of fields and returns e for chaining.
func (e *Error) With(fields ...Field) *Error {
	if e != nil {
		e.Fields = append(e.Fields, fields...)
	}
	return e
}

// Error returns only the safe code and message, never the cause's text.
func (e *Error) Error() string {
	if e == nil {
		return ""
	}
	if e.Code == "" {
		if e.Message == "" {
			return "operation failed"
		}
		return e.Message
	}
	if e.Message == "" {
		return e.Code
	}
	return e.Code + ": " + e.Message
}

// Unwrap exposes the cause for errors.Is, errors.As, and private diagnostics.
func (e *Error) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.cause
}

// From returns the first non-nil typed error found through wrapping or custom As
// methods, preserving its metadata.
// Nil stays nil. Unclassified cancellation and deadline errors become Timeout;
// other errors become Internal. Conversion never exposes the original text.
func From(err error) *Error {
	if err == nil {
		return nil
	}
	if typed, ok := err.(*Error); ok {
		return typed
	}
	if typed := findTyped(err); typed != nil {
		return typed
	}
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return Wrap(err, Timeout, "")
	}
	return Wrap(err, Internal, "")
}

func findTyped(err error) *Error {
	for err != nil {
		if typed, ok := err.(*Error); ok {
			if typed != nil {
				return typed
			}
		} else if custom, ok := err.(interface{ As(any) bool }); ok {
			var typed *Error
			if custom.As(&typed) && typed != nil {
				return typed
			}
		}
		switch wrapped := err.(type) {
		case interface{ Unwrap() []error }:
			for _, cause := range wrapped.Unwrap() {
				if typed := findTyped(cause); typed != nil {
					return typed
				}
			}
			return nil
		case interface{ Unwrap() error }:
			err = wrapped.Unwrap()
		default:
			return nil
		}
	}
	return nil
}

// KindOf returns err's classification, or Internal when err is nil.
func KindOf(err error) Kind {
	if e := From(err); e != nil {
		return e.Kind
	}
	return Internal
}

// CodeOf returns err's stable code, or an empty string when no code is present.
func CodeOf(err error) string {
	if e := From(err); e != nil {
		return e.Code
	}
	return ""
}

// Is reports whether any typed error in err's unwrap tree has code.
// It searches every cause of errors.Join and does not compare error text.
func Is(err error, code string) bool {
	for err != nil {
		if typed, ok := err.(*Error); ok && typed != nil && typed.Code == code {
			return true
		}
		switch wrapped := err.(type) {
		case interface{ Unwrap() []error }:
			for _, cause := range wrapped.Unwrap() {
				if Is(cause, code) {
					return true
				}
			}
			return false
		case interface{ Unwrap() error }:
			err = wrapped.Unwrap()
		default:
			return false
		}
	}
	return false
}

// HTTPStatus maps a failure kind to its HTTP response status.
// Unknown kinds use the Internal status.
func (k Kind) HTTPStatus() int {
	switch k {
	case Invalid:
		return 422
	case Unauthenticated:
		return 401
	case Forbidden:
		return 403
	case NotFound:
		return 404
	case Conflict:
		return 409
	case RateLimited:
		return 429
	case Unavailable:
		return 503
	case Timeout:
		return 504
	case Unsupported:
		return 501
	default:
		return 500
	}
}

// Retryable reports whether the failure kind permits retrying later.
func (k Kind) Retryable() bool {
	return k == Unavailable || k == Timeout || k == RateLimited
}

// ExitCode maps a failure kind to a command exit code.
// Unknown kinds use the Internal exit code.
func (k Kind) ExitCode() int {
	switch k {
	case Invalid:
		return 2
	case Unauthenticated, Forbidden:
		return 3
	case NotFound:
		return 4
	case Conflict:
		return 5
	case RateLimited:
		return 6
	case Unavailable, Timeout:
		return 7
	case Unsupported:
		return 8
	default:
		return 1
	}
}
