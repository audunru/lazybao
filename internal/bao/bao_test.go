package bao

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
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

// tokenEnv sets the environment for a FromEnv test: HOME is a new directory, BAO_ADDR is the
// address of srv, and BAO_TOKEN and VAULT_TOKEN are not set. It returns the path of the token file.
func tokenEnv(t *testing.T, srv *httptest.Server) string {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("BAO_ADDR", srv.URL)
	for _, name := range []string{"BAO_TOKEN", "VAULT_TOKEN"} {
		t.Setenv(name, "")
		_ = os.Unsetenv(name)
	}
	return filepath.Join(home, ".vault-token")
}

// sentToken starts a test server and returns it with a pointer to the token of the last lookup.
func sentToken(t *testing.T) (*httptest.Server, *string) {
	t.Helper()
	var got string
	srv := server(t, func(w http.ResponseWriter, r *http.Request) {
		got = r.Header.Get("X-Vault-Token")
		reply(403, "application/json", `{"errors":["permission denied"]}`)(w, r)
	}, false)
	return srv, &got
}

func TestFromEnvTokenFile(t *testing.T) {
	srv, got := sentToken(t)
	if err := os.WriteFile(tokenEnv(t, srv), []byte(tok+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	c, err := FromEnv()
	if err != nil {
		t.Fatalf("FromEnv: %v", err)
	}
	if !c.HasToken() {
		t.Fatal("HasToken() = false; want true")
	}
	_, _ = c.LookupSelf(context.Background())
	if *got != tok {
		t.Error("the request did not carry the token from the file")
	}
}

func TestFromEnvEnvTokenBeatsFile(t *testing.T) {
	for _, name := range []string{"BAO_TOKEN", "VAULT_TOKEN"} {
		t.Run(name, func(t *testing.T) {
			srv, got := sentToken(t)
			if err := os.WriteFile(tokenEnv(t, srv), []byte(tok), 0o600); err != nil {
				t.Fatal(err)
			}
			t.Setenv(name, "env-tok")
			c, err := FromEnv()
			if err != nil {
				t.Fatalf("FromEnv: %v", err)
			}
			_, _ = c.LookupSelf(context.Background())
			if *got != "env-tok" {
				t.Errorf("the request did not carry the token from %s", name)
			}
		})
	}
}

func TestFromEnvNoTokenFile(t *testing.T) {
	cases := map[string]func(t *testing.T, file string){
		"no file":    func(*testing.T, string) {},
		"empty file": func(t *testing.T, file string) { writeFile(t, file, "") },
		"white space": func(t *testing.T, file string) {
			writeFile(t, file, " \n")
		},
		"non-printable": func(t *testing.T, file string) {
			writeFile(t, file, "s.abc\nxyz\n")
		},
		"directory": func(t *testing.T, file string) {
			if err := os.Mkdir(file, 0o700); err != nil {
				t.Fatal(err)
			}
		},
		"no HOME": func(t *testing.T, file string) {
			writeFile(t, file, tok)
			t.Setenv("HOME", "")
		},
	}
	for name, setup := range cases {
		t.Run(name, func(t *testing.T) {
			srv, _ := sentToken(t)
			setup(t, tokenEnv(t, srv))
			c, err := FromEnv()
			if err != nil {
				t.Fatalf("FromEnv: %v", err)
			}
			if c.HasToken() {
				t.Error("HasToken() = true; want false")
			}
		})
	}
}

func writeFile(t *testing.T, name, content string) {
	t.Helper()
	if err := os.WriteFile(name, []byte(content), 0o600); err != nil {
		t.Fatal(err)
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

// listClient starts a test server that answers every path with h, and returns a client for it.
func listClient(t *testing.T, h http.HandlerFunc) (*client, *[]string) {
	t.Helper()
	var paths []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		paths = append(paths, r.URL.Path)
		h(w, r)
	}))
	t.Cleanup(srv.Close)
	c, err := newWithRetries(Config{Address: srv.URL, Token: tok}, 0)
	if err != nil {
		t.Fatalf("newWithRetries: %v", err)
	}
	return c, &paths
}

func TestListMountsKeepsKVv2(t *testing.T) {
	c, _ := listClient(t, reply(200, "application/json", `{"data":{"secret":{`+
		`"secret/":{"type":"kv","options":{"version":"2"}},`+
		`"old/":{"type":"kv","options":{"version":"1"}},`+
		`"team/kv/":{"type":"kv","options":{"version":"2"}},`+
		`"cubbyhole/":{"type":"cubbyhole","options":null}}}}`))
	got, err := c.ListMounts(context.Background())
	if err != nil {
		t.Fatalf("ListMounts: %v", err)
	}
	if !slices.Equal(got, []string{"secret", "team/kv"}) {
		t.Errorf("mounts = %v", got)
	}
}

func TestListMountsDenied(t *testing.T) {
	c, _ := listClient(t, reply(403, "application/json", `{"errors":["`+marker+`"]}`))
	_, err := c.ListMounts(context.Background())
	wantKind(t, err, Denied, 403)
	if strings.Contains(err.Error(), marker) {
		t.Errorf("error text holds the body: %v", err)
	}
}

func TestListMountsBadShape(t *testing.T) {
	c, _ := listClient(t, reply(200, "application/json", `{"data":{"secret":"x"}}`))
	_, err := c.ListMounts(context.Background())
	wantKind(t, err, Other, 0)
}

func TestListKeys(t *testing.T) {
	c, paths := listClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("list") != "true" {
			t.Errorf("query = %q; want list=true", r.URL.RawQuery)
		}
		reply(200, "application/json", `{"data":{"keys":["c/","d"]}}`)(w, r)
	})
	got, err := c.List(context.Background(), "secret", "a/b/")
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if !slices.Equal(got, []string{"c/", "d"}) {
		t.Errorf("keys = %v", got)
	}
	// The client drops the trailing slash of a LIST path; the server accepts both.
	if p := *paths; len(p) != 1 || (p[0] != "/v1/secret/metadata/a/b/" && p[0] != "/v1/secret/metadata/a/b") {
		t.Errorf("paths = %v", p)
	}
}

