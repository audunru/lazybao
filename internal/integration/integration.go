//go:build integration

// Package integration seeds the OpenBao test server and gives helpers to the integration tests.
// Start the server and run the tests with `make integration`.
//
// The package uses net/http only: only internal/bao may import the OpenBao client. It never reads
// BAO_ADDR or BAO_TOKEN, because these can point to a real server.
package integration

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/audunru/lazybao/internal/integration/seed"
)

var (
	seedOnce sync.Once
	errSeed  error
)

// Addr returns the address of the test server: LAZYBAO_IT_ADDR, else seed.DefaultAddr.
func Addr() string {
	if a := os.Getenv(seed.AddrEnv); a != "" {
		return strings.TrimSuffix(a, "/")
	}
	return seed.DefaultAddr
}

// Setup seeds the test server once per test process. It stops the test when a BAO_* or VAULT_*
// variable is set, because lazybao code would then reach the server that it names, and when the
// test server does not answer. It logs seed.Marker, which tells the leak scan that it reads the
// real test output. Call it before t.Setenv of an OpenBao variable.
func Setup(t *testing.T) {
	t.Helper()
	if err := checkEnv(); err != nil {
		t.Fatal(err)
	}
	seedOnce.Do(func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		if errSeed = ping(ctx); errSeed == nil {
			errSeed = seedAll(ctx)
		}
	})
	t.Log(seed.Marker)
	if errSeed != nil {
		t.Fatal(errSeed)
	}
}

// checkEnv returns an error that names the first BAO_* or VAULT_* variable in the environment.
// The error never has the value.
func checkEnv() error {
	for _, kv := range os.Environ() {
		if name, _, _ := strings.Cut(kv, "="); strings.HasPrefix(name, "BAO_") || strings.HasPrefix(name, "VAULT_") {
			return fmt.Errorf("%s is set and can point to a real server; run the tests with `make integration`, which removes it", name)
		}
	}
	return nil
}

// LogErr logs the text of err, so that the leak scan reads it. Integration tests call it for each
// error that they get from lazybao code.
func LogErr(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Log(err.Error())
	}
}

type client struct {
	addr, token string
	hc          *http.Client
}

func newClient(token string) *client {
	return &client{addr: Addr(), token: token, hc: &http.Client{Timeout: 10 * time.Second}}
}

// do sends body as JSON (nil: no body) and decodes the response into out (nil: discard). A status
// that is not 2xx is an error. The error text is "<method> <path>: status <code>" or
// "<method> <path>: <transport error>": never the body, never the token.
func (c *client) do(ctx context.Context, method, path string, body, out any) (int, error) {
	var r io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return 0, fmt.Errorf("%s %s: encode the body", method, path)
		}
		r = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.addr+"/v1/"+path, r)
	if err != nil {
		return 0, fmt.Errorf("%s %s: make the request", method, path)
	}
	req.Header.Set("X-Vault-Token", c.token)
	if body != nil {
		ct := "application/json"
		if method == http.MethodPatch {
			ct = "application/merge-patch+json"
		}
		req.Header.Set("Content-Type", ct)
	}
	resp, err := c.hc.Do(req)
	if err != nil {
		// A *url.Error has the URL only, not the token or the body.
		return 0, fmt.Errorf("%s %s: %w", method, path, err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		_, _ = io.Copy(io.Discard, resp.Body)
		return resp.StatusCode, fmt.Errorf("%s %s: status %d", method, path, resp.StatusCode)
	}
	if out != nil {
		if err := json.NewDecoder(resp.Body).Decode(out); err != nil {
			return resp.StatusCode, fmt.Errorf("%s %s: decode the response", method, path)
		}
	}
	return resp.StatusCode, nil
}

// ping checks that the test server answers and is unsealed.
func ping(ctx context.Context) error {
	if _, err := newClient("").do(ctx, http.MethodGet, "sys/health", nil, nil); err != nil {
		return fmt.Errorf("no OpenBao test server at %s (start it with `make integration`): %w", Addr(), err)
	}
	return nil
}

// seedAll writes the narrow policy, the narrow token and the seed secrets with the root token.
func seedAll(ctx context.Context) error {
	return seedAllWith(ctx, newClient(seed.RootToken))
}

