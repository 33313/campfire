package core

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log"
	"net/http"
	"runtime/debug"
	"time"

	"github.com/33313/campfire/internal/store"
)

func Internal(message string, cause error) *Error {
	return &Error{Code: CodeInternal, Message: message, cause: cause}
}

func Unexpected(ref, message string, cause error) *Error {
	e := Internal(message+" Contact an instance administrator with reference "+ref+".", cause)
	e.ref = ref
	return e
}

func Report(ctx context.Context, where string, a Actor, err error) *Error {
	var e *Error
	if !errors.As(err, &e) && !errors.As(mapErr(err), &e) {
		e = Unexpected(fmt.Sprintf("E-%d", time.Now().UnixMicro()), "Something went wrong.", err)
	}
	if e.Code != CodeInternal || GaveUp(ctx, err) {
		return e
	}
	if a.UserID != 0 {
		where += fmt.Sprintf(", user %d", a.UserID)
	}
	if e.ref != "" {
		where += ", reference " + e.ref
	}
	cause := e.cause
	if cause == nil {
		cause = e
	}
	log.Printf("error: %s: %v", where, cause)
	return e
}

func GaveUp(ctx context.Context, err error) bool {
	return ctx.Err() != nil && (errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) ||
		errors.Is(err, sql.ErrTxDone) || store.IsInterrupted(err))
}

func Panicked(p any) error {
	if p == http.ErrAbortHandler {
		panic(p)
	}
	return fmt.Errorf("panic: %v\n%s", p, debug.Stack())
}

func ReportPanic(ctx context.Context, where string, a *Actor) {
	if p := recover(); p != nil {
		Report(ctx, where, *a, Panicked(p))
		panic(http.ErrAbortHandler)
	}
}