func TestListRootPath(t *testing.T) {
	c, paths := listClient(t, reply(200, "application/json", `{"data":{"keys":["a"]}}`))
	if _, err := c.List(context.Background(), "secret", ""); err != nil {
		t.Fatalf("List: %v", err)
	}
	if p := *paths; len(p) != 1 || (p[0] != "/v1/secret/metadata/" && p[0] != "/v1/secret/metadata") {
		t.Errorf("paths = %v", p)
	}
}

func TestList404IsEmpty(t *testing.T) {
	c, _ := listClient(t, reply(404, "application/json", `{"errors":[]}`))
	got, err := c.List(context.Background(), "secret", "x/")
	if err != nil || got != nil {
		t.Errorf("List = %v, %v; want nil, nil", got, err)
	}
}

func TestListDenied(t *testing.T) {
	c, _ := listClient(t, reply(403, "application/json", `{"errors":["`+marker+`"]}`))
	_, err := c.List(context.Background(), "secret", "x/")
	wantKind(t, err, Denied, 403)
	if strings.Contains(err.Error(), marker) {
		t.Errorf("error text holds the body: %v", err)
	}
}

func TestReadSecret(t *testing.T) {
	c, paths := listClient(t, reply(200, "application/json", `{"data":{"data":{"a":"x","n":314159.265358,`+
		`"o":{"k":"v"}},"metadata":{"version":3,"deletion_time":"","destroyed":false}}}`))
	s, err := c.Read(context.Background(), "secret", "a/b")
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	if p := *paths; len(p) != 1 || p[0] != "/v1/secret/data/a/b" {
		t.Errorf("paths = %v", p)
	}
	if s.Version != 3 || s.Deleted || s.Destroyed {
		t.Errorf("Version, Deleted, Destroyed = %d, %v, %v", s.Version, s.Deleted, s.Destroyed)
	}
	if s.Data["a"] != "x" {
		t.Errorf("Data[a] = %v", s.Data["a"])
	}
	if got := fmt.Sprint(s.Data["n"]); got != "314159.265358" {
		t.Errorf("Data[n] = %s", got)
	}
	if _, ok := s.Data["o"].(map[string]any); !ok {
		t.Errorf("Data[o] is %T", s.Data["o"])
	}
}

func TestReadFutureDeletionTimeIsLive(t *testing.T) {
	c, _ := listClient(t, reply(200, "application/json", `{"data":{"data":{"a":"x"},`+
		`"metadata":{"version":1,"deletion_time":"2099-01-01T00:00:00Z","destroyed":false}}}`))
	s, err := c.Read(context.Background(), "secret", "a")
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	if s.Deleted || s.Data == nil {
		t.Errorf("Deleted = %v, Data = %v; want live", s.Deleted, s.Data)
	}
}

