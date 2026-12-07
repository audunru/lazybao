//go:build integration

package ui_test

import (
	"encoding/json"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/audunru/lazybao/internal/integration"
	"github.com/audunru/lazybao/internal/integration/seed"
	"github.com/audunru/lazybao/internal/ui"
)

func TestJSONNewPathOneVersion(t *testing.T) {
	for name, token := range editTokens {
		t.Run(name, func(t *testing.T) {
			path := integration.EditPath(t)
			tm, f := startReal(t, token, ui.Options{})
			f.waitFor(t, "secret/")
			newPath(tm, "secret/"+path)
			tm.Send(enter)
			f.waitFor(t, "new secret · edit · 0 staged")
			tm.Send(keyShiftJ)
			f.waitFor(t, "edit as JSON")
			// The text area has "{}" with the cursor at the end.
			tm.Send(tea.KeyPressMsg{Code: tea.KeyBackspace})
			tm.Send(tea.KeyPressMsg{Code: tea.KeyBackspace})
			want := map[string]any{
				"a": seed.EditValues()[0],
				"b": seed.EditValues()[1],
				"n": json.Number("42"),
				"o": map[string]any{"c": seed.EditValues()[2]},
			}
			text, err := json.Marshal(want)
			if err != nil {
				t.Fatal("cannot marshal the object")
			}
			tm.Send(tea.PasteMsg{Content: string(text)})
			tm.Send(keyCtrlD)
			f.waitGone(t, "edit as JSON")
			f.waitFor(t, "4 staged")
			tm.Send(keyS)
			f.waitFor(t, "Save version 1?")
			tm.Send(keyY)
			f.waitFor(t, "saved version 1")
			finish(t, tm, keyQ)
			checkSaved(t, path, 1, want)
		})
	}
}
