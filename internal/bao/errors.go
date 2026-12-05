package bao

import (
	"context"
	"errors"
	"fmt"
	"net/http"

	"github.com/openbao/openbao/api/v2"
)

// ErrSettings is the error of FromEnv and New when the connection settings (address, CA file,
// TLS options) are not valid. The client's own error is dropped: its text is not ours to check.
var ErrSettings = errors.New("the connection settings are not valid")

// Kind is the kind of a failed request.
type Kind int

// The kinds of a failed request.
const (
	Other       Kind = iota // any other failure
	Unreachable             // no HTTP response
	Sealed                  // OpenBao is sealed
	Denied                  // 401 or 403: the token is not valid, has expired or has no permission
)

func (k Kind) String() string {
	switch k {
	case Unreachable:
		return "OpenBao is not reachable"
	case Sealed:
		return "OpenBao is sealed"
	case Denied:
		return "permission denied"
	default:
		return "the request failed"
	}
}

// Error is the only error type that internal/bao returns for a request. It holds no client
// error, so its text and anything that unwraps it can never hold a request or response body, a
// value or the token.
type Error struct {
	Kind   Kind
	Op     string // what lazybao tried to do, e.g. "look up the token"
	Status int    // HTTP status; 0 when there was no response
}

func (e *Error) Error() string {
	if e.Status == 0 {
		return fmt.Sprintf("%s: %s", e.Op, e.Kind)
	}
	return fmt.Sprintf("%s: %s (status %d)", e.Op, e.Kind, e.Status)
}

// classify turns a client error into an *Error. It reads only the status code of the client
// error, never its messages: they can hold the response body.
func classify(ctx context.Context, c *api.Client, op string, err error) error {
	var re *api.ResponseError
	if !errors.As(err, &re) {
		return &Error{Kind: Unreachable, Op: op}
	}
	switch re.StatusCode {
	case http.StatusUnauthorized, http.StatusForbidden:
		return &Error{Kind: Denied, Op: op, Status: re.StatusCode}
	case http.StatusServiceUnavailable:
		if s, serr := c.Sys().SealStatusWithContext(ctx); serr == nil && s.Sealed {
			return &Error{Kind: Sealed, Op: op, Status: re.StatusCode}
		}
	}
	return &Error{Kind: Other, Op: op, Status: re.StatusCode}
}
