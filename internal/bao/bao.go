// Package bao is the only package that talks to OpenBao. It wraps the official client behind
// Client, and returns only *Error for a failed request.
package bao

import (
	"context"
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