func TestReadDeleted(t *testing.T) {
	c, _ := listClient(t, reply(404, "application/json", `{"data":{"data":null,"metadata":`+
		`{"version":2,"deletion_time":"2026-01-01T00:00:00Z","destroyed":false}}}`))
	s, err := c.Read(context.Background(), "secret", "a")
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	if s.Version != 2 || !s.Deleted || s.Destroyed || s.Data != nil {
		t.Errorf("secret = %+v", s)
	}
}

func TestReadDestroyed(t *testing.T) {
	c, _ := listClient(t, reply(404, "application/json", `{"data":{"data":null,"metadata":`+
		`{"version":2,"deletion_time":"","destroyed":true}}}`))
	s, err := c.Read(context.Background(), "secret", "a")
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	if !s.Destroyed || s.Data != nil {
		t.Errorf("secret = %+v", s)
	}
}

func TestReadNotFound(t *testing.T) {
	c, _ := listClient(t, reply(404, "application/json", ``))
	_, err := c.Read(context.Background(), "secret", "a")
	wantKind(t, err, Other, 404)
}

func TestReadDenied(t *testing.T) {
	c, _ := listClient(t, reply(403, "application/json", `{"errors":["`+marker+`"]}`))
	_, err := c.Read(context.Background(), "secret", "a")
	wantKind(t, err, Denied, 403)
	if strings.Contains(err.Error(), marker) {
		t.Errorf("error text holds the body: %v", err)
	}
}

func TestReadBadShape(t *testing.T) {
	for name, body := range map[string]string{
		"no metadata":        `{"data":{"data":"x"}}`,
		"data of wrong type": `{"data":{"data":"x","metadata":{"version":1,"deletion_time":"","destroyed":false}}}`,
	} {
		t.Run(name, func(t *testing.T) {
			c, _ := listClient(t, reply(200, "application/json", body))
			_, err := c.Read(context.Background(), "secret", "a")
			wantKind(t, err, Other, 0)
		})
	}
}

func TestWriteSendsFullBodyWithCAS(t *testing.T) {
	var raw []byte
	var method string
	c, paths := listClient(t, func(w http.ResponseWriter, r *http.Request) {
		method = r.Method
		raw, _ = io.ReadAll(r.Body)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data":{"version":4}}`))
	})
	data := map[string]any{"user": "u", "price": json.Number("1.50")}
	v, err := c.Write(context.Background(), "secret", "app/db", data, 3)
	if err != nil {
		t.Fatalf("Write: %v", err)
	}
	if v != 4 {
		t.Errorf("version = %d; want 4", v)
	}
	if p := *paths; len(p) != 1 || p[0] != "/v1/secret/data/app/db" {
		t.Errorf("paths = %v", p)
	}
	if method != http.MethodPut && method != http.MethodPost {
		t.Errorf("method = %s; want PUT or POST", method)
	}
	var body struct {
		Data    map[string]json.RawMessage `json:"data"`
		Options map[string]json.RawMessage `json:"options"`
	}
	if err := json.Unmarshal(raw, &body); err != nil {
		t.Fatalf("body is not JSON: %v", err)
	}
	if string(body.Options["cas"]) != "3" {
		t.Errorf("options.cas = %s; want 3", body.Options["cas"])
	}
	if len(body.Data) != 2 || string(body.Data["price"]) != "1.50" || string(body.Data["user"]) != `"u"` {
		t.Errorf("data has %d keys; a value is not as sent", len(body.Data))
	}
}

func TestWriteConflict(t *testing.T) {
	c, _ := listClient(t, reply(400, "application/json", `{"errors":["`+marker+`"]}`))
	_, err := c.Write(context.Background(), "secret", "a", map[string]any{"k": "v"}, 1)
	wantKind(t, err, Conflict, 400)
	if strings.Contains(err.Error(), marker) {
		t.Errorf("error text holds the body: %v", err)
	}
}

func TestWriteDenied(t *testing.T) {
	c, _ := listClient(t, reply(403, "application/json", `{"errors":["permission denied"]}`))
	_, err := c.Write(context.Background(), "secret", "a", map[string]any{"k": "v"}, 1)
	wantKind(t, err, Denied, 403)
}

func TestWriteBadResponse(t *testing.T) {
	c, _ := listClient(t, reply(200, "application/json", `{"data":{}}`))
	_, err := c.Write(context.Background(), "secret", "a", map[string]any{"k": "v"}, 1)
	wantKind(t, err, Other, 0)
	var be *Error
	if errors.As(err, &be) && be.Op != "save the secret" {
		t.Errorf("Op = %q", be.Op)
	}
}

