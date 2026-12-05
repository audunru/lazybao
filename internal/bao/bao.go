// Package bao is the only package that talks to OpenBao. It wraps the official client behind
// Client, and returns only *Error for a failed request.
package bao

import (
	"context"
	"slices"
	"strings"
	"time"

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
// variables (BAO_ADDR, BAO_TOKEN, BAO_CACERT, ...; the client also reads the VAULT_* names).
func FromEnv() (Client, error) {
	return build(func(*api.Config) {}, nil)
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
