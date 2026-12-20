package ui

import "charm.land/bubbles/v2/key"

// The keys. The Update code matches them with key.Matches, and the help lists below show them, so
// a key and its help come from the same place.
var (
	keyDown      = key.NewBinding(key.WithKeys("j", "down"))
	keyUp        = key.NewBinding(key.WithKeys("k", "up"))
	keyEnter     = key.NewBinding(key.WithKeys("enter"))
	keyTab       = key.NewBinding(key.WithKeys("tab"))
	keyOpen      = key.NewBinding(key.WithKeys("enter", "l", "right"))
	keyClose     = key.NewBinding(key.WithKeys("h", "left"))
	keyBack      = key.NewBinding(key.WithKeys("h", "left", "esc"))
	keyEsc       = key.NewBinding(key.WithKeys("esc"))
	keyFilter    = key.NewBinding(key.WithKeys("/"))
	keyGoTo      = key.NewBinding(key.WithKeys("g"))
	keyFind      = key.NewBinding(key.WithKeys("f"))
	keyShow      = key.NewBinding(key.WithKeys("enter"))
	keyShowAll   = key.NewBinding(key.WithKeys("a"))
	keyCopy      = key.NewBinding(key.WithKeys("y"))
	keyEdit      = key.NewBinding(key.WithKeys("e"))
	keyVersions  = key.NewBinding(key.WithKeys("v"))
	keyDiff      = key.NewBinding(key.WithKeys("d"))
	keyNew       = key.NewBinding(key.WithKeys("n"))
	keyJSON      = key.NewBinding(key.WithKeys("J"))
	keySave      = key.NewBinding(key.WithKeys("s"))
	keyDelete    = key.NewBinding(key.WithKeys("d"))
	keyDeleteVer = key.NewBinding(key.WithKeys("D"))
	keyUndelete  = key.NewBinding(key.WithKeys("U"))
	keyDestroy   = key.NewBinding(key.WithKeys("X"))
	keyDiscard   = key.NewBinding(key.WithKeys("esc"))
	keyHelp      = key.NewBinding(key.WithKeys("?"))
	keyQuit      = key.NewBinding(key.WithKeys("q", "ctrl+c"))
	keyCtrlC     = key.NewBinding(key.WithKeys("ctrl+c"))
	keyEraseAll  = key.NewBinding(key.WithKeys("ctrl+u")) // textinput deletes the text before the cursor
	keyStageArea = key.NewBinding(key.WithKeys("ctrl+d")) // enter adds a line in the text area
	keyToArea    = key.NewBinding(key.WithKeys("ctrl+e"))
	keyCancel    = key.NewBinding(key.WithKeys("esc"))
	keyYes       = key.NewBinding(key.WithKeys("y"))
	// keyAny is only for the help of a question: every key that is not y is no.
	keyAny = key.NewBinding(key.WithKeys("any"))
)

