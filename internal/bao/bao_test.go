package bao

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/openbao/openbao/api/v2"
)

const (
	tok    = "tok-SECRET-7f3a"
	marker = "BODY-MARKER-91c2"
)

// server starts a test server that answers lookup-self with lookup, and sys/seal-status with
// sealed.
func server(t *testing.T, lookup http.HandlerFunc, sealed bool) *httptest.Server {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("/v1/auth/token/lookup-self", lookup)
	mux.HandleFunc("/v1/sys/seal-status", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if sealed {
			_, _ = w.Write([]byte(`{"sealed":true,"initialized":true}`))
			return
		}
		_, _ = w.Write([]byte(`{"sealed":false,"initialized":true}`))
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv
}

func reply(status int, contentType, body string) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", contentType)
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}
}

func lookup(t *testing.T, addr, token string) (TokenInfo, error) {
	t.Helper()
	c, err := newWithRetries(Config{Address: addr, Token: token}, 0)
	if err != nil {
		t.Fatalf("newWithRetries: %v", err)
	}
	return c.LookupSelf(context.Background())
}

func wantKind(t *testing.T, err error, kind Kind, status int) {
	t.Helper()
	var be *Error
	if !errors.As(err, &be) {
		t.Fatalf("error is not a *bao.Error: %T", err)
	}
	if be.Kind != kind || be.Status != status {
		t.Errorf("Kind, Status = %v, %d; want %v, %d", be.Kind, be.Status, kind, status)
	}
}

func TestLookupSelfOK(t *testing.T) {
	srv := server(t, reply(200, "application/json",
		`{"data":{"display_name":"token-ci","policies":["default","app"],"ttl":3600}}`), false)
	info, err := lookup(t, srv.URL, tok)
	if err != nil {
		t.Fatalf("LookupSelf: %v", err)
	}
	if info.DisplayName != "token-ci" || !slices.Equal(info.Policies, []string{"default", "app"}) ||
		info.TTL != time.Hour || info.NoExpiry {
		t.Errorf("TokenInfo = %+v", info)
	}
}

func TestLookupSelfRootNoExpiry(t *testing.T) {
	srv := server(t, reply(200, "application/json",
		`{"data":{"display_name":"root","policies":["root"],"ttl":0,"expire_time":null}}`), false)
	info, err := lookup(t, srv.URL, tok)
	if err != nil {
		t.Fatalf("LookupSelf: %v", err)
	}
	if !info.NoExpiry || info.TTL != 0 {
		t.Errorf("TokenInfo = %+v; want NoExpiry and TTL 0", info)
	}
}

func TestLookupSelfLastSecondHasExpiry(t *testing.T) {
	// In its last second, a token has ttl 0 but still an expire_time: it is not a token with no
	// expiry.
	srv := server(t, reply(200, "application/json",
		`{"data":{"display_name":"t","policies":["default"],"ttl":0,"expire_time":"2026-12-05T21:00:00Z"}}`), false)
	info, err := lookup(t, srv.URL, tok)
	if err != nil {
		t.Fatalf("LookupSelf: %v", err)
	}
	if info.NoExpiry || info.TTL != 0 {
		t.Errorf("TokenInfo = %+v; want an expiry and TTL 0", info)
	}
}

func TestErrorHasNoBodyOrToken(t *testing.T) {
	echo := func(contentType string, body func(token string) string) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			reply(400, contentType, body(r.Header.Get("X-Vault-Token")))(w, r)
		}
	}
	cases := map[string]http.HandlerFunc{
		"json": echo("application/json", func(token string) string {
			return `{"errors":["` + marker + ` ` + token + `"]}`
		}),
		"raw": echo("text/plain", func(token string) string { return marker + " " + token }),
	}
	for name, h := range cases {
		t.Run(name, func(t *testing.T) {
			srv := server(t, h, false)
			// The raw client error holds the body: this is the error that must not get out.
			raw, _ := newWithRetries(Config{Address: srv.URL, Token: tok}, 0)
			if _, rerr := raw.api.Auth().Token().LookupSelf(); rerr == nil || !strings.Contains(rerr.Error(), marker) {
				t.Fatal("the test server does not make the client error hold the body")
			}
			_, err := lookup(t, srv.URL, tok)
			if err == nil {
				t.Fatal("LookupSelf: no error")
			}
			if s := err.Error(); strings.Contains(s, marker) || strings.Contains(s, tok) {
				t.Errorf("error text holds the body or the token")
			}
			if errors.As(err, new(*api.ResponseError)) {
				t.Errorf("error wraps the client error")
			}
			wantKind(t, err, Other, 400)
		})
	}
}