// seedAllWith seeds with the token of c. It is safe to run again and from more than one process
// at the same time: it writes only what is missing, and accepts the state that another seed run
// made.
func seedAllWith(ctx context.Context, c *client) error {
	if _, err := c.do(ctx, http.MethodPut, "sys/policies/acl/"+seed.NarrowPolicy,
		map[string]any{"policy": seed.PolicyHCL}, nil); err != nil {
		return fmt.Errorf("seed the narrow policy: %w", err)
	}
	if err := seedNarrowToken(ctx, c); err != nil {
		return err
	}
	for _, s := range seed.Secrets() {
		if err := seedSecret(ctx, c, s); err != nil {
			return err
		}
	}
	return nil
}

func seedNarrowToken(ctx context.Context, c *client) error {
	_, err := c.do(ctx, http.MethodPost, "auth/token/create", map[string]any{
		"id":       seed.NarrowToken,
		"policies": []string{seed.NarrowPolicy},
		// No ttl: the token gets the server default (768h in dev mode), so that it cannot expire
		// during a run, also when the server stays up between runs.
	}, nil)
	if err == nil {
		return nil
	}
	// The token can exist from an earlier or a parallel seed run. Accept it if it has the policy.
	var look struct {
		Data struct {
			Policies []string `json:"policies"`
		} `json:"data"`
	}
	if _, lerr := c.do(ctx, http.MethodPost, "auth/token/lookup",
		map[string]any{"token": seed.NarrowToken}, &look); lerr != nil {
		return fmt.Errorf("seed the narrow token: %w", errors.Join(err, lerr))
	}
	for _, p := range look.Data.Policies {
		if p == seed.NarrowPolicy {
			return nil
		}
	}
	return errors.New("seed the narrow token: it exists without the narrow policy")
}

func seedSecret(ctx context.Context, c *client, s seed.Secret) error {
	conflict := -1
	for {
		have, err := currentVersion(ctx, c, s.Path)
		if err != nil {
			return fmt.Errorf("seed %s: %w", s.Path, err)
		}
		if have >= len(s.Versions) {
			return nil
		}
		if have == conflict {
			return fmt.Errorf("seed %s: the write of version %d failed with status 400", s.Path, have+1)
		}
		status, err := c.do(ctx, http.MethodPost, seed.Mount+"/data/"+s.Path, map[string]any{
			"options": map[string]any{"cas": have},
			"data":    s.Versions[have],
		}, nil)
		switch {
		case err == nil:
		case status == http.StatusBadRequest:
			// A parallel seed run can have written this version first (cas mismatch). Read the
			// state again; if the version did not change, the next turn stops.
			conflict = have
		default:
			return fmt.Errorf("seed %s: %w", s.Path, err)
		}
	}
}

var editCounter atomic.Int64

// EditPath returns a path under seed.Prefix + "/app/edit/", relative to the mount, that is unique
// per call: the test name with "/" replaced, and a counter. The narrow token can write there.
func EditPath(t *testing.T) string {
	t.Helper()
	name := strings.NewReplacer("/", "_", " ", "_").Replace(t.Name())
	return fmt.Sprintf("%s/app/edit/%s-%d", seed.Prefix, name, editCounter.Add(1))
}

