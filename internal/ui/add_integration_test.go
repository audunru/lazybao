//go:build integration

package ui_test

import (
	"maps"
	"testing"

	"github.com/audunru/lazybao/internal/integration/seed"
)

func TestAddTwoKeysOneVersion(t *testing.T) {
	for name, token := range editTokens {
		t.Run(name, func(t *testing.T) {
			path, data, tm, f := openEditCopy(t, token)
			tm.Send(keyE)
			f.waitFor(t, "· edit")
			addKey(t, tm, f, "added-a", seed.EditValues()[0])
			addKey(t, tm, f, "added-b", seed.EditValues()[1])
			f.waitFor(t, "2 staged")
			tm.Send(keyS)
			f.waitFor(t, "Save version 2?")
			tm.Send(keyY)
			f.waitFor(t, "saved version 2")
			finish(t, tm, keyQ)
			// Version 2 has the keys of version 1 as they were, and the two added keys.
			want := maps.Clone(data)
			want["added-a"], want["added-b"] = seed.EditValues()[0], seed.EditValues()[1]
			checkSaved(t, path, 2, want)
		})
	}
}
