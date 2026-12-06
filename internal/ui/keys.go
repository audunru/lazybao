package ui

import "charm.land/bubbles/v2/key"

// The keys. The Update code matches them with key.Matches, and the help lists below show them, so
// a key and its help come from the same place.
var (
	keyDown     = key.NewBinding(key.WithKeys("j", "down"))
	keyUp       = key.NewBinding(key.WithKeys("k", "up"))
	keyEnter    = key.NewBinding(key.WithKeys("enter"))
	keyOpen     = key.NewBinding(key.WithKeys("enter", "l", "right"))
	keyClose    = key.NewBinding(key.WithKeys("h", "left"))
	keyBack     = key.NewBinding(key.WithKeys("h", "left", "esc"))
	keyEsc      = key.NewBinding(key.WithKeys("esc"))
	keyFilter   = key.NewBinding(key.WithKeys("/"))
	keyGoTo     = key.NewBinding(key.WithKeys("g"))
	keyShow     = key.NewBinding(key.WithKeys("enter"))
	keyShowAll  = key.NewBinding(key.WithKeys("a"))
	keyCopy     = key.NewBinding(key.WithKeys("y"))
	keyEdit     = key.NewBinding(key.WithKeys("e"))
	keySave     = key.NewBinding(key.WithKeys("s"))
	keyDiscard  = key.NewBinding(key.WithKeys("esc"))
	keyHelp     = key.NewBinding(key.WithKeys("?"))
	keyQuit     = key.NewBinding(key.WithKeys("q", "ctrl+c"))
	keyCtrlC    = key.NewBinding(key.WithKeys("ctrl+c"))
	keyEraseAll = key.NewBinding(key.WithKeys("ctrl+u")) // textinput deletes the text before the cursor
)

// withHelp is b with the help text k and desc.
func withHelp(b key.Binding, k, desc string) key.Binding {
	b.SetHelp(k, desc)
	return b
}

// The help of each screen. The short list is the help line; the full list is the help after ?.
// While an input has focus, ? is typed, so those screens have one list.
var (
	connectingHelp = []key.Binding{withHelp(keyCtrlC, "ctrl+c", "quit")}
	loginHelp      = []key.Binding{withHelp(keyEnter, "enter", "log in"), withHelp(keyCtrlC, "ctrl+c", "quit")}
	treeShortHelp  = []key.Binding{
		withHelp(keyDown, "j/k", "move"), withHelp(keyOpen, "enter", "open"),
		withHelp(keyClose, "h", "close"), withHelp(keyFilter, "/", "filter"),
		withHelp(keyGoTo, "g", "go to path"), withHelp(keyHelp, "?", "more"), withHelp(keyQuit, "q", "quit"),
	}
	treeFullHelp = []key.Binding{
		withHelp(keyDown, "j/k", "move"), withHelp(keyOpen, "enter/l/→", "open"),
		withHelp(keyClose, "h/←", "close"), withHelp(keyFilter, "/", "filter"),
		withHelp(keyGoTo, "g", "go to path"), withHelp(keyEsc, "esc", "clear filter"),
		withHelp(keyHelp, "?", "less"), withHelp(keyQuit, "q", "quit"),
	}
	filterHelp = []key.Binding{
		withHelp(keyEnter, "enter", "keep"), withHelp(keyEsc, "esc", "clear"),
		withHelp(keyEraseAll, "ctrl+u", "erase"), withHelp(keyCtrlC, "ctrl+c", "quit"),
	}
	goToHelp = []key.Binding{
		withHelp(keyEnter, "enter", "ok"), withHelp(keyEsc, "esc", "cancel"),
		withHelp(keyEraseAll, "ctrl+u", "erase"), withHelp(keyCtrlC, "ctrl+c", "quit"),
	}
	secretShortHelp = []key.Binding{
		withHelp(keyShow, "enter", "show"), withHelp(keyShowAll, "a", "show all"), withHelp(keyCopy, "y", "copy"),
		withHelp(keyEdit, "e", "edit"), withHelp(keyBack, "h", "back"), withHelp(keyHelp, "?", "more"),
		withHelp(keyQuit, "q", "quit"),
	}
	secretFullHelp = []key.Binding{
		withHelp(keyDown, "j/k", "move"), withHelp(keyShow, "enter", "show"),
		withHelp(keyShowAll, "a", "show all"), withHelp(keyCopy, "y", "copy"), withHelp(keyEdit, "e", "edit"),
		withHelp(keyBack, "h/←/esc", "back"), withHelp(keyHelp, "?", "less"), withHelp(keyQuit, "q", "quit"),
	}
	// Edit mode. enter opens the editor of the value at the cursor.
	editShortHelp = []key.Binding{
		withHelp(keyEnter, "enter", "edit"), withHelp(keySave, "s", "save"), withHelp(keyDiscard, "esc", "discard"),
		withHelp(keyHelp, "?", "more"), withHelp(keyQuit, "q", "quit"),
	}
	editFullHelp = []key.Binding{
		withHelp(keyDown, "j/k", "move"), withHelp(keyEnter, "enter", "edit"),
		withHelp(keyShowAll, "a", "show all"), withHelp(keyCopy, "y", "copy"), withHelp(keySave, "s", "save"),
		withHelp(keyDiscard, "esc", "discard"), withHelp(keyClose, "h/←", "back"),
		withHelp(keyHelp, "?", "less"), withHelp(keyQuit, "q", "quit"),
	}
	// The secret without keys: loading, failed, deleted, destroyed or empty.
	noKeysShortHelp = []key.Binding{withHelp(keyBack, "h", "back"), withHelp(keyQuit, "q", "quit")}
	noKeysFullHelp  = []key.Binding{
		withHelp(keyBack, "h/←/esc", "back"), withHelp(keyHelp, "?", "less"), withHelp(keyQuit, "q", "quit"),
	}
)
