//go:build integration

package ui_test

import (
	"maps"
	"testing"

	"github.com/audunru/lazybao/internal/integration"
	"github.com/audunru/lazybao/internal/integration/seed"
)

// rowsToNumber is the row of number in the types secret: array, boolean, multiline, null, number.
const rowsToNumber = 4

func TestDeleteAndChangeOneVersion(t *testing.T) {
	for name, token := range editTokens {
		t.Run(name, func(t *testing.T) {
			path, data, tm, f := openEditCopy(t, token)
			tm.Send(keyE)
			f.waitFor(t, "· edit")
			moveDown(tm, rowsToNumber)
			tm.Send(keyD)
			f.waitFor(t, "> - number")
			moveDown(tm, 2)
			tm.Send(enter)
			f.waitFor(t, "edit string")
			tm.Send(keyCtrlU)
			typeText(tm, seed.EditValues()[0])
			tm.Send(enter)
			f.waitFor(t, "2 staged")
			tm.Send(keyS)
			f.waitFor(t, "deleted  number")
			tm.Send(keyY)
			f.waitFor(t, "saved version 2")
			finish(t, tm, keyQ)
			want := maps.Clone(data)
			delete(want, "number")
			checkSaved(t, path, 2, want, "string")
			old := integration.GetVersion(t, path, 1)
			if got, ok := old["number"]; !ok || !sameJSON(got, data["number"]) {
				t.Error("version 1 does not have the deleted key number with its old value")
			}
		})
	}
}
