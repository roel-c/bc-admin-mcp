package bigcommerce

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
)

// UncertainWriteError means a write was sent but BigCommerce didn't confirm the
// outcome (timeout, dropped connection or 5xx). The write may have been
// applied, so the client doesn't send it again.
type UncertainWriteError struct {
	Method string
	Err    error
}

func (e *UncertainWriteError) Error() string {
	return fmt.Sprintf(
		"%v. This %s was not retried because it may already have been applied: "+
			"read the resource to check before sending it again",
		e.Err, e.Method,
	)
}

func (e *UncertainWriteError) Unwrap() error { return e.Err }

type replaySafeKey struct{}

// withReplaySafe overrides whether requests made with ctx may be sent again
// after an unconfirmed outcome. Use true for a POST that only reads, and false
// for a PUT whose repetition would add something.
func withReplaySafe(ctx context.Context, safe bool) context.Context {
	return context.WithValue(ctx, replaySafeKey{}, safe)
}

// replaySafe reports whether repeating the request leaves the same end state.
// By HTTP semantics that holds for everything except POST and PATCH.
func replaySafe(ctx context.Context, method string) bool {
	if safe, ok := ctx.Value(replaySafeKey{}).(bool); ok {
		return safe
	}
	return method != http.MethodPost && method != http.MethodPatch
}

// neverSent reports whether a transport error happened before a connection
// existed, so the server can't have seen the request.
func neverSent(err error) bool {
	var opErr *net.OpError
	return errors.As(err, &opErr) && opErr.Op == "dial"
}
