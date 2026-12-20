//go:build integration

package bao_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"reflect"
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

// loginFromFile writes token to ~/.vault-token in a new home directory, starts the client with
// FromEnv and no BAO_TOKEN, and looks up the token.
func loginFromFile(t *testing.T, token string) (bao.TokenInfo, error) {
	t.Helper()
	integration.Setup(t)
	home := t.TempDir()
	if err := os.WriteFile(filepath.Join(home, ".vault-token"), []byte(token+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", home)
	t.Setenv("BAO_ADDR", integration.Addr())
	t.Setenv("BAO_TOKEN", "")
	t.Setenv("VAULT_TOKEN", "")
	c, err := bao.FromEnv()
	if err != nil {
		integration.LogErr(t, err)
		t.Fatal("bao.FromEnv failed")
	}
	info, err := c.LookupSelf(context.Background())
	integration.LogErr(t, err)
	return info, err
}

func TestLoginTokenFile(t *testing.T) {
	info, err := loginFromFile(t, seed.RootToken)
	if err != nil {
		t.Fatal("LookupSelf failed")
	}
	if !slices.Contains(info.Policies, "root") {
		t.Errorf("TokenInfo = %+v; want the root policy", info)
	}
}

func TestLoginTokenFileInvalid(t *testing.T) {
	_, err := loginFromFile(t, "lazybao-it-invalid")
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
	// The write tests can add edit/ at the same time.
	for _, k := range []string{"api/", "db", "types", "versioned"} {
		if !slices.Contains(keys, k) {
			t.Errorf("keys = %v; want %q in them", keys, k)
		}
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

func typesData(t *testing.T) map[string]any {
	t.Helper()
	for _, sec := range seed.Secrets() {
		if sec.Path == seed.Prefix+"/app/types" {
			return sec.Versions[0]
		}
	}
	t.Fatal("no types seed secret")
	return nil
}

// roundTrip encodes data as JSON and decodes it with UseNumber, as integration.Get does.
func roundTrip(t *testing.T, data map[string]any) map[string]any {
	t.Helper()
	b, err := json.Marshal(data)
	if err != nil {
		t.Fatal("encode the seed data")
	}
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.UseNumber()
	var out map[string]any
	if err := dec.Decode(&out); err != nil {
		t.Fatal("decode the seed data")
	}
	return out
}

func TestWriteBothTokens(t *testing.T) {
	for _, token := range []string{seed.RootToken, seed.NarrowToken} {
		path := integration.EditPath(t)
		data := typesData(t)
		if v := integration.Put(t, path, data); v != 1 {
			t.Fatalf("Put version = %d; want 1", v)
		}
		changed := map[string]any{}
		for k, v := range data {
			changed[k] = v
		}
		changed["string"] = seed.EditValues()[0]
		v, err := connect(t, token).Write(context.Background(), "secret", path, changed, 1)
		integration.LogErr(t, err)
		if err != nil || v != 2 {
			t.Fatalf("Write = %d, error %v; want 2, nil", v, err)
		}
		version, got := integration.Get(t, path)
		if version != 2 {
			t.Errorf("version = %d; want 2", version)
		}
		if got["string"] != seed.EditValues()[0] {
			t.Error(`"string" did not change`)
		}
		// Compare after a JSON round trip with UseNumber, as Get decodes.
		want := roundTrip(t, data)
		for k := range want {
			if k == "string" {
				continue
			}
			if !reflect.DeepEqual(got[k], want[k]) {
				t.Errorf("key %q changed", k)
			}
		}
		if len(got) != len(want) {
			t.Errorf("keys = %d; want %d", len(got), len(want))
		}
	}
}

func TestWriteConflictReal(t *testing.T) {
	path := integration.EditPath(t)
	integration.Put(t, path, map[string]any{"k": seed.EditValues()[1]})
	integration.Put(t, path, map[string]any{"k": seed.EditValues()[2]})
	_, err := connect(t, seed.RootToken).Write(context.Background(), "secret", path,
		map[string]any{"k": seed.EditValues()[3]}, 1)
	integration.LogErr(t, err)
	wantKind(t, err, bao.Conflict)
	if v, _ := integration.Get(t, path); v != 2 {
		t.Errorf("version = %d; want 2", v)
	}
}

// versionedData is the data of version n (from 1) of the versioned seed secret.
func versionedData(t *testing.T, n int) map[string]any {
	t.Helper()
	for _, sec := range seed.Secrets() {
		if sec.Path == seed.Prefix+"/app/versioned" {
			return sec.Versions[n-1]
		}
	}
	t.Fatal("no versioned seed secret")
	return nil
}

func TestVersionsBothTokens(t *testing.T) {
	for _, token := range []string{seed.RootToken, seed.NarrowToken} {
		h, err := connect(t, token).Versions(context.Background(), "secret", seed.Prefix+"/app/versioned")
		integration.LogErr(t, err)
		if err != nil {
			t.Fatal("Versions failed")
		}
		if h.Current != 3 || len(h.Versions) != 3 {
			t.Fatalf("current = %d, versions = %d; want 3 and 3", h.Current, len(h.Versions))
		}
		for i, v := range h.Versions {
			if v.Number != 3-i || v.Created.IsZero() || v.Deleted || v.Destroyed {
				t.Errorf("version %d = %+v", i, v)
			}
		}
	}
}

func TestVersionsDeletedAndDestroyed(t *testing.T) {
	path := integration.EditPath(t)
	for _, v := range seed.EditValues()[:3] {
		integration.Put(t, path, map[string]any{"k": v})
	}
	integration.DeleteVersion(t, path, 1)
	integration.DestroyVersion(t, path, 2)
	h, err := connect(t, seed.RootToken).Versions(context.Background(), "secret", path)
	integration.LogErr(t, err)
	if err != nil {
		t.Fatal("Versions failed")
	}
	if len(h.Versions) != 3 || !h.Versions[2].Deleted || !h.Versions[1].Destroyed ||
		h.Versions[0].Deleted || h.Versions[0].Destroyed {
		t.Errorf("history = %+v", h)
	}
}

func TestVersionsNarrowDenied(t *testing.T) {
	_, err := connect(t, seed.NarrowToken).Versions(context.Background(), "secret", seed.Prefix+"/other/config")
	integration.LogErr(t, err)
	wantKind(t, err, bao.Denied)
}

func TestReadVersion(t *testing.T) {
	for _, token := range []string{seed.RootToken, seed.NarrowToken} {
		s, err := connect(t, token).ReadVersion(context.Background(), "secret", seed.Prefix+"/app/versioned", 1)
		integration.LogErr(t, err)
		if err != nil {
			t.Fatal("ReadVersion failed")
		}
		if s.Version != 1 || !reflect.DeepEqual(s.Data, versionedData(t, 1)) {
			t.Error("ReadVersion did not give version 1 with its data")
		}
	}
}

func TestReadVersionDeleted(t *testing.T) {
	path := integration.EditPath(t)
	integration.Put(t, path, map[string]any{"k": seed.EditValues()[0]})
	integration.Put(t, path, map[string]any{"k": seed.EditValues()[1]})
	integration.DeleteVersion(t, path, 1)
	s, err := connect(t, seed.RootToken).ReadVersion(context.Background(), "secret", path, 1)
	integration.LogErr(t, err)
	if err != nil {
		t.Fatal("ReadVersion failed")
	}
	if s.Version != 1 || !s.Deleted || s.Data != nil {
		t.Errorf("version 1: Version %d, Deleted %v, has data %v", s.Version, s.Deleted, s.Data != nil)
	}
}

// readV1 reads version 1 of path with the root token.
func readV1(t *testing.T, c bao.Client, path string) bao.Secret {
	t.Helper()
	s, err := c.ReadVersion(context.Background(), "secret", path, 1)
	integration.LogErr(t, err)
	if err != nil {
		t.Fatal("ReadVersion failed")
	}
	return s
}

func TestVersionOpsRoot(t *testing.T) {
	path := integration.EditPath(t)
	integration.Put(t, path, map[string]any{"k": seed.EditValues()[0]})
	integration.Put(t, path, map[string]any{"k": seed.EditValues()[1]})
	c := connect(t, seed.RootToken)
	ctx := context.Background()
	err := c.DeleteVersion(ctx, "secret", path, 1)
	integration.LogErr(t, err)
	if s := readV1(t, c, path); err != nil || !s.Deleted || s.Data != nil {
		t.Fatalf("after DeleteVersion: error %v, Deleted %v", err != nil, s.Deleted)
	}
	err = c.UndeleteVersion(ctx, "secret", path, 1)
	integration.LogErr(t, err)
	if s := readV1(t, c, path); err != nil || s.Deleted || s.Data["k"] != seed.EditValues()[0] {
		t.Fatalf("after UndeleteVersion: error %v, Deleted %v, has the data %v", err != nil, s.Deleted,
			s.Data["k"] == seed.EditValues()[0])
	}
	err = c.DestroyVersion(ctx, "secret", path, 1)
	integration.LogErr(t, err)
	if s := readV1(t, c, path); err != nil || !s.Destroyed || s.Data != nil {
		t.Fatalf("after DestroyVersion: error %v, Destroyed %v", err != nil, s.Destroyed)
	}
}

func TestVersionOpsNarrowDenied(t *testing.T) {
	path := integration.EditPath(t)
	integration.Put(t, path, map[string]any{"k": seed.EditValues()[0]})
	c := connect(t, seed.NarrowToken)
	ctx := context.Background()
	for name, op := range map[string]func() error{
		"delete":   func() error { return c.DeleteVersion(ctx, "secret", path, 1) },
		"undelete": func() error { return c.UndeleteVersion(ctx, "secret", path, 1) },
		"destroy":  func() error { return c.DestroyVersion(ctx, "secret", path, 1) },
	} {
		t.Run(name, func(t *testing.T) {
			err := op()
			integration.LogErr(t, err)
			wantKind(t, err, bao.Denied)
		})
	}
	if s := readV1(t, connect(t, seed.RootToken), path); s.Deleted || s.Destroyed {
		t.Error("a denied action changed version 1")
	}
}

func TestDeletePathRoot(t *testing.T) {
	// The folder of path holds only path, so that its LIST shows the delete.
	folder := integration.EditPath(t) + "/"
	path := folder + "db"
	integration.Put(t, path, map[string]any{"k": seed.EditValues()[0]})
	integration.Put(t, path, map[string]any{"k": seed.EditValues()[1]})
	c := connect(t, seed.RootToken)
	ctx := context.Background()
	err := c.DeletePath(ctx, "secret", path)
	integration.LogErr(t, err)
	if err != nil {
		t.Fatal("DeletePath failed")
	}
	_, err = c.Versions(ctx, "secret", path)
	var be *bao.Error
	if !errors.As(err, &be) || be.Status != 404 {
		t.Errorf("Versions after DeletePath: %v; want status 404", err)
	}
	keys, err := c.List(ctx, "secret", folder)
	integration.LogErr(t, err)
	if err != nil || len(keys) != 0 {
		t.Errorf("List of the folder after DeletePath: error %v, %d keys; want none", err != nil, len(keys))
	}
}

func TestDeletePathNarrowDenied(t *testing.T) {
	path := integration.EditPath(t)
	integration.Put(t, path, map[string]any{"k": seed.EditValues()[0]})
	err := connect(t, seed.NarrowToken).DeletePath(context.Background(), "secret", path)
	integration.LogErr(t, err)
	wantKind(t, err, bao.Denied)
	if v, _ := integration.Get(t, path); v != 1 {
		t.Errorf("after a denied DeletePath: version %d; want 1", v)
	}
}
