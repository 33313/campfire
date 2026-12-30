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
	CodeTooLarge        Code = "too_large"
	CodeInternal        Code = "internal"
)

type Error struct {
	Code    Code   `json:"code"`
	Message string `json:"message"`
	Field   string `json:"field,omitempty"`
	Span    []int  `json:"span,omitempty"`

	cause error
	ref   string
}

func (e *Error) Error() string { return string(e.Code) + ": " + e.Message }

func (e *Error) Unwrap() error { return e.cause }

func TooLarge(limit int64) *Error {
	return errf(CodeTooLarge, "the request is over the %s limit", size(limit))
}

func fileTooLarge(field, what string, limit int64) *Error {
	return &Error{Code: CodeTooLarge, Field: field, Message: fmt.Sprintf("%s is at most %s", what, size(limit))}
}

var takenMessages = map[string]string{
	"users.username_folded":                                        "that username is already taken",
	"users.email_folded":                                           "another account already uses that email address",
	"sessions.token_hash":                                          "signing in failed; try again",
	"agent_tokens.token_hash":                                      "the agent token was not created; try again",
	"one_time_links.token_hash":                                    "the link was not created; try again",
	"teams.short_code_folded":                                      "another team already uses that short code",
	"teams.name_folded":                                            "another team already has that name",
	"work_states.team_id, work_states.role":                        "another work state in this team already has that role",
	"work_states.team_id, work_states.name_folded":                 "this team already has a work state with that name",
	"items.origin_team_id, items.number":                           "another item just took that number; try again",
	"items.state_id, items.rank":                                   "another item just took that place; try again",
	"labels.name_folded":                                           "there is already a label with that name",
	"relations.from_item_id, relations.to_item_id, relations.kind": "these items are already related that way",
	"icon_sets.prefix":                                             "another icon set already uses that prefix",
	"media.item_id, media.filename":                                "this item already has a file with that name",
	"media.owner, media.filename":                                  "this item already has a file with that name",
	"media.item_id, media.uploader_id, media.request_key":          "that file is already being uploaded",
	"pull_requests.remote":                                         "that pull request is already recorded",
	"manual_pull_requests.item_id, manual_pull_requests.url":       "this item already links to that pull request",
	"saved_views.team_id, saved_views.name_folded":                 "this team already has a view with that name",
}

func taken(index string) *Error {
	message, ok := takenMessages[index]
	if !ok {
		message = "that already exists"
	}
	return &Error{Code: CodeConflict, Message: message}
}

func errf(code Code, format string, args ...any) *Error {
	return &Error{Code: code, Message: fmt.Sprintf(format, args...)}
}

func invalidField(field, format string, args ...any) *Error {
	return &Error{Code: CodeInvalid, Message: fmt.Sprintf(format, args...), Field: field}
}

var (
	errSignedOut = &Error{Code: CodeUnauthenticated, Message: "sign in first"}
	errForbidden = &Error{Code: CodeForbidden, Message: "you don't have permission to do that"}
	errNotFound  = &Error{Code: CodeNotFound, Message: "not found"}
)

func notReserved(field, name string) error {
	if csql.IsReserved(name) {
		return invalidField(field, "%q means something in a filter; choose another name", strings.ToLower(strings.TrimSpace(name)))
	}
	return nil
}