func TestReadVersionSendsVersion(t *testing.T) {
	c, paths := listClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("version") != "2" {
			t.Errorf("query = %q; want version=2", r.URL.RawQuery)
		}
		reply(200, "application/json", `{"data":{"data":{"a":"x"},`+
			`"metadata":{"version":2,"deletion_time":"","destroyed":false}}}`)(w, r)
	})
	s, err := c.ReadVersion(context.Background(), "secret", "a/b", 2)
	if err != nil {
		t.Fatalf("ReadVersion: %v", err)
	}
	if p := *paths; len(p) != 1 || p[0] != "/v1/secret/data/a/b" {
		t.Errorf("paths = %v", p)
	}
	if s.Version != 2 || s.Data["a"] != "x" {
		t.Errorf("secret = %+v", s)
	}
}

func TestReadSendsNoVersion(t *testing.T) {
	c, _ := listClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.RawQuery != "" {
			t.Errorf("query = %q; want none", r.URL.RawQuery)
		}
		reply(200, "application/json", `{"data":{"data":{},"metadata":{"version":1}}}`)(w, r)
	})
	if _, err := c.Read(context.Background(), "secret", "a"); err != nil {
		t.Fatalf("Read: %v", err)
	}
}

func TestVersions(t *testing.T) {
	c, paths := listClient(t, reply(200, "application/json", `{"data":{"current_version":4,`+
		`"custom_metadata":{"note":"`+marker+`"},"versions":{`+
		`"2":{"created_time":"2026-12-05T14:27:16.123456Z","deletion_time":"2026-12-06T00:00:00Z","destroyed":false},`+
		`"10":{"created_time":"2026-12-07T08:00:00Z","deletion_time":"","destroyed":false},`+
		`"3":{"created_time":"2026-12-05T15:00:00Z","deletion_time":"","destroyed":true},`+
		`"4":{"created_time":"2026-12-06T09:00:00Z","deletion_time":"2099-01-01T00:00:00Z","destroyed":false}}}}`))
	h, err := c.Versions(context.Background(), "secret", "a/b")
	if err != nil {
		t.Fatalf("Versions: %v", err)
	}
	if p := *paths; len(p) != 1 || p[0] != "/v1/secret/metadata/a/b" {
		t.Errorf("paths = %v", p)
	}
	want := []Version{
		{Number: 10, Created: time.Date(2026, 12, 7, 8, 0, 0, 0, time.UTC)},
		{Number: 4, Created: time.Date(2026, 12, 6, 9, 0, 0, 0, time.UTC)},
		{Number: 3, Created: time.Date(2026, 12, 5, 15, 0, 0, 0, time.UTC), Destroyed: true},
		{Number: 2, Created: time.Date(2026, 12, 5, 14, 27, 16, 123456000, time.UTC), Deleted: true},
	}
	if h.Current != 4 || len(h.Versions) != len(want) {
		t.Fatalf("history = %+v", h)
	}
	for i, v := range h.Versions {
		if v.Number != want[i].Number || !v.Created.Equal(want[i].Created) || v.Deleted != want[i].Deleted ||
			v.Destroyed != want[i].Destroyed {
			t.Errorf("version %d = %+v; want %+v", i, v, want[i])
		}
	}
}

func TestVersionsNotFound(t *testing.T) {
	c, _ := listClient(t, reply(404, "application/json", ``))
	_, err := c.Versions(context.Background(), "secret", "a")
	wantKind(t, err, Other, 404)
}

func TestVersionsDenied(t *testing.T) {
	c, _ := listClient(t, reply(403, "application/json", `{"errors":["`+marker+`"]}`))
	_, err := c.Versions(context.Background(), "secret", "a")
	wantKind(t, err, Denied, 403)
	if strings.Contains(err.Error(), marker) {
		t.Errorf("error text holds the body: %v", err)
	}
}

func TestVersionsBadShape(t *testing.T) {
	for name, body := range map[string]string{
		"no current":        `{"data":{"versions":{}}}`,
		"no versions":       `{"data":{"current_version":1}}`,
		"bad number":        `{"data":{"current_version":1,"versions":{"x":{"created_time":"2026-12-05T14:27:16Z"}}}}`,
		"bad created":       `{"data":{"current_version":1,"versions":{"1":{"created_time":"` + marker + `"}}}}`,
		"bad deletion":      `{"data":{"current_version":1,"versions":{"1":{"created_time":"2026-12-05T14:27:16Z","deletion_time":"x"}}}}`,
		"version not a map": `{"data":{"current_version":1,"versions":{"1":"x"}}}`,
	} {
		t.Run(name, func(t *testing.T) {
			c, _ := listClient(t, reply(200, "application/json", body))
			_, err := c.Versions(context.Background(), "secret", "a")
			wantKind(t, err, Other, 0)
			if strings.Contains(err.Error(), marker) {
				t.Errorf("error text holds the body: %v", err)
			}
		})
	}
}

