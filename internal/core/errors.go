package core

import (
	"fmt"
	"strings"

	"github.com/33313/campfire/internal/csql"
)

type Code string

const (
	CodeInvalid         Code = "invalid"
	CodeUnauthenticated Code = "unauthenticated"
	CodeForbidden       Code = "forbidden"
	CodeNotFound        Code = "not_found"
	CodeConflict        Code = "conflict"
	CodeRateLimited     Code = "rate_limited"
	CodeTooFarBehind    Code = "too_far_behind"
)

type Error struct {
	Code    Code   `json:"code"`
	Message string `json:"message"`
	Field   string `json:"field,omitempty"`
	Span    []int  `json:"span,omitempty"`
}

func (e *Error) Error() string { return string(e.Code) + ": " + e.Message }

func errf(code Code, format string, args ...any) *Error {
	return &Error{Code: code, Message: fmt.Sprintf(format, args...)}
}

func invalidField(field, format string, args ...any) *Error {
	return &Error{Code: CodeInvalid, Message: fmt.Sprintf(format, args...), Field: field}
}

var (
	errForbidden = &Error{Code: CodeForbidden, Message: "you don't have permission to do that"}
	errNotFound  = &Error{Code: CodeNotFound, Message: "not found"}
)

func notReserved(field, name string) error {
	if csql.IsReserved(name) {
		return invalidField(field, "%q means something in a filter; choose another name", strings.ToLower(strings.TrimSpace(name)))
	}
	return nil
}
