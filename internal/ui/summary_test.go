package ui_test

import (
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/exp/teatest/v2"

	"github.com/audunru/lazybao/internal/bao"
	"github.com/audunru/lazybao/internal/ui"
)

// finalInner quits with key and returns the model inside the recorder.
func finalInner(t *testing.T, tm *teatest.TestModel, key tea.KeyPressMsg) tea.Model {
	t.Helper()
	tm.Send(key)
	r, ok := tm.FinalModel(t, teatest.WithFinalTimeout(time.Second)).(recorder)
	if !ok {
		t.Fatal("the final model is not the recorder")
	}
	return r.inner
}

func TestSummaryNoWrites(t *testing.T) {
	_, tm, f := openSecret(t, secrets(map[string]bao.Secret{"app/db": dbSecret}))
	f.waitFor(t, "password")
	final := finalInner(t, tm, keyQ)
	if s := ui.Summary(final, map[string]string{"secret/app/db": "hint"}); s != "" {
		t.Errorf("Summary = %q; want empty", s)
	}
	if s := ui.Summary(ui.Safe(final), nil); s != "" {
		t.Errorf("Summary of the safe model = %q; want empty", s)
	}
}

// saveFirst stages a new value of the first key of the open secret and saves it as version want.
func saveFirst(t *testing.T, tm *teatest.TestModel, f *frames, want string) {
	t.Helper()
	tm.Send(keyE)
	f.waitFor(t, "· edit")
	tm.Send(enter)
	f.waitFor(t, "enter stage")
	tm.Send(keyCtrlU)
	typeText(tm, "VAL-NEW-1")
	tm.Send(enter)
	f.waitFor(t, "· edit · 1 staged")
	tm.Send(keyS)
	f.waitFor(t, "Save version "+want+"?")
	tm.Send(keyY)
	f.waitFor(t, "saved version "+want)
}

func TestSummaryTwoWrites(t *testing.T) {
	types := bao.Secret{Version: 4, Data: map[string]any{"k": "VAL-K"}}
	_, tm, f := openSecret(t, secrets(map[string]bao.Secret{"app/db": dbSecret, "app/types": types}))
	f.waitFor(t, "password")
	saveFirst(t, tm, f, "2")
	tm.Send(keyH)
	f.waitFor(t, ">     * db")
	tm.Send(keyJ)
	f.waitFor(t, "secret/app/types")
	tm.Send(enter)
	f.waitFor(t, "version 4")
	saveFirst(t, tm, f, "5")
	tm.Send(keyH)
	f.waitFor(t, ">     * types")
	f.waitFor(t, "      * db")
	final := finalInner(t, tm, keyQ)
	hints := map[string]string{ //nolint:gosec // G101: paths and hint texts, not credentials.
		"secret/app/types": "Restart\x1b the app:\n<command>\n",
		"secret/app/other": "not written",
	}
	const want = "lazybao wrote these paths in this session:\n" +
		"  secret/app/db\n" +
		"  secret/app/types\n" +
		"    Restart the app:\n" +
		"    <command>\n"
	if s := ui.Summary(final, hints); s != want {
		t.Errorf("Summary = %q; want %q", s, want)
	}
	if s := ui.Summary(ui.Safe(final), hints); s != want {
		t.Errorf("Summary of the safe model = %q; want %q", s, want)
	}
}

func TestSummaryFailedSave(t *testing.T) {
	_, tm, f := openSave(t, map[string]any{"k": "VAL-1"}, "k", saveFails(&bao.Error{Kind: bao.Conflict, Status: 400}))
	tm.Send(keyS)
	f.waitFor(t, "Save version 2?")
	tm.Send(keyY)
	f.waitFor(t, "changed after you read version 1")
	tm.Send(ctrlC)
	f.waitFor(t, askQuitText)
	final := finalInner(t, tm, ctrlC)
	if s := ui.Summary(final, nil); s != "" {
		t.Errorf("Summary = %q; want empty", s)
	}
}
