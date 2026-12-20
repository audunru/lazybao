package ui

import (
	"errors"
	"slices"
	"strconv"
	"strings"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"

	"github.com/audunru/lazybao/internal/bao"
)

// search is the key-name search of f (#19): the secrets under a folder that have a key name that
// contains the query, in any case. It never searches in values.
//
// Deviation from the web UI: the OpenBao web UI has no search across paths, only the filter of one
// list, so this design comes from the terminal. The search starts at the folder of the cursor, not
// always at the mount root: a narrow token can often LIST a folder deep in the mount, but not the
// root. KV v2 has no endpoint that gives the key names without the values, so the search reads
// each secret, one request at a time. The values stay in the request command (see searchStep).
type search struct {
	mount string
	root  string // the start folder: "" or a path that ends in "/"
	query string
	hits  []hit
	// cursor and offset are the row of the cursor and the first visible row of the list.
	cursor, offset int
	// todo holds the steps of the walk that wait, depth first.
	todo    []step
	running bool
	// read is the number of secrets that were read, failed the number of LISTs and reads that
	// failed.
	read, failed int
}

// step is one request of the walk: the LIST of a folder or the read of a secret. folder is
// explicit, because the mount root is the path "", which has no trailing "/".
type step struct {
	path   string
	folder bool
}

// hit is a secret with a key name that matches: path inside the mount, and the key names that
// match, sorted.
type hit struct {
	path string
	keys []string
}

// searchMsg is the result of a step. keys is the LIST result for a folder, and the key names that
// match for a secret. gen is the login, seq the search (browse.finds).
type searchMsg struct {
	gen, seq int
	step     step
	keys     []string
	err      error
}

// matchKeys gives the key names of data that contain query, in any case, sorted.
func matchKeys(data map[string]any, query string) []string {
	q := strings.ToLower(query)
	var out []string
	for k := range data {
		if strings.Contains(strings.ToLower(k), q) {
			out = append(out, k)
		}
	}
	slices.Sort(out)
	return out
}

// openFind opens the input of f for a search under the folder of the cursor.
func (b browse) openFind() (browse, tea.Cmd) {
	n := b.folderNode()
	if n == nil {
		b.treeNote = "no folder to search"
		return b, nil
	}
	// A result of an earlier search is dropped.
	b.finds++
	b.finding = true
	b.find = &search{mount: n.mount, root: n.path}
	b.sizeTreeInputs()
	b.findIn.SetValue("")
	b.scroll()
	return b, b.findIn.Focus()
}

// findKey handles a key while the input of f has focus. Every key goes to the input, except enter
// (search) and esc (close).
func (b browse) findKey(msg tea.KeyPressMsg) (browse, tea.Cmd) {
	switch {
	case key.Matches(msg, keyEnter):
		return b.startSearch()
	case key.Matches(msg, keyEsc):
		b.finding, b.find = false, nil
		b.findIn.Blur()
		b.scroll()
		return b, nil
	}
	return b.findInput(msg)
}

func (b browse) findInput(msg tea.Msg) (browse, tea.Cmd) {
	b.sizeTreeInputs()
	var cmd tea.Cmd
	b.findIn, cmd = b.findIn.Update(msg)
	return b, cmd
}

// startSearch starts the walk with the typed text. An empty input does nothing.
func (b browse) startSearch() (browse, tea.Cmd) {
	q := b.findIn.Value()
	if q == "" {
		return b, nil
	}
	b.finding = false
	b.findIn.Blur()
	s := b.find
	s.query, s.running, s.todo = q, true, []step{{path: s.root, folder: true}}
	b.scroll()
	return b.searchStep()
}

// searchStep starts the next step of the walk, or ends the walk when no step is left.
//
// Update takes the step from todo, and the command captures only values, so that it shares no
// state with Update. For a secret, the command calls Read and returns only the key names that
// match: the secret and its values never leave the command, so no value gets into a message, the
// model or a view.
func (b browse) searchStep() (browse, tea.Cmd) {
	s := b.find
	if len(s.todo) == 0 {
		s.running = false
		return b, nil
	}
	st := s.todo[0]
	s.todo = s.todo[1:]
	c, ctx, gen, seq, mount, q := b.client, b.ctx, b.gen, b.finds, s.mount, s.query
	if st.folder {
		return b, func() tea.Msg {
			keys, err := c.List(ctx, mount, st.path)
			return searchMsg{gen: gen, seq: seq, step: st, keys: keys, err: err}
		}
	}
	return b, func() tea.Msg {
		sec, err := c.Read(ctx, mount, st.path)
		return searchMsg{gen: gen, seq: seq, step: st, keys: matchKeys(sec.Data, q), err: err}
	}
}

