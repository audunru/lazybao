//go:build integration

package ui_test

import (
	"testing"

	"github.com/audunru/lazybao/internal/integration/seed"
	"github.com/audunru/lazybao/internal/ui"
)

// Other tests write secrets under the app folder while these run, so these tests check no counters
// and do not wait for the end of the walk. No key name that the seed or a test writes contains
// "user" or "token", except the ones that the tests find.

func TestSearchReal(t *testing.T) {
	tm, f := startReal(t, seed.RootToken, ui.Options{})
	f.waitFor(t, "secret/")
	goTo(tm, "secret/"+seed.Prefix+"/app/")
	tm.Send(enter)
	f.waitFor(t, "▾ app/")
	tm.Send(keyF)
	f.waitFor(t, "find in secret/"+seed.Prefix+"/app/")
	typeText(tm, "user")
	tm.Send(enter)
	f.waitFor(t, "> db")
	tm.Send(enter)
	// password sorts first, so the cursor is on username only when the search put it there.
	f.waitFor(t, "> username")
	finish(t, tm, keyQ)
}

func TestSearchNarrowToken(t *testing.T) {
	tm, f := startReal(t, seed.NarrowToken, ui.Options{})
	f.waitFor(t, "secret/")
	tm.Send(keyF)
	typeText(tm, "token")
	tm.Send(enter)
	f.waitFor(t, "cannot search secret/: permission denied")
	goTo(tm, "secret/"+seed.Prefix+"/app/")
	tm.Send(enter)
	f.waitFor(t, "▾ app/")
	tm.Send(keyF)
	typeText(tm, "token")
	tm.Send(enter)
	f.waitFor(t, "> api/v2/token")
	finish(t, tm, keyQ)
}
