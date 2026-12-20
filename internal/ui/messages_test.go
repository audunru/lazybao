package ui

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/audunru/lazybao/internal/bao"
)

func TestErrorMessage(t *testing.T) {
	const addr = "http://bao.test:8200"
	cases := []struct {
		err  error
		want string
	}{
		{&bao.Error{Kind: bao.Unreachable}, "Cannot reach OpenBao at http://bao.test:8200. Check BAO_ADDR, then press enter to try again."},
		{&bao.Error{Kind: bao.Sealed, Status: 503}, "OpenBao is sealed. Unseal it, then press enter to try again."},
		{&bao.Error{Kind: bao.Untrusted}, "The TLS certificate of OpenBao at http://bao.test:8200 is not trusted. Check BAO_CACERT."},
		{&bao.Error{Kind: bao.Denied, Status: 403}, "The token is not valid, has expired, or has no permission to look itself up."},
		{&bao.Error{Kind: bao.Other, Status: 500}, "OpenBao returned status 500."},
		{errors.New("SECRET-VALUE-123"), "The request failed."},
	}
	for _, c := range cases {
		if got := errorMessage(c.err, addr); got != c.want {
			t.Errorf("errorMessage(%v) = %q; want %q", c.err, got, c.want)
		}
	}
}

func TestFormatTTL(t *testing.T) {
	cases := []struct {
		d    time.Duration
		want string
	}{
		{3*24*time.Hour + 4*time.Hour, "3d 4h"},
		{23*time.Hour + 14*time.Minute, "23h 14m"},
		{14 * time.Minute, "14m"},
		{30 * time.Second, "under 1m"},
	}
	for _, c := range cases {
		if got := formatTTL(c.d); got != c.want {
			t.Errorf("formatTTL(%v) = %q; want %q", c.d, got, c.want)
		}
	}
}

func TestExpiry(t *testing.T) {
	now := time.Date(2026, 12, 5, 20, 0, 0, 0, time.UTC)
	cases := []struct {
		name      string
		expiresAt time.Time
		want      string
	}{
		{"no expiry", time.Time{}, "never expires"},
		{"in an hour", now.Add(time.Hour), "expires in 1h 0m"},
		{"part of a minute counts as a minute", now.Add(time.Hour - time.Millisecond), "expires in 1h 0m"},
		{"at the time", now, "expired"},
		{"after the time", now.Add(-time.Minute), "expired"},
	}
	for _, c := range cases {
		if got := expiry(c.expiresAt, now); got != c.want {
			t.Errorf("%s: expiry = %q; want %q", c.name, got, c.want)
		}
	}
}

func TestClean(t *testing.T) {
	if got := clean("a\x1b]52;c;ZZ\x07b\nc\u009bd"); got != "a]52;c;ZZbcd" {
		t.Errorf("clean = %q", got)
	}
}

func TestExpiresAtUsesWallClock(t *testing.T) {
	// A monotonic reading stops while the machine sleeps; the expiry time must not keep one.
	if at := expiresAt(time.Now(), time.Hour); strings.Contains(at.String(), "m=") {
		t.Errorf("expiresAt keeps a monotonic clock reading: %v", at)
	}
}

func TestListError(t *testing.T) {
	cases := []struct {
		err  error
		want string
	}{
		{&bao.Error{Kind: bao.Denied, Status: 403}, "permission denied · press g to open a path"},
		{&bao.Error{Kind: bao.Unreachable}, "OpenBao is not reachable · press enter to try again"},
		{&bao.Error{Kind: bao.Sealed, Status: 503}, "OpenBao is sealed · press enter to try again"},
		{&bao.Error{Kind: bao.Other, Status: 500}, "the request failed (status 500)"},
		{&bao.Error{Kind: bao.Other}, "the request failed"},
		{errors.New("SECRET-VALUE-123"), "the request failed"},
	}
	for _, c := range cases {
		if got := listError(c.err); got != c.want {
			t.Errorf("listError(%v) = %q; want %q", c.err, got, c.want)
		}
	}
}

