//go:build integration

package bao_test

import (
	"context"
	"errors"
	"fmt"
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

func connect(t *testing.T, token string) bao.Client {
	t.Helper()
	integration.Setup(t)
	c, err := bao.New(bao.Config{Address: integration.Addr(), Token: token})
	if err != nil {
		integration.LogErr(t, err)
		t.Fatal("bao.New failed")
	}
	return c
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

func TestListMountsRootAndNarrow(t *testing.T) {
	for _, token := range []string{seed.RootToken, seed.NarrowToken} {
		mounts, err := connect(t, token).ListMounts(context.Background())
		integration.LogErr(t, err)
		if err != nil {
			t.Fatal("ListMounts failed")
		}
		if !slices.Contains(mounts, "secret") {
			t.Errorf("mounts = %v; want secret in them", mounts)
		}
	}
}

func TestListRoot(t *testing.T) {
	c := connect(t, seed.RootToken)
	keys, err := c.List(context.Background(), "secret", "lazybao-test/")
	integration.LogErr(t, err)
	if err != nil {
		t.Fatal("List failed")
	}
	if !slices.Equal(keys, []string{"app/", "other/"}) {
		t.Errorf("keys = %v", keys)
	}
	keys, err = c.List(context.Background(), "secret", "lazybao-test/nothere/")
	integration.LogErr(t, err)
	if err != nil || keys != nil {
		t.Errorf("List of a missing path = %v, %v; want nil, nil", keys, err)
	}
}

func TestListNarrow(t *testing.T) {
	c := connect(t, seed.NarrowToken)
	keys, err := c.List(context.Background(), "secret", "lazybao-test/app/")
	integration.LogErr(t, err)
	if err != nil {
		t.Fatal("List failed")
	}
	if !slices.Equal(keys, []string{"api/", "db", "types", "versioned"}) {
		t.Errorf("keys = %v", keys)
	}
	for _, path := range []string{"", "lazybao-test/"} {
		_, err = c.List(context.Background(), "secret", path)
		integration.LogErr(t, err)
		wantKind(t, err, bao.Denied)
	}
}

func TestReadTypes(t *testing.T) {
	c := connect(t, seed.RootToken)
	path := seed.Prefix + "/app/types"
	s, err := c.Read(context.Background(), "secret", path)
	integration.LogErr(t, err)
	if err != nil {
		t.Fatal("Read failed")
	}
	if s.Version != 1 {
		t.Errorf("Version = %d; want 1", s.Version)
	}
	for _, sec := range seed.Secrets() {
		if sec.Path != path {
			continue
		}
		for k := range sec.Versions[0] {
			if _, ok := s.Data[k]; !ok {
				t.Errorf("Data has no key %q", k)
			}
		}
	}
	if fmt.Sprint(s.Data["number"]) != "314159.265358" {
		t.Error(`Data["number"] does not read as 314159.265358`)
	}
}

func TestReadNarrow(t *testing.T) {
	c := connect(t, seed.NarrowToken)
	s, err := c.Read(context.Background(), "secret", seed.Prefix+"/app/db")
	integration.LogErr(t, err)
	if err != nil {
		t.Fatal("Read failed")
	}
	if s.Version != 1 || len(s.Data) != 2 {
		t.Errorf("Version = %d, keys = %d; want 1 and 2", s.Version, len(s.Data))
	}
}

func TestReadNarrowDenied(t *testing.T) {
	c := connect(t, seed.NarrowToken)
	_, err := c.Read(context.Background(), "secret", seed.Prefix+"/other/config")
	integration.LogErr(t, err)
	wantKind(t, err, bao.Denied)
}