// Put writes data to path with the root token and cas set to the current version. It returns the
// new version. It stops the test on an error. The message names the path and the status only.
func Put(t *testing.T, path string, data map[string]any) int {
	t.Helper()
	Setup(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	c := newClient(seed.RootToken)
	have, err := currentVersion(ctx, c, path)
	if err != nil {
		t.Fatalf("Put %s: read the version: %v", path, err)
	}
	var out struct {
		Data struct {
			Version int `json:"version"`
		} `json:"data"`
	}
	if _, err := c.do(ctx, http.MethodPost, seed.Mount+"/data/"+path, map[string]any{
		"options": map[string]any{"cas": have},
		"data":    data,
	}, &out); err != nil {
		t.Fatalf("Put %s: %v", path, err)
	}
	return out.Data.Version
}

// Get reads the current version of path with the root token. Numbers are json.Number. It stops
// the test on an error. The message names the path and the status only.
func Get(t *testing.T, path string) (int, map[string]any) {
	t.Helper()
	return get(t, path, "")
}

// GetVersion reads version of path, as Get does.
func GetVersion(t *testing.T, path string, version int) map[string]any {
	t.Helper()
	_, data := get(t, path, "?version="+strconv.Itoa(version))
	return data
}

// get reads path with the query, which is empty or starts with "?".
func get(t *testing.T, path, query string) (int, map[string]any) {
	t.Helper()
	Setup(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	c := newClient(seed.RootToken)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.addr+"/v1/"+seed.Mount+"/data/"+path+query, nil)
	if err != nil {
		t.Fatalf("Get %s: make the request", path)
	}
	req.Header.Set("X-Vault-Token", c.token)
	resp, err := c.hc.Do(req)
	if err != nil {
		t.Fatalf("Get %s: %v", path, err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("Get %s: status %d", path, resp.StatusCode)
	}
	var out struct {
		Data struct {
			Data     map[string]any `json:"data"`
			Metadata struct {
				Version int `json:"version"`
			} `json:"metadata"`
		} `json:"data"`
	}
	dec := json.NewDecoder(resp.Body)
	dec.UseNumber()
	if err := dec.Decode(&out); err != nil {
		t.Fatalf("Get %s: decode the response", path)
	}
	return out.Data.Metadata.Version, out.Data.Data
}

// currentVersion returns the current version of a secret, or 0 when it does not exist.
func currentVersion(ctx context.Context, c *client, path string) (int, error) {
	var md struct {
		Data struct {
			CurrentVersion int `json:"current_version"`
		} `json:"data"`
	}
	status, err := c.do(ctx, http.MethodGet, seed.Mount+"/metadata/"+path, nil, &md)
	if status == http.StatusNotFound {
		return 0, nil
	}
	return md.Data.CurrentVersion, err
}

// Exists reports whether path has metadata on the server, read with the root token. It stops the
// test on an error. The message names the path and the status only.
func Exists(t *testing.T, path string) bool {
	t.Helper()
	Setup(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	v, err := currentVersion(ctx, newClient(seed.RootToken), path)
	if err != nil {
		t.Fatalf("Exists %s: %v", path, err)
	}
	return v > 0
}

// DeleteVersion deletes version of path with the root token (soft delete: the data can come
// back). It stops the test on an error. The message names the path and the status only.
func DeleteVersion(t *testing.T, path string, version int) {
	t.Helper()
	versionOp(t, "delete", path, version)
}

// DestroyVersion destroys version of path with the root token, as DeleteVersion.
func DestroyVersion(t *testing.T, path string, version int) {
	t.Helper()
	versionOp(t, "destroy", path, version)
}

// versionOp sends {"versions": [version]} to <mount>/<op>/<path>.
func versionOp(t *testing.T, op, path string, version int) {
	t.Helper()
	Setup(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if _, err := newClient(seed.RootToken).do(ctx, http.MethodPost, seed.Mount+"/"+op+"/"+path,
		map[string]any{"versions": []int{version}}, nil); err != nil {
		t.Fatalf("%s version %d of %s: %v", op, version, path, err)
	}
}

// VersionState gives whether version of path is deleted and whether it is destroyed, from the
// metadata, with the root token. It stops the test on an error. The message names the path and
// the status only.
func VersionState(t *testing.T, path string, version int) (deleted, destroyed bool) {
	t.Helper()
	Setup(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	var md struct {
		Data struct {
			Versions map[string]struct {
				DeletionTime string `json:"deletion_time"`
				Destroyed    bool   `json:"destroyed"`
			} `json:"versions"`
		} `json:"data"`
	}
	if _, err := newClient(seed.RootToken).do(ctx, http.MethodGet, seed.Mount+"/metadata/"+path, nil, &md); err != nil {
		t.Fatalf("VersionState %s: %v", path, err)
	}
	v, ok := md.Data.Versions[strconv.Itoa(version)]
	if !ok {
		t.Fatalf("VersionState %s: no version %d", path, version)
	}
	return v.DeletionTime != "", v.Destroyed
}