func TestReadError(t *testing.T) {
	cases := []struct {
		err  error
		want string
	}{
		{&bao.Error{Kind: bao.Denied, Status: 403}, "permission denied"},
		{&bao.Error{Kind: bao.Other, Status: 404}, "no secret at this path"},
		{&bao.Error{Kind: bao.Unreachable}, "OpenBao is not reachable"},
		{&bao.Error{Kind: bao.Sealed, Status: 503}, "OpenBao is sealed"},
		{errors.New("SECRET-VALUE-123"), "the request failed"},
	}
	for _, c := range cases {
		if got := readError(c.err); got != c.want {
			t.Errorf("readError(%v) = %q; want %q", c.err, got, c.want)
		}
	}
}

func TestMountsError(t *testing.T) {
	cases := []struct {
		err  error
		want string
	}{
		{&bao.Error{Kind: bao.Denied, Status: 403}, "cannot list the mounts (permission denied) · start lazybao with --mount <name>"},
		{&bao.Error{Kind: bao.Unreachable}, "cannot list the mounts (OpenBao is not reachable) · start lazybao with --mount <name>"},
		{nil, "no KV v2 mounts found · start lazybao with --mount <name>"},
	}
	for _, c := range cases {
		if got := mountsError(c.err); got != c.want {
			t.Errorf("mountsError(%v) = %q; want %q", c.err, got, c.want)
		}
	}
}

func TestSaveError(t *testing.T) {
	cases := []struct {
		err  error
		want string
	}{
		{&bao.Error{Kind: bao.Conflict, Status: 400}, "the secret changed after you read version 3. Your staged changes are kept: " +
			"copy what you need, then press esc to discard and reload."},
		{&bao.Error{Kind: bao.Denied, Status: 403}, "permission denied: this token cannot write here"},
		{&bao.Error{Kind: bao.Unreachable}, "cannot save: OpenBao is not reachable"},
		{&bao.Error{Kind: bao.Sealed, Status: 503}, "cannot save: OpenBao is sealed"},
		{&bao.Error{Kind: bao.Other, Status: 500}, "cannot save: the request failed (status 500)"},
		{errors.New("SECRET-VALUE-123"), "cannot save: the request failed"},
	}
	for _, c := range cases {
		if got := saveError(c.err, 3); got != c.want {
			t.Errorf("saveError(%v) = %q; want %q", c.err, got, c.want)
		}
	}
}

func TestVersionOpError(t *testing.T) {
	cases := []struct {
		err  error
		op   verOp
		want string
	}{
		{&bao.Error{Kind: bao.Denied, Status: 403}, opDelete, "permission denied: this token cannot delete version 3"},
		{&bao.Error{Kind: bao.Denied, Status: 403}, opUndelete, "permission denied: this token cannot undelete version 3"},
		{&bao.Error{Kind: bao.Unreachable}, opDelete, "cannot delete version 3: OpenBao is not reachable"},
		{&bao.Error{Kind: bao.Other, Status: 500}, opUndelete, "cannot undelete version 3: the request failed (status 500)"},
		{errors.New("BODY"), opDelete, "cannot delete version 3: the request failed"},
	}
	for _, c := range cases {
		if got := versionOpError(c.err, c.op, 3); got != c.want {
			t.Errorf("versionOpError(%v, %v) = %q; want %q", c.err, c.op, got, c.want)
		}
	}
}

func TestDeletePathError(t *testing.T) {
	cases := []struct {
		err  error
		want string
	}{
		{&bao.Error{Kind: bao.Denied, Status: 403}, "permission denied: this token cannot delete secret/app/db"},
		{&bao.Error{Kind: bao.Unreachable}, "cannot delete secret/app/db: OpenBao is not reachable"},
		{&bao.Error{Kind: bao.Other, Status: 500}, "cannot delete secret/app/db: the request failed (status 500)"},
		{errors.New("BODY"), "cannot delete secret/app/db: the request failed"},
	}
	for _, c := range cases {
		if got := deletePathError(c.err, "secret/app/db"); got != c.want {
			t.Errorf("deletePathError(%v) = %q; want %q", c.err, got, c.want)
		}
	}
}