// keyDeletePath is d in the tree: delete the secret at the cursor.
var keyDeletePath = withHelp(keyDelete, "d", "delete secret")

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
	retryHelp      = []key.Binding{withHelp(keyEnter, "enter", "retry"), withHelp(keyCtrlC, "ctrl+c", "quit")}
	treeShortHelp  = []key.Binding{
		withHelp(keyDown, "j/k", "move"), withHelp(keyOpen, "enter", "open"),
		withHelp(keyClose, "h", "close"), withHelp(keyFilter, "/", "filter"),
		withHelp(keyGoTo, "g", "go to path"), withHelp(keyHelp, "?", "more"), withHelp(keyQuit, "q", "quit"),
	}
	treeFullHelp = []key.Binding{
		withHelp(keyDown, "j/k", "move"), withHelp(keyOpen, "enter/l/→", "open"),
		withHelp(keyClose, "h/←", "close"), withHelp(keyFilter, "/", "filter"),
		withHelp(keyGoTo, "g", "go to path"), withHelp(keyFind, "f", "find key"), withHelp(keyNew, "n", "new secret"), keyDeletePath,
		withHelp(keyEsc, "esc", "clear filter"),
		withHelp(keyHelp, "?", "less"), withHelp(keyQuit, "q", "quit"),
	}
	filterHelp = []key.Binding{
		withHelp(keyEnter, "enter", "keep"), withHelp(keyEsc, "esc", "clear"),
		withHelp(keyEraseAll, "ctrl+u", "erase"), withHelp(keyCtrlC, "ctrl+c", "quit"),
	}
	goToHelp = []key.Binding{
		withHelp(keyEnter, "enter", "ok"), withHelp(keyTab, "tab", "use folder"), withHelp(keyEsc, "esc", "cancel"),
		withHelp(keyEraseAll, "ctrl+u", "erase"), withHelp(keyCtrlC, "ctrl+c", "quit"),
	}
	findHelp = []key.Binding{
		withHelp(keyEnter, "enter", "search"), withHelp(keyEsc, "esc", "cancel"),
		withHelp(keyEraseAll, "ctrl+u", "erase"), withHelp(keyCtrlC, "ctrl+c", "quit"),
	}
	// The result list of f.
	searchShortHelp = []key.Binding{
		withHelp(keyDown, "j/k", "move"), withHelp(keyOpen, "enter", "open"), withHelp(keyBack, "esc", "back"),
		withHelp(keyHelp, "?", "more"), withHelp(keyQuit, "q", "quit"),
	}
	searchFullHelp = []key.Binding{
		withHelp(keyDown, "j/k", "move"), withHelp(keyOpen, "enter/l/→", "open"),
		withHelp(keyBack, "h/←/esc", "back"), withHelp(keyHelp, "?", "less"), withHelp(keyQuit, "q", "quit"),
	}
	newPathHelp = []key.Binding{
		withHelp(keyEnter, "enter", "make"), withHelp(keyTab, "tab", "use folder"), withHelp(keyEsc, "esc", "cancel"),
		withHelp(keyEraseAll, "ctrl+u", "erase"), withHelp(keyCtrlC, "ctrl+c", "quit"),
	}
	secretShortHelp = []key.Binding{
		withHelp(keyShow, "enter", "show"), withHelp(keyShowAll, "a", "show all"), withHelp(keyCopy, "y", "copy"),
		// v is only in the full help: with it, the line is wider than 80 cells.
		withHelp(keyEdit, "e", "edit"), withHelp(keyBack, "h", "back"), withHelp(keyHelp, "?", "more"),
		withHelp(keyQuit, "q", "quit"),
	}
	secretFullHelp = []key.Binding{
		withHelp(keyDown, "j/k", "move"), withHelp(keyShow, "enter", "show"),
		withHelp(keyShowAll, "a", "show all"), withHelp(keyCopy, "y", "copy"), withHelp(keyEdit, "e", "edit"),
		withHelp(keyVersions, "v", "versions"), withHelp(keyDeleteVer, "D", "delete version"),
		withHelp(keyDestroy, "X", "destroy version"), withHelp(keyBack, "h/←/esc", "back"), withHelp(keyHelp, "?", "less"), withHelp(keyQuit, "q", "quit"),
	}
	// The version history: the list, and the view of one version.
	// e is "Create new version from" of the web UI.
	versionsShortHelp = []key.Binding{
		withHelp(keyShow, "enter", "view"), withHelp(keyDiff, "d", "diff"), withHelp(keyEdit, "e", "new version"),
		withHelp(keyBack, "h", "back"), withHelp(keyHelp, "?", "more"), withHelp(keyQuit, "q", "quit"),
	}
	versionsFullHelp = []key.Binding{
		withHelp(keyDown, "j/k", "move"), withHelp(keyShow, "enter", "view"), withHelp(keyDiff, "d", "diff"),
		withHelp(keyEdit, "e", "new version from it"), withHelp(keyDeleteVer, "D", "delete"),
		withHelp(keyUndelete, "U", "undelete"), withHelp(keyDestroy, "X", "destroy"),
		withHelp(keyBack, "h/←/esc", "back"), withHelp(keyHelp, "?", "less"), withHelp(keyQuit, "q", "quit"),
	}
	// a and y are only in the full help: with them, the line is wider than 80 cells.
	oldVersionShortHelp = []key.Binding{
		withHelp(keyShow, "enter", "show"), withHelp(keyDiff, "d", "diff"), withHelp(keyEdit, "e", "new version"),
		withHelp(keyBack, "h", "back"), withHelp(keyHelp, "?", "more"), withHelp(keyQuit, "q", "quit"),
	}
	oldVersionFullHelp = []key.Binding{
		withHelp(keyDown, "j/k", "move"), withHelp(keyShow, "enter", "show"), withHelp(keyShowAll, "a", "show all"),
		withHelp(keyCopy, "y", "copy"), withHelp(keyDiff, "d", "diff"), withHelp(keyEdit, "e", "new version from it"),
		withHelp(keyDeleteVer, "D", "delete"), withHelp(keyDestroy, "X", "destroy"),
		withHelp(keyBack, "h/←/esc", "back"), withHelp(keyHelp, "?", "less"), withHelp(keyQuit, "q", "quit"),
	}
	// The view of an old version that is deleted or destroyed. Its short help is noKeysShortHelp.
	oldGoneFullHelp = []key.Binding{
		withHelp(keyUndelete, "U", "undelete"), withHelp(keyDestroy, "X", "destroy"), withHelp(keyBack, "h/←/esc", "back"),
		withHelp(keyHelp, "?", "less"), withHelp(keyQuit, "q", "quit"),
	}
	diffShortHelp = []key.Binding{
		withHelp(keyShow, "enter", "show"), withHelp(keyBack, "h", "back"), withHelp(keyHelp, "?", "more"),
		withHelp(keyQuit, "q", "quit"),
	}
	diffFullHelp = []key.Binding{
		withHelp(keyDown, "j/k", "move"), withHelp(keyShow, "enter", "show"), withHelp(keyBack, "h/←/esc", "back"),
		withHelp(keyHelp, "?", "less"), withHelp(keyQuit, "q", "quit"),
	}
	// Edit mode. enter opens the editor of the value at the cursor.
	editShortHelp = []key.Binding{
		withHelp(keyEnter, "enter", "edit"), withHelp(keyNew, "n", "add key"), withHelp(keyJSON, "J", "json"),
		withHelp(keySave, "s", "save"), withHelp(keyDiscard, "esc", "discard"), withHelp(keyHelp, "?", "more"),
		withHelp(keyQuit, "q", "quit"),
	}
	editFullHelp = []key.Binding{
		withHelp(keyDown, "j/k", "move"), withHelp(keyEnter, "enter", "edit"), withHelp(keyNew, "n", "add key"),
		withHelp(keyJSON, "J", "json"), withHelp(keyDelete, "d", "delete/undo"), withHelp(keyShowAll, "a", "show all"), withHelp(keyCopy, "y", "copy"), withHelp(keySave, "s", "save"),
		withHelp(keyDiscard, "esc", "discard"), withHelp(keyClose, "h/←", "back"),
		withHelp(keyHelp, "?", "less"), withHelp(keyQuit, "q", "quit"),
	}
	// The editors of a value. The keys are typed, so each has one list.
	lineEditorHelp = []key.Binding{
		withHelp(keyEnter, "enter", "stage"), withHelp(keyToArea, "ctrl+e", "text area"),
		withHelp(keyEraseAll, "ctrl+u", "erase"), withHelp(keyCancel, "esc", "cancel"), withHelp(keyCtrlC, "ctrl+c", "quit"),
	}
	nameEditorHelp = []key.Binding{
		withHelp(keyEnter, "enter", "ok"), withHelp(keyEraseAll, "ctrl+u", "erase"), withHelp(keyCancel, "esc", "cancel"),
		withHelp(keyCtrlC, "ctrl+c", "quit"),
	}
	areaEditorHelp = []key.Binding{
		withHelp(keyStageArea, "ctrl+d", "stage"), withHelp(keyCancel, "esc", "cancel"), withHelp(keyCtrlC, "ctrl+c", "quit"),
	}
	// The field of destroy. The keys are typed, so it has one list.
	destroyHelp = []key.Binding{
		withHelp(keyEnter, "enter", "destroy"), withHelp(keyCancel, "esc", "cancel"),
		withHelp(keyEraseAll, "ctrl+u", "erase"), withHelp(keyCtrlC, "ctrl+c", "quit"),
	}
	// The field of d in the tree. The keys are typed, so it has one list.
	deletePathHelp = []key.Binding{
		withHelp(keyEnter, "enter", "delete"), withHelp(keyCancel, "esc", "cancel"),
		withHelp(keyEraseAll, "ctrl+u", "erase"), withHelp(keyCtrlC, "ctrl+c", "quit"),
	}
	// A question. Every key is an answer, so it has one list.
	askHelp = []key.Binding{withHelp(keyYes, "y", "yes"), withHelp(keyAny, "any other key:", "no")}
	// A secret without keys that e can edit.
	emptyShortHelp = []key.Binding{
		withHelp(keyEdit, "e", "edit"), withHelp(keyVersions, "v", "versions"), withHelp(keyBack, "h", "back"),
		withHelp(keyHelp, "?", "more"), withHelp(keyQuit, "q", "quit"),
	}
	emptyFullHelp = []key.Binding{
		withHelp(keyEdit, "e", "edit"), withHelp(keyVersions, "v", "versions"), withHelp(keyBack, "h/←/esc", "back"),
		withHelp(keyHelp, "?", "less"), withHelp(keyQuit, "q", "quit"),
	}
	// The secret without keys: loading, failed, deleted or destroyed.
	noKeysShortHelp = []key.Binding{withHelp(keyBack, "h", "back"), withHelp(keyQuit, "q", "quit")}
	noKeysFullHelp  = []key.Binding{
		withHelp(keyBack, "h/←/esc", "back"), withHelp(keyHelp, "?", "less"), withHelp(keyQuit, "q", "quit"),
	}
	// A deleted or destroyed current version: v opens the history.
	goneShortHelp = []key.Binding{
		withHelp(keyVersions, "v", "versions"), withHelp(keyBack, "h", "back"), withHelp(keyQuit, "q", "quit"),
	}
	goneFullHelp = []key.Binding{
		withHelp(keyVersions, "v", "versions"), withHelp(keyUndelete, "U", "undelete version"),
		withHelp(keyDestroy, "X", "destroy version"), withHelp(keyBack, "h/←/esc", "back"), withHelp(keyHelp, "?", "less"), withHelp(keyQuit, "q", "quit"),
	}
)
