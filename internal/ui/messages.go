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
		return fmt.Sprintf("Cannot reach OpenBao at %s.", addr)
	case bao.Sealed:
		return "OpenBao is sealed."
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
