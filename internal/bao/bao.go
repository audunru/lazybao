// Package bao is the only package that talks to OpenBao. It wraps the official client behind
// Client, and returns only *Error for a failed request.
package bao

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/openbao/openbao/api/v2"
)

// Client is what the UI may do with OpenBao.
type Client interface {
	// Address is the address of the OpenBao server.
	Address() string
	// HasToken reports whether a token is set.
	HasToken() bool
	// SetToken sets the token for the next requests.
	SetToken(token string)
	// LookupSelf returns the facts about the token (auth/token/lookup-self).
	LookupSelf(ctx context.Context) (TokenInfo, error)
	// ListMounts returns the names of the KV v2 mounts that the token can see, sorted, without a
	// trailing slash (sys/internal/ui/mounts).
	ListMounts(ctx context.Context) ([]string, error)
	// List returns the keys at <mount>/metadata/<path>. path is "" or ends in "/". A key that
	// ends in "/" is a folder. A path with no keys gives nil, nil.
	List(ctx context.Context, mount, path string) ([]string, error)
	// Read returns the current version of the secret at <mount>/data/<path>. A deleted or
	// destroyed version is not an error: Secret says which it is.
	Read(ctx context.Context, mount, path string) (Secret, error)
	// ReadVersion returns version of the secret at <mount>/data/<path>, as Read does.
	ReadVersion(ctx context.Context, mount, path string, version int) (Secret, error)
	// Versions returns the version list of the secret at <mount>/metadata/<path>.
	Versions(ctx context.Context, mount, path string) (History, error)
	// Write writes data as the new version of the secret at <mount>/data/<path>. It is a full
	// write: data replaces all keys. cas is the version that the caller read (0 for a new path).
	// A cas that is not the current version gives Kind Conflict. It returns the new version.
	Write(ctx context.Context, mount, path string, data map[string]any, cas int) (int, error)
	// DeleteVersion soft-deletes version of the secret (<mount>/delete/<path>): its data can
	// come back with UndeleteVersion. Each version action names the version: lazybao never uses
	// DELETE <mount>/data/<path>, which deletes whatever version is the latest when it arrives.
	DeleteVersion(ctx context.Context, mount, path string, version int) error
	// UndeleteVersion gives a deleted version its data back (<mount>/undelete/<path>).
	UndeleteVersion(ctx context.Context, mount, path string, version int) error
	// DestroyVersion removes the data of version for good (<mount>/destroy/<path>).
	DestroyVersion(ctx context.Context, mount, path string, version int) error
	// DeletePath deletes the metadata and all versions of the secret (DELETE
	// <mount>/metadata/<path>). It is the one write that names no version: it also deletes a
	// version that was written after the caller's read, as OpenBao has no conditional form of it.
	DeletePath(ctx context.Context, mount, path string) error
}

// Secret is a version of a KV v2 secret.
type Secret struct {
	Version   int
	Data      map[string]any // nil when the version is deleted or destroyed
	Deleted   bool           // data is null and metadata.deletion_time is set
	Destroyed bool           // data is null and metadata.destroyed is true
}

// History is the version list of a secret: the versions that the server keeps, newest first.
type History struct {
	Current  int
	Versions []Version
}

// Version is one entry of a version list. It holds no data.
type Version struct {
	Number    int
	Created   time.Time
	Deleted   bool // deletion_time is set and not in the future
	Destroyed bool
}

// TokenInfo holds the facts about a token that the status line shows. It never holds the token.
type TokenInfo struct {
	DisplayName string
	Policies    []string
	TTL         time.Duration // 0 when NoExpiry, or in the last second of the token
	NoExpiry    bool
}

// Config holds explicit connection settings. The other settings still come from the environment.
type Config struct {
	Address string
	Token   string
}

type client struct {
	api *api.Client
}

// FromEnv returns a client with the settings and the token from the standard client environment
// variables (BAO_ADDR, BAO_TOKEN, BAO_CACERT, ...; the client also reads the VAULT_* names). When
// they give no token, it reads the token from ~/.vault-token, as the default token helper of the
// bao CLI does after 'bao login'. It does not read the CLI configuration: when a token_helper is
// set there, the bao CLI does not use the file, but lazybao still does. The web UI has no such
// file; lazybao follows the CLI of the same terminal here.
func FromEnv() (Client, error) {
	c, err := build(func(*api.Config) {}, nil)
	if err != nil {
		return nil, err
	}
	if !c.HasToken() {
		c.SetToken(tokenFile())
	}
	return c, nil
}

// tokenFile returns the token in ~/.vault-token without the white space around it, or "" when it
// cannot read the file or the token has a non-printable character (the client refuses such a
// token, and the UI would send it again on enter). It runs no token helper. It makes no error: the error of a read is not
// needed, and an error text must not hold the contents of the file.
func tokenFile() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	b, err := os.ReadFile(filepath.Join(home, ".vault-token")) //nolint:gosec // G304: a fixed name in the home directory of the user.
	if err != nil {
		return ""
	}
	token := strings.TrimSpace(string(b))
	if strings.IndexFunc(token, func(r rune) bool { return !unicode.IsPrint(r) }) >= 0 {
		return ""
	}
	return token
}

