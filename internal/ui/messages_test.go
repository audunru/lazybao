package ui

import (
	"errors"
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
		{&bao.Error{Kind: bao.Unreachable}, "Cannot reach OpenBao at http://bao.test:8200."},
		{&bao.Error{Kind: bao.Sealed, Status: 503}, "OpenBao is sealed."},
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
