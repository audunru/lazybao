//go:build integration

package integration

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/audunru/lazybao/internal/integration/seed"
)

type kvData struct {
	Data struct {
		Data map[string]any `json:"data"`
	} `json:"data"`
}

type kvMetadata struct {
	Data struct {
		CurrentVersion int `json:"current_version"`
	} `json:"data"`
}

type kvList struct {
	Data struct {
		Keys []string `json:"keys"`
	} `json:"data"`
}

func currentVersions(t *testing.T) map[string]int {
	t.Helper()
	root := newClient(seed.RootToken)
	out := map[string]int{}
	for _, s := range seed.Secrets() {
		var md kvMetadata
		if _, err := root.do(t.Context(), http.MethodGet, "secret/metadata/"+s.Path, nil, &md); err != nil {
			t.Fatal(err)
		}
		out[s.Path] = md.Data.CurrentVersion
	}
	return out
}

func TestSeedReadableByRoot(t *testing.T) {
	Setup(t)
	root := newClient(seed.RootToken)
	versions := currentVersions(t)
	for _, s := range seed.Secrets() {
		var got kvData
		if _, err := root.do(t.Context(), http.MethodGet, "secret/data/"+s.Path, nil, &got); err != nil {
			t.Fatal(err)
		}
		// Compare with %v, so that a mismatch message is the same for both sides.
		if want := s.Versions[len(s.Versions)-1]; fmt.Sprint(got.Data.Data) != fmt.Sprint(want) {
			t.Errorf("%s: the data is not the last seed version", s.Path)
		}
		if versions[s.Path] != len(s.Versions) {
			t.Errorf("%s: current_version = %d, want %d", s.Path, versions[s.Path], len(s.Versions))
		}
	}
}

func TestNarrowTokenReadsAndLists(t *testing.T) {
	Setup(t)
	narrow := newClient(seed.NarrowToken)
	if _, err := narrow.do(t.Context(), http.MethodGet, "secret/data/lazybao-test/app/db", nil, nil); err != nil {
		t.Errorf("read: %v", err)
	}
	var list kvList
	if _, err := narrow.do(t.Context(), http.MethodGet, "secret/metadata/lazybao-test/app/?list=true", nil, &list); err != nil {
		t.Fatalf("list: %v", err)
	}
	for _, k := range []string{"db", "api/"} {
		if !slices.Contains(list.Data.Keys, k) {
			t.Errorf("list keys %v do not contain %q", list.Data.Keys, k)
		}
	}
}

func TestNarrowTokenDenied(t *testing.T) {
	Setup(t)
	narrow := newClient(seed.NarrowToken)
	for _, tc := range []struct{ method, path string }{
		{http.MethodGet, "sys/mounts"},
		{http.MethodGet, "secret/data/lazybao-test/other/config"},
		{http.MethodPatch, "secret/data/lazybao-test/app/db"},
	} {
		status, err := narrow.do(t.Context(), tc.method, tc.path, map[string]any{"data": map[string]any{"k": "v"}}, nil)
		LogErr(t, err)
		if status != http.StatusForbidden {
			t.Errorf("%s %s: status %d, want 403", tc.method, tc.path, status)
		}
	}
}

func TestSeedIsIdempotent(t *testing.T) {
	Setup(t)
	before := currentVersions(t)
	if err := seedAll(t.Context()); err != nil {
		t.Fatal(err)
	}
	if after := currentVersions(t); fmt.Sprint(after) != fmt.Sprint(before) {
		t.Errorf("versions changed: %v, want %v", after, before)
	}
}

func TestSeedConcurrent(t *testing.T) {
	Setup(t)
	before := currentVersions(t)
	var wg sync.WaitGroup
	errs := make([]error, 2)
	for i := range errs {
		wg.Go(func() { errs[i] = seedAll(t.Context()) })
	}
	wg.Wait()
	for _, err := range errs {
		if err != nil {
			t.Error(err)
		}
	}
	if after := currentVersions(t); fmt.Sprint(after) != fmt.Sprint(before) {
		t.Errorf("versions changed: %v, want %v", after, before)
	}
}

func TestSeedErrorHasNoSecret(t *testing.T) {
	Setup(t)
	const bad = "lazybao-it-bad-0eaad2c92e88"
	err := seedAllWith(t.Context(), newClient(bad))
	if err == nil {
		t.Fatal("seeding with a bad token did not fail")
	}
	LogErr(t, err)
	msg := err.Error()
	if !strings.Contains(msg, "403") {
		t.Errorf("error %q has no status 403", msg)
	}
	if strings.Contains(msg, bad) {
		t.Error("the error contains the bad token")
	}
	for _, n := range seed.Needles() {
		if strings.Contains(msg, n.Value) {
			t.Errorf("the error contains the value of %s", n.Name)
		}
	}
}

func TestPingUnreachable(t *testing.T) {
	t.Setenv(seed.AddrEnv, "http://127.0.0.1:1")
	err := ping(context.Background())
	if err == nil || !strings.Contains(err.Error(), "make integration") {
		t.Fatalf("ping = %v, want an error that tells to run make integration", err)
	}
}