// versionOps are the three version actions, by the endpoint that each uses.
var versionOps = map[string]func(c *client, version int) error{
	"delete":   func(c *client, v int) error { return c.DeleteVersion(context.Background(), "secret", "app/db", v) },
	"undelete": func(c *client, v int) error { return c.UndeleteVersion(context.Background(), "secret", "app/db", v) },
	"destroy":  func(c *client, v int) error { return c.DestroyVersion(context.Background(), "secret", "app/db", v) },
}

func TestVersionOpsSendVersionList(t *testing.T) {
	for endpoint, op := range versionOps {
		t.Run(endpoint, func(t *testing.T) {
			var raw []byte
			var method string
			c, paths := listClient(t, func(w http.ResponseWriter, r *http.Request) {
				method = r.Method
				raw, _ = io.ReadAll(r.Body)
				w.WriteHeader(http.StatusNoContent)
			})
			if err := op(c, 3); err != nil {
				t.Fatalf("%s: %v", endpoint, err)
			}
			if p := *paths; len(p) != 1 || p[0] != "/v1/secret/"+endpoint+"/app/db" {
				t.Errorf("paths = %v", p)
			}
			if method != http.MethodPut && method != http.MethodPost {
				t.Errorf("method = %s; want PUT or POST", method)
			}
			if got := strings.TrimSpace(string(raw)); got != `{"versions":[3]}` {
				t.Errorf("body = %s; want {\"versions\":[3]}", got)
			}
		})
	}
}

func TestVersionOpDenied(t *testing.T) {
	for endpoint, op := range versionOps {
		t.Run(endpoint, func(t *testing.T) {
			c, _ := listClient(t, reply(403, "application/json", `{"errors":["permission denied"]}`))
			err := op(c, 3)
			wantKind(t, err, Denied, 403)
			var be *Error
			if errors.As(err, &be) && be.Op != endpoint+" the version" {
				t.Errorf("Op = %q; want %q", be.Op, endpoint+" the version")
			}
		})
	}
}

func TestVersionOpErrorHasNoBody(t *testing.T) {
	for endpoint, op := range versionOps {
		t.Run(endpoint, func(t *testing.T) {
			c, _ := listClient(t, reply(500, "application/json", `{"errors":["`+marker+`"]}`))
			err := op(c, 3)
			wantKind(t, err, Other, 500)
			if strings.Contains(err.Error(), marker) {
				t.Errorf("error text holds the body: %v", err)
			}
		})
	}
}

func TestDeletePathSendsDelete(t *testing.T) {
	var raw []byte
	var method string
	c, paths := listClient(t, func(w http.ResponseWriter, r *http.Request) {
		method = r.Method
		raw, _ = io.ReadAll(r.Body)
		w.WriteHeader(http.StatusNoContent)
	})
	if err := c.DeletePath(context.Background(), "secret", "app/db"); err != nil {
		t.Fatalf("DeletePath: %v", err)
	}
	if p := *paths; len(p) != 1 || p[0] != "/v1/secret/metadata/app/db" {
		t.Errorf("paths = %v", p)
	}
	if method != http.MethodDelete {
		t.Errorf("method = %s; want DELETE", method)
	}
	if len(raw) != 0 {
		t.Errorf("body = %s; want none", raw)
	}
}

func TestDeletePathDenied(t *testing.T) {
	c, _ := listClient(t, reply(403, "application/json", `{"errors":["permission denied"]}`))
	err := c.DeletePath(context.Background(), "secret", "app/db")
	wantKind(t, err, Denied, 403)
	var be *Error
	if errors.As(err, &be) && be.Op != "delete the secret" {
		t.Errorf("Op = %q; want %q", be.Op, "delete the secret")
	}
}

func TestDeletePathErrorHasNoBody(t *testing.T) {
	c, _ := listClient(t, reply(500, "application/json", `{"errors":["`+marker+`"]}`))
	err := c.DeletePath(context.Background(), "secret", "app/db")
	wantKind(t, err, Other, 500)
	if strings.Contains(err.Error(), marker) {
		t.Errorf("error text holds the body: %v", err)
	}
}