// New returns a client for cfg.Address with cfg.Token. It ignores BAO_ADDR and BAO_TOKEN; the
// integration tests use it.
func New(cfg Config) (Client, error) {
	return newWithRetries(cfg, -1)
}

// newWithRetries is New with retries as the number of retries; -1 keeps the client default.
func newWithRetries(cfg Config, retries int) (*client, error) {
	return build(func(conf *api.Config) {
		conf.Address = cfg.Address
		if retries >= 0 {
			conf.MaxRetries = retries
		}
	}, &cfg.Token)
}

// build makes the client from the environment, after edit has changed the settings. A non-nil
// token replaces the token from the environment (an empty one clears it). FromEnv and New both use
// it, so that the integration tests check the same client as the program uses.
func build(edit func(*api.Config), token *string) (*client, error) {
	conf := api.DefaultConfig()
	if conf.Error != nil {
		return nil, ErrSettings
	}
	edit(conf)
	c, err := api.NewClient(conf)
	if err != nil {
		return nil, ErrSettings
	}
	if token != nil {
		c.SetToken(*token)
	}
	return &client{api: c}, nil
}

func (c *client) Address() string { return c.api.Address() }

func (c *client) HasToken() bool { return c.api.Token() != "" }

func (c *client) SetToken(token string) { c.api.SetToken(token) }

func (c *client) LookupSelf(ctx context.Context) (TokenInfo, error) {
	const op = "look up the token"
	s, err := c.api.Auth().Token().LookupSelfWithContext(ctx)
	if err != nil {
		return TokenInfo{}, classify(ctx, c.api, op, err)
	}
	if s == nil || s.Data == nil {
		return TokenInfo{}, &Error{Kind: Other, Op: op}
	}
	policies, err := s.TokenPolicies()
	if err != nil {
		return TokenInfo{}, &Error{Kind: Other, Op: op}
	}
	ttl, err := s.TokenTTL()
	if err != nil {
		return TokenInfo{}, &Error{Kind: Other, Op: op}
	}
	name, _ := s.Data["display_name"].(string)
	// A token with no expiry has ttl 0 and expire_time null. A token in its last second also has
	// ttl 0, but it still has an expire_time.
	noExpiry := ttl == 0 && s.Data["expire_time"] == nil
	return TokenInfo{DisplayName: name, Policies: policies, TTL: ttl, NoExpiry: noExpiry}, nil
}

func (c *client) ListMounts(ctx context.Context) ([]string, error) {
	const op = "list the mounts"
	s, err := c.api.Logical().ReadWithContext(ctx, "sys/internal/ui/mounts")
	if err != nil {
		return nil, classify(ctx, c.api, op, err)
	}
	if s == nil || s.Data == nil {
		return nil, &Error{Kind: Other, Op: op}
	}
	all, ok := s.Data["secret"].(map[string]any)
	if !ok {
		return nil, &Error{Kind: Other, Op: op}
	}
	var mounts []string
	for name, v := range all {
		m, _ := v.(map[string]any)
		opts, _ := m["options"].(map[string]any)
		if m["type"] == "kv" && opts["version"] == "2" {
			mounts = append(mounts, strings.TrimSuffix(name, "/"))
		}
	}
	slices.Sort(mounts)
	return mounts, nil
}

func (c *client) List(ctx context.Context, mount, path string) ([]string, error) {
	const op = "list the secrets"
	s, err := c.api.Logical().ListWithContext(ctx, mount+"/metadata/"+path)
	if err != nil {
		return nil, classify(ctx, c.api, op, err)
	}
	if s == nil {
		return nil, nil
	}
	raw, ok := s.Data["keys"].([]any)
	if !ok {
		return nil, &Error{Kind: Other, Op: op}
	}
	keys := make([]string, 0, len(raw))
	for _, k := range raw {
		key, ok := k.(string)
		if !ok {
			return nil, &Error{Kind: Other, Op: op}
		}
		keys = append(keys, key)
	}
	return keys, nil
}

func (c *client) Read(ctx context.Context, mount, path string) (Secret, error) {
	return c.read(ctx, mount, path, nil)
}

func (c *client) ReadVersion(ctx context.Context, mount, path string, version int) (Secret, error) {
	return c.read(ctx, mount, path, map[string][]string{"version": {strconv.Itoa(version)}})
}

