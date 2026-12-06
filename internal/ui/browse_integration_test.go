//go:build integration

package ui_test

import (
	"testing"

	"github.com/charmbracelet/x/exp/teatest/v2"

	"github.com/audunru/lazybao/internal/bao"
	"github.com/audunru/lazybao/internal/integration"
	"github.com/audunru/lazybao/internal/integration/seed"
	"github.com/audunru/lazybao/internal/ui"
)

// startReal runs the UI against the test server with token, in a 100x40 window.
func startReal(t *testing.T, token string, opts ui.Options) (*teatest.TestModel, *frames) {
	t.Helper()
	integration.Setup(t)
	c, err := bao.New(bao.Config{Address: integration.Addr(), Token: token})
	if err != nil {
		integration.LogErr(t, err)
		t.Fatal("bao.New failed")
	}
	m, f := record(ui.New(c, opts))
	return teatest.NewTestModel(t, m, teatest.WithInitialTermSize(100, 40)), f
}

func TestBrowseRoot(t *testing.T) {
	tm, f := startReal(t, seed.RootToken, ui.Options{})
	f.waitFor(t, "secret/")
	tm.Send(enter)
	f.waitFor(t, "lazybao-test/")
	tm.Send(keyJ)
	tm.Send(enter)
	f.waitFor(t, "app/")
	f.waitFor(t, "other/")
	tm.Send(keyJ)
	tm.Send(enter)
	for _, s := range []string{"api/", "db", "types", "versioned"} {
		f.waitFor(t, s)
	}
	finish(t, tm, keyQ)
}

func TestBrowseNarrowMountFlag(t *testing.T) {
	tm, f := startReal(t, seed.NarrowToken, ui.Options{Mounts: []string{"secret"}})
	f.waitFor(t, "secret/")
	tm.Send(enter)
	f.waitFor(t, "permission denied · press g to open a path")
	finish(t, tm, keyQ)
}

func TestBrowseNarrowGoTo(t *testing.T) {
	tm, f := startReal(t, seed.NarrowToken, ui.Options{})
	f.waitFor(t, "secret/")
	goTo(tm, "secret/lazybao-test/app/")
	tm.Send(enter)
	for _, s := range []string{"api/", "db", "types", "versioned"} {
		f.waitFor(t, s)
	}
	finish(t, tm, keyQ)
}
