package ui

import (
	"maps"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"
)

// writtenKey is the key of a secret in the written set and in the hint file: "<mount>/<path>".
func writtenKey(mount, path string) string { return mount + "/" + path }

// Summary returns the text to print after the program ends: the paths that a save wrote in this
// session, sorted, each with its text from hints. It holds no values. It is "" when nothing was
// written, and after a crash.
func Summary(final tea.Model, hints map[string]string) string {
	if s, ok := final.(safeModel); ok {
		if s.crash.get() != nil {
			return ""
		}
		final = s.inner
	}
	m, ok := final.(model)
	if !ok || len(m.written) == 0 {
		return ""
	}
	paths := slices.Sorted(maps.Keys(m.written))
	var b strings.Builder
	b.WriteString("lazybao wrote these paths in this session:\n")
	for _, p := range paths {
		b.WriteString("  " + clean(p) + "\n")
		hint, ok := hints[p]
		if !ok {
			continue
		}
		for line := range strings.Lines(cleanValue(hint)) {
			b.WriteString("    " + strings.TrimSuffix(line, "\n") + "\n")
		}
	}
	return b.String()
}