// read reads <mount>/data/<path> with the query; a nil query reads the current version.
func (c *client) read(ctx context.Context, mount, path string, query map[string][]string) (Secret, error) {
	const op = "read the secret"
	s, err := c.api.Logical().ReadWithDataWithContext(ctx, mount+"/data/"+path, query)
	if err != nil {
		return Secret{}, classify(ctx, c.api, op, err)
	}
	if s == nil {
		return Secret{}, &Error{Kind: Other, Op: op, Status: 404}
	}
	meta, ok := s.Data["metadata"].(map[string]any)
	if !ok {
		return Secret{}, &Error{Kind: Other, Op: op}
	}
	version, ok := meta["version"].(json.Number)
	if !ok {
		return Secret{}, &Error{Kind: Other, Op: op}
	}
	n, err := version.Int64()
	if err != nil {
		return Secret{}, &Error{Kind: Other, Op: op}
	}
	out := Secret{Version: int(n)}
	switch data := s.Data["data"].(type) {
	case map[string]any:
		out.Data = data
	case nil:
		deletedAt, _ := meta["deletion_time"].(string)
		destroyed, _ := meta["destroyed"].(bool)
		out.Deleted = deletedAt != ""
		out.Destroyed = destroyed
	default:
		return Secret{}, &Error{Kind: Other, Op: op}
	}
	return out, nil
}

func (c *client) Versions(ctx context.Context, mount, path string) (History, error) {
	const op = "read the versions"
	s, err := c.api.Logical().ReadWithContext(ctx, mount+"/metadata/"+path)
	if err != nil {
		return History{}, classify(ctx, c.api, op, err)
	}
	if s == nil {
		return History{}, &Error{Kind: Other, Op: op, Status: 404}
	}
	bad := &Error{Kind: Other, Op: op}
	current, ok := number(s.Data["current_version"])
	if !ok {
		return History{}, bad
	}
	all, ok := s.Data["versions"].(map[string]any)
	if !ok {
		return History{}, bad
	}
	h := History{Current: current, Versions: make([]Version, 0, len(all))}
	now := time.Now()
	for k, raw := range all {
		m, _ := raw.(map[string]any)
		n, err := strconv.Atoi(k)
		created, cerr := time.Parse(time.RFC3339Nano, str(m["created_time"]))
		if m == nil || err != nil || cerr != nil {
			return History{}, bad
		}
		v := Version{Number: n, Created: created}
		v.Destroyed, _ = m["destroyed"].(bool)
		if del := str(m["deletion_time"]); del != "" {
			t, err := time.Parse(time.RFC3339Nano, del)
			if err != nil {
				return History{}, bad
			}
			v.Deleted = !t.After(now)
		}
		h.Versions = append(h.Versions, v)
	}
	slices.SortFunc(h.Versions, func(a, b Version) int { return b.Number - a.Number })
	return h, nil
}

// number gives v as an int when it is a json.Number with an integer.
func number(v any) (int, bool) {
	n, ok := v.(json.Number)
	if !ok {
		return 0, false
	}
	i, err := n.Int64()
	return int(i), err == nil
}

// str gives v when it is a string, else "".
func str(v any) string {
	s, _ := v.(string)
	return s
}

func (c *client) Write(ctx context.Context, mount, path string, data map[string]any, cas int) (int, error) {
	const op = "save the secret"
	s, err := c.api.Logical().WriteWithContext(ctx, mount+"/data/"+path,
		map[string]any{"data": data, "options": map[string]any{"cas": cas}})
	if err != nil {
		var be *Error
		if !errors.As(classify(ctx, c.api, op, err), &be) {
			be = &Error{Kind: Other, Op: op}
		}
		// The body is never read. A full write of a map with a cas option gets a 400 only for
		// the refused cas (checked on OpenBao 2.7.3), so a 400 is a conflict.
		if be.Status == http.StatusBadRequest {
			be.Kind = Conflict
		}
		return 0, be
	}
	if s == nil || s.Data == nil {
		return 0, &Error{Kind: Other, Op: op}
	}
	version, ok := s.Data["version"].(json.Number)
	if !ok {
		return 0, &Error{Kind: Other, Op: op}
	}
	n, err := version.Int64()
	if err != nil {
		return 0, &Error{Kind: Other, Op: op}
	}
	return int(n), nil
}

func (c *client) DeleteVersion(ctx context.Context, mount, path string, version int) error {
	return c.versionOp(ctx, "delete the version", "delete", mount, path, version)
}

func (c *client) UndeleteVersion(ctx context.Context, mount, path string, version int) error {
	return c.versionOp(ctx, "undelete the version", "undelete", mount, path, version)
}

func (c *client) DestroyVersion(ctx context.Context, mount, path string, version int) error {
	return c.versionOp(ctx, "destroy the version", "destroy", mount, path, version)
}

func (c *client) DeletePath(ctx context.Context, mount, path string) error {
	if _, err := c.api.Logical().DeleteWithContext(ctx, mount+"/metadata/"+path); err != nil {
		return classify(ctx, c.api, "delete the secret", err)
	}
	return nil
}

// versionOp sends {"versions": [version]} to <mount>/<endpoint>/<path>.
func (c *client) versionOp(ctx context.Context, op, endpoint, mount, path string, version int) error {
	_, err := c.api.Logical().WriteWithContext(ctx, mount+"/"+endpoint+"/"+path,
		map[string]any{"versions": []int{version}})
	if err != nil {
		return classify(ctx, c.api, op, err)
	}
	return nil
}
