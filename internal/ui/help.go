package ui

import (
	"slices"
	"strings"

	"charm.land/bubbles/v2/help"
	"charm.land/bubbles/v2/key"
	"charm.land/lipgloss/v2"
)

// helpSep is the separator between two help items; sepW is its width in cells.
const (
	helpSep = " · "
	sepW    = 3
)

// newHelp returns the help model: plain text, as the rest of the app. Its width stays 0, so that
// it never cuts a line itself: helpView decides the lines.
func newHelp() help.Model {
	h := help.New()
	h.Styles = help.Styles{}
	h.ShortSeparator = helpSep
	return h
}

// helpView renders the enabled bindings in at most maxLines lines of at most width cells. The
// items are packed into lines at item boundaries. When they need more lines, the last line ends
// in " …".
//
// help.Model can cut the short help itself, but it gives no "…" when 1 or 2 cells are left, and
// its full help is in columns, which drops keys on a narrow terminal. So help.Model renders each
// line, and the line breaks are made here.
func helpView(h help.Model, bs []key.Binding, width, maxLines int) string {
	bs = slices.DeleteFunc(slices.Clone(bs), func(b key.Binding) bool { return !b.Enabled() })
	maxLines = max(maxLines, 1)
	lines := pack(h, bs, width)
	var out []string
	if len(lines) <= maxLines {
		for _, l := range lines {
			out = append(out, h.ShortHelpView(l))
		}
	} else {
		for _, l := range lines[:maxLines-1] {
			out = append(out, h.ShortHelpView(l))
		}
		rest := slices.Concat(lines[maxLines-1:]...)
		out = append(out, h.ShortHelpView(pack(h, rest, width-2)[0])+" …")
	}
	for i, l := range out {
		out[i] = cut(l, width)
	}
	return strings.Join(out, "\n")
}

// pack splits bs into lines of at most width cells. An item that does not fit on an empty line
// gets a line of its own.
func pack(h help.Model, bs []key.Binding, width int) [][]key.Binding {
	var lines [][]key.Binding
	var line []key.Binding
	used := 0
	for _, b := range bs {
		w := lipgloss.Width(h.ShortHelpView([]key.Binding{b}))
		if len(line) > 0 && used+sepW+w > width {
			lines, line, used = append(lines, line), nil, 0
		}
		if len(line) > 0 {
			used += sepW
		}
		line, used = append(line, b), used+w
	}
	return append(lines, line)
}
