//go:build integration

package ui_test

import (
	"strings"
	"testing"

	"github.com/audunru/lazybao/internal/integration/seed"
	"github.com/audunru/lazybao/internal/ui"
)

func TestSummaryReal(t *testing.T) {
	for name, token := range editTokens {
		t.Run(name, func(t *testing.T) {
			path, _, tm, f := openEditCopy(t, token)
			tm.Send(keyE)
			f.waitFor(t, "· edit")
			moveDown(tm, rowsToMultiline+rowsToString)
			tm.Send(enter)
			f.waitFor(t, "edit string")
			tm.Send(keyCtrlU)
			typeText(tm, seed.EditValues()[0])
			tm.Send(enter)
			f.waitFor(t, "1 staged")
			tm.Send(keyS)
			f.waitFor(t, "Save version 2?")
			tm.Send(keyY)
			f.waitFor(t, "saved version 2")
			final := finalInner(t, tm, keyQ)
			key := "secret/" + path
			got := ui.Summary(final, map[string]string{key: "restart the app"})
			want := "lazybao wrote these paths in this session:\n  " + key + "\n    restart the app\n"
			if got != want {
				t.Errorf("Summary = %q; want %q", got, want)
			}
			if strings.Contains(got, seed.EditValues()[0]) {
				t.Error("the summary holds the new value")
			}
		})
	}
}
