package ui

import (
	"testing"

	"github.com/audunru/lazybao/internal/bao"
)

// tokenStub has a token. The tests send the results of its calls by hand.
type tokenStub struct{ bao.Client }

func (tokenStub) HasToken() bool { return true }

const oneWritten = "lazybao wrote these paths in this session:\n  secret/a\n"

// TestSummaryKeepsWritesOverNewLogin checks that a new login, which makes browse again, keeps the
// written paths and their marks.
func TestSummaryKeepsWritesOverNewLogin(t *testing.T) {
	login := lookupMsg{info: bao.TokenInfo{NoExpiry: true}}
	tm, _ := newModel(tokenStub{}, Options{Mounts: []string{"secret"}}, realClock{}).Update(login)
	m := tm.(model)
	m.browse.written[writtenKey("secret", "a")] = true
	tm, _ = m.Update(login)
	m = tm.(model)
	if m.gen != 2 {
		t.Fatalf("gen = %d; want 2 logins", m.gen)
	}
	if !m.browse.written["secret/a"] {
		t.Error("the new browse does not have the written path")
	}
	if s := Summary(m, nil); s != oneWritten {
		t.Errorf("Summary = %q; want %q", s, oneWritten)
	}
}

func TestSummaryAfterCrash(t *testing.T) {
	m := newModel(tokenStub{}, Options{}, realClock{}).(model)
	m.written["secret/a"] = true
	s := Safe(m).(safeModel)
	if got := Summary(s, nil); got != oneWritten {
		t.Fatalf("Summary before the crash = %q; want %q", got, oneWritten)
	}
	s.crash.record()
	if got := Summary(s, nil); got != "" {
		t.Errorf("Summary after the crash = %q; want empty", got)
	}
}

func TestRowLineMarksWritten(t *testing.T) {
	tr := newTree([]string{"secret"})
	mount := tr.mounts[0]
	db := mount.add("db", false)
	app := mount.add("app/", false)
	written := map[string]bool{"secret/db": true, "secret/app/": true}
	if got, want := rowLine(row{n: db, depth: 1}, false, treeFocus, written), "    * db"; got != want {
		t.Errorf("written secret: %q; want %q", got, want)
	}
	if got, want := rowLine(row{n: app, depth: 1}, false, treeFocus, written), "    ▸ app/"; got != want {
		t.Errorf("folder: %q; want %q", got, want)
	}
	if got, want := rowLine(row{n: db, depth: 1}, false, treeFocus, nil), "      db"; got != want {
		t.Errorf("not written: %q; want %q", got, want)
	}
}