// searchDone stores the result of a step and starts the next one. A failed LIST of the start
// folder ends the search with a note in the tree. Any other failure is skipped and counted; a read
// that gives 404 (the secret went after the LIST) is only skipped.
func (b browse) searchDone(msg searchMsg) (browse, tea.Cmd) {
	s := b.find
	if msg.gen != b.gen || msg.seq != b.finds || s == nil || !s.running {
		return b, nil
	}
	var be *bao.Error
	switch {
	case msg.err != nil && msg.step.folder && msg.step.path == s.root:
		b.find = nil
		b.treeNote = "cannot search " + clean(writtenKey(s.mount, s.root)) + ": " + kindText(msg.err)
		b.scroll()
		return b, nil
	case errors.As(msg.err, &be) && be.Status == 404:
	case msg.err != nil:
		s.failed++
	case msg.step.folder:
		next := make([]step, 0, len(msg.keys)+len(s.todo))
		for _, k := range msg.keys {
			next = append(next, step{path: msg.step.path + k, folder: strings.HasSuffix(k, "/")})
		}
		s.todo = append(next, s.todo...)
	default:
		s.read++
		// Depth first over the sorted LIST keys gives the hits in the order of their paths.
		if len(msg.keys) > 0 {
			s.hits = append(s.hits, hit{path: msg.step.path, keys: msg.keys})
		}
	}
	return b.searchStep()
}

// searchKey handles a key in the result list.
func (b browse) searchKey(msg tea.KeyPressMsg) (browse, tea.Cmd) {
	s := b.find
	switch {
	case key.Matches(msg, keyBack):
		// The result of a request that runs is dropped: find is nil, and a new f counts a new search.
		b.find = nil
		b.scroll()
		return b, nil
	case len(s.hits) == 0:
		return b, nil
	case key.Matches(msg, keyDown):
		s.cursor = min(s.cursor+1, len(s.hits)-1)
	case key.Matches(msg, keyUp):
		s.cursor = max(s.cursor-1, 0)
	case key.Matches(msg, keyOpen):
		h := s.hits[s.cursor]
		return b.openAt(s.mount, h.path, h.keys[0])
	}
	s.scroll(b.window())
	return b, nil
}

// scroll keeps the cursor in the window of the list.
func (s *search) scroll(window int) {
	s.offset = max(min(s.offset, s.cursor), s.cursor-window+1, 0)
}

// searchView gives the rows of the left panel, its title and the text of the right panel for the
// result list, in a right panel width cells wide and a list height rows high. It shows key names
// and paths, never values.
func (b browse) searchView(width, height int) (left []string, title, right string) {
	s := b.find
	top := max(min(s.offset, s.cursor), s.cursor-height+1, 0)
	for i := top; i < len(s.hits) && i < top+height; i++ {
		cur := "  "
		switch {
		case i == s.cursor && b.focus == keysFocus:
			cur = "· "
		case i == s.cursor:
			cur = "> "
		}
		left = append(left, cur+clean(strings.TrimPrefix(s.hits[i].path, s.root)))
	}
	title = "find " + clean(s.query)
	if len(s.hits) > 0 {
		title += " " + strconv.Itoa(s.cursor+1) + "/" + strconv.Itoa(len(s.hits))
	}
	status := "in " + clean(writtenKey(s.mount, s.root)) + " · " + count(s.read, "secret read", "secrets read")
	if s.failed > 0 {
		status += " · " + count(s.failed, "path not readable", "paths not readable")
	}
	right = splitLong(status, width)
	if s.running {
		right += "\nsearching… esc stops"
	}
	switch {
	case len(s.hits) > 0:
		h := s.hits[s.cursor]
		right += "\n\n" + clean(writtenKey(s.mount, h.path)) + "\n"
		for _, k := range h.keys {
			right += "\n  " + cutMiddle(clean(k), max(width-2, 1))
		}
	case !s.running:
		right += "\n\nno key name matches"
	}
	return left, title, right
}

// count gives n with the word one or many: "1 secret read", "3 secrets read".
func count(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return strconv.Itoa(n) + " " + many
}
