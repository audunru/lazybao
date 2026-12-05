//go:build integration

package bao_test

import (
	"context"
	"errors"
	"net"
	"slices"
	"testing"

	"github.com/audunru/lazybao/internal/bao"
	"github.com/audunru/lazybao/internal/integration"
	"github.com/audunru/lazybao/internal/integration/seed"
)

func login(t *testing.T, addr, token string) (bao.TokenInfo, error) {
	t.Helper()
	integration.Setup(t)
	c, err := bao.New(bao.Config{Address: addr, Token: token})
	if err != nil {
		integration.LogErr(t, err)
		t.Fatal("bao.New failed")
	}
	info, err := c.LookupSelf(context.Background())
	integration.LogErr(t, err)
	return info, err
}

func wantKind(t *testing.T, err error, kind bao.Kind) {
	t.Helper()
	var be *bao.Error
	if !errors.As(err, &be) || be.Kind != kind {
		t.Fatalf("error = %v; want a *bao.Error of kind %v", err, kind)
	}
}

func TestLoginRoot(t *testing.T) {
	info, err := login(t, integration.Addr(), seed.RootToken)
	if err != nil {
		t.Fatal("LookupSelf failed")
	}
	if !slices.Contains(info.Policies, "root") || !info.NoExpiry {
		t.Errorf("TokenInfo = %+v; want the root policy and no expiry", info)
	}
}

func TestLoginNarrow(t *testing.T) {
	info, err := login(t, integration.Addr(), seed.NarrowToken)
	if err != nil {
		t.Fatal("LookupSelf failed")
	}
	if !slices.Contains(info.Policies, seed.NarrowPolicy) || info.NoExpiry || info.TTL <= 0 {
		t.Errorf("TokenInfo = %+v; want the narrow policy and a TTL", info)
	}
}

func TestLoginInvalidToken(t *testing.T) {
	_, err := login(t, integration.Addr(), "lazybao-it-invalid")
	wantKind(t, err, bao.Denied)
}

func TestLoginUnreachable(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := "http://" + l.Addr().String()
	_ = l.Close()
	_, err = login(t, addr, seed.RootToken)
	wantKind(t, err, bao.Unreachable)
}