func TestLookupSelfDenied(t *testing.T) {
	srv := server(t, reply(403, "application/json", `{"errors":["permission denied"]}`), false)
	_, err := lookup(t, srv.URL, tok)
	wantKind(t, err, Denied, 403)
}

func TestLookupSelfSealed(t *testing.T) {
	srv := server(t, reply(503, "application/json", `{"errors":["Vault is sealed"]}`), true)
	_, err := lookup(t, srv.URL, tok)
	wantKind(t, err, Sealed, 503)
}

func TestLookupSelf503NotSealed(t *testing.T) {
	srv := server(t, reply(503, "application/json", `{"errors":["standby"]}`), false)
	_, err := lookup(t, srv.URL, tok)
	wantKind(t, err, Other, 503)
}

// closedAddr returns the address of a port that nothing listens on.
func closedAddr(t *testing.T) string {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := "http://" + l.Addr().String()
	_ = l.Close()
	return addr
}

func TestLookupSelfUnreachable(t *testing.T) {
	_, err := lookup(t, closedAddr(t), tok)
	wantKind(t, err, Unreachable, 0)
}

func TestLookupSelfUntrustedCert(t *testing.T) {
	srv := httptest.NewTLSServer(http.NotFoundHandler())
	t.Cleanup(srv.Close)
	_, err := lookup(t, srv.URL, tok)
	wantKind(t, err, Untrusted, 0)
}

func TestLookupSelfTokenNotPrintable(t *testing.T) {
	// The client refuses such a token before it sends a request: that is not a network failure.
	srv := server(t, reply(200, "application/json", `{"data":{}}`), false)
	_, err := lookup(t, srv.URL, "tok\rcarriage")
	wantKind(t, err, Other, 0)
}

func TestNewIgnoresEnvToken(t *testing.T) {
	t.Setenv("BAO_TOKEN", tok)
	var got string
	srv := server(t, func(w http.ResponseWriter, r *http.Request) {
		got = r.Header.Get("X-Vault-Token")
		reply(403, "application/json", `{"errors":["permission denied"]}`)(w, r)
	}, false)
	c, err := New(Config{Address: srv.URL})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	if c.HasToken() {
		t.Error("HasToken() = true; want false")
	}
	_, _ = c.LookupSelf(context.Background())
	if got != "" {
		t.Error("the request carried the token from BAO_TOKEN")
	}
}

func TestFromEnvBadCACert(t *testing.T) {
	t.Setenv("BAO_CACERT", "/nonexistent/ca.pem")
	_, err := FromEnv()
	if !errors.Is(err, ErrSettings) {
		t.Fatalf("FromEnv error = %v; want ErrSettings", err)
	}
	if strings.Contains(err.Error(), "nonexistent") {
		t.Error("error text holds the client error")
	}
}

func TestErrorText(t *testing.T) {
	cases := []struct {
		err  *Error
		want string
	}{
		{&Error{Kind: Sealed, Op: "look up the token", Status: 503}, "look up the token: OpenBao is sealed (status 503)"},
		{&Error{Kind: Unreachable, Op: "look up the token"}, "look up the token: OpenBao is not reachable"},
		{&Error{Kind: Untrusted, Op: "look up the token"}, "look up the token: the TLS certificate of OpenBao is not trusted"},
	}
	for _, c := range cases {
		if got := c.err.Error(); got != c.want {
			t.Errorf("Error() = %q; want %q", got, c.want)
		}
	}
}
