package ui

import (
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode"

	"github.com/audunru/lazybao/internal/bao"
)

// errorMessage returns the text that the UI shows for err. It never shows the text of err.
func errorMessage(err error, addr string) string {
	var be *bao.Error
	if !errors.As(err, &be) {
		return "The request failed."
	}
	switch be.Kind {
	case bao.Unreachable:
		return fmt.Sprintf("Cannot reach OpenBao at %s. Check BAO_ADDR, then press enter to try again.", addr)
	case bao.Sealed:
		return "OpenBao is sealed. Unseal it, then press enter to try again."
	case bao.Untrusted:
		return fmt.Sprintf("The TLS certificate of OpenBao at %s is not trusted. Check BAO_CACERT.", addr)
	case bao.Denied:
		return "The token is not valid, has expired, or has no permission to look itself up."
	}
	if be.Status == 0 {
		return "The request failed."
	}
	return fmt.Sprintf("OpenBao returned status %d.", be.Status)
}

// formatTTL returns d as "3d 4h", "23h 14m", "14m" or "under 1m".
func formatTTL(d time.Duration) string {
	days := int(d / (24 * time.Hour))
	hours := int(d % (24 * time.Hour) / time.Hour)
	minutes := int(d % time.Hour / time.Minute)
	switch {
	case days > 0:
		return fmt.Sprintf("%dd %dh", days, hours)
	case hours > 0:
		return fmt.Sprintf("%dh %dm", hours, minutes)
	case minutes > 0:
		return fmt.Sprintf("%dm", minutes)
	}
	return "under 1m"
}

// expiry returns the expiry text at now for a token that expires at expiresAt. A zero expiresAt
// is a token with no expiry. Part of a minute counts as a full minute.
func expiry(expiresAt, now time.Time) string {
	if expiresAt.IsZero() {
		return "never expires"
	}
	left := expiresAt.Sub(now)
	if left <= 0 {
		return "expired"
	}
	if rest := left % time.Minute; rest != 0 {
		left += time.Minute - rest
	}
	return "expires in " + formatTTL(left)
}

// clean removes the control characters from s, so that text from the server cannot send escape
// sequences to the terminal.
func clean(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, s)
}

// expiresAt returns when a token with ttl expires. It has no monotonic clock reading: that clock
// stops while the machine sleeps, and the expiry must use the wall clock.
func expiresAt(now time.Time, ttl time.Duration) time.Time { return now.Add(ttl).Round(0) }

// listError returns the text that a tree level shows when its LIST fails. It never shows the text
// of err.
func listError(err error) string {
	var be *bao.Error
	if errors.As(err, &be) {
		switch be.Kind {
		case bao.Denied:
			return "permission denied · press g to open a path"
		case bao.Unreachable, bao.Sealed:
			// enter on a failed level lists it again.
			return kindText(err) + " · press enter to try again"
		}
	}
	return kindText(err)
}

// mountsError returns the text that the tree shows when it has no mounts: err is the error of
// ListMounts, or nil when no KV v2 mount was found.
func mountsError(err error) string {
	const hint = " · start lazybao with --mount <name>"
	if err == nil {
		return "no KV v2 mounts found" + hint
	}
	return "cannot list the mounts (" + kindText(err) + ")" + hint
}

// kindText is a short text for the kind of err.
func kindText(err error) string {
	var be *bao.Error
	if !errors.As(err, &be) {
		return "the request failed"
	}
	switch be.Kind {
	case bao.Denied:
		return "permission denied"
	case bao.Unreachable:
		return "OpenBao is not reachable"
	case bao.Sealed:
		return "OpenBao is sealed"
	}
	if be.Status == 0 {
		return "the request failed"
	}
	return fmt.Sprintf("the request failed (status %d)", be.Status)
}

// readError returns the text that the secret panel shows when its read fails. It never shows the
// text of err.
func readError(err error) string {
	var be *bao.Error
	if errors.As(err, &be) {
		switch {
		case be.Kind == bao.Denied:
			return "permission denied"
		case be.Status == 404:
			return "no secret at this path"
		}
	}
	// No hint to press enter: in the secret view, enter does not read again.
	return kindText(err)
}

// historyError returns the text that the version history shows when its list cannot be read. It
// never shows the text of err.
func historyError(err error) string {
	var be *bao.Error
	if errors.As(err, &be) {
		switch {
		case be.Kind == bao.Denied:
			return "permission denied: this token cannot read the version list"
		case be.Status == 404:
			return "no version list at this path"
		}
	}
	return "cannot read the versions: " + kindText(err)
}

// versionError returns the text that the version history shows when the read of version n fails.
// It never shows the text of err.
func versionError(err error, n int) string {
	var be *bao.Error
	if errors.As(err, &be) && be.Kind == bao.Denied {
		return fmt.Sprintf("permission denied: this token cannot read version %d", n)
	}
	return fmt.Sprintf("cannot read version %d: %s", n, kindText(err))
}

// deniedSaveText is the text of a save that got Denied. It is about the token of that save, so a
// new login clears it.
const deniedSaveText = "permission denied: this token cannot write here"

// oldTokenSaveText is the text of a save of the old token that got Denied after a new login. The
// new token was checked at the login, so the save can work with it.
const oldTokenSaveText = "the old token could not save; press s to save with the new token" //nolint:gosec // G101: a message, not a credential.

// saveError returns the text that the secret panel shows when a save fails. version is the
// version that the user read: 0 for a new path. It never shows the text of err.
func saveError(err error, version int) string {
	var be *bao.Error
	if errors.As(err, &be) {
		switch {
		case be.Kind == bao.Conflict && version == 0:
			// cas 0: somebody made a secret at the new path.
			return "a secret was made at this path after you started. Your staged changes are kept: " +
				"copy what you need, then press esc to discard."
		case be.Kind == bao.Conflict:
			return fmt.Sprintf("the secret changed after you read version %d. Your staged changes are kept: "+
				"copy what you need, then press esc to discard and reload.", version)
		case be.Kind == bao.Denied:
			return deniedSaveText
		}
	}
	return "cannot save: " + kindText(err)
}

// versionOpError returns the text that the help line shows when op on version n fails. It never
// shows the text of err.
func versionOpError(err error, op verOp, n int) string {
	var be *bao.Error
	if errors.As(err, &be) && be.Kind == bao.Denied {
		return fmt.Sprintf("permission denied: this token cannot %s version %d", op.verb(), n)
	}
	return fmt.Sprintf("cannot %s version %d: %s", op.verb(), n, kindText(err))
}

// deletePathError returns the text that the help line shows when the delete of the secret full
// fails. It never shows the text of err.
func deletePathError(err error, full string) string {
	var be *bao.Error
	if errors.As(err, &be) && be.Kind == bao.Denied {
		return "permission denied: this token cannot delete " + full
	}
	return "cannot delete " + full + ": " + kindText(err)
}
