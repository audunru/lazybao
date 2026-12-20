// Package ui holds the Bubble Tea models of lazybao.
package ui

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"charm.land/bubbles/v2/help"
	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/audunru/lazybao/internal/bao"
)

type state int

const (
	connecting state = iota // LookupSelf runs
	login                   // the login screen asks for the token
	ready                   // logged in
)

// tickMsg refreshes the expiry text of the status line.
type tickMsg struct{}

// tickEvery is how often the expiry text is refreshed.
const tickEvery = 30 * time.Second

// minTick is the shortest wait between two ticks, so that the checks at expiry do not flood the
// server.
const minTick = 250 * time.Millisecond

// tick waits tickEvery, or less when the token expires before that.
func tick(expiresAt time.Time) tea.Cmd {
	return tickIn(min(tickEvery, max(time.Until(expiresAt), minTick)))
}

func tickIn(d time.Duration) tea.Cmd {
	return tea.Tick(d, func(time.Time) tea.Msg { return tickMsg{} })
}

// lookupMsg is the result of LookupSelf. recheck is true for the check when the time of the token
// is up, and for the check after a Denied save or version action. save is true for the check after
// a Denied save or version action: the tick runs already, so its result starts no new tick.
type lookupMsg struct {
	info    bao.TokenInfo
	err     error
	recheck bool
	save    bool
}

type model struct {
	client bao.Client
	opts   Options
	state  state
	input  textinput.Model
	info   bao.TokenInfo
	// expiresAt is when the token expires; zero for a token with no expiry.
	expiresAt time.Time
	errMsg    string
	// ctx ends the running request when the user quits.
	ctx    context.Context
	cancel context.CancelFunc
	// width and height are the window size.
	width, height int
	browse        browse
	// gen counts the logins; a result of the browse screen of an earlier login is dropped.
	gen int
	// clock makes the waits of the idle hide.
	clock clock
	// help renders the key help. Its ShowAll is true while the full help shows.
	help help.Model
	// sent is the size that browse has now. The help height changes it.
	sent tea.WindowSizeMsg
	// keep is true when the token died with changes or while a save ran: the next login keeps
	// browse. asking is true while the login or the connecting screen shows the quit question.
	keep, asking bool
	// written holds "<mount>/<path>" of each secret that a save wrote in this session. Each browse
	// of the session shares it.
	written map[string]bool
}

// Options are the settings of the UI.
type Options struct {
	// Mounts are the KV v2 mounts to show. When it is empty, the UI lists the mounts that the
	// token can see.
	Mounts []string
	// HideAfter is the idle time after which the shown values are hidden. 0 or less means 30 s.
	HideAfter time.Duration
	// ReadOnly blocks all writes: e does not start edit mode.
	ReadOnly bool
}

// New returns the root model. It starts with the login screen when c has no token.
func New(c bao.Client, opts Options) tea.Model {
	return newModel(c, opts, realClock{})
}

func newModel(c bao.Client, opts Options, clk clock) tea.Model {
	if opts.HideAfter <= 0 {
		opts.HideAfter = defaultHideAfter
	}
	in := textinput.New()
	in.Prompt = ""
	// The token is not shown, not even as mask characters: its length stays hidden too.
	in.EchoMode = textinput.EchoNone
	// ctrl+v reads the system clipboard with an external program (xclip, pbpaste); over SSH that
	// is the clipboard of the server. Paste from the terminal (tea.PasteMsg) still works.
	in.KeyMap.Paste.SetEnabled(false)
	in.Focus()
	ctx, cancel := context.WithCancel(context.Background())
	m := model{
		client: c, opts: opts, state: login, input: in, ctx: ctx, cancel: cancel, width: 80, height: 24,
		clock: clk, help: newHelp(), written: map[string]bool{},
	}
	if c.HasToken() {
		m.state = connecting
	}
	return m
}

func (m model) Init() tea.Cmd {
	if m.state == connecting {
		return m.lookup()
	}
	return nil
}

func (m model) lookup() tea.Cmd {
	c, ctx, recheck := m.client, m.ctx, m.state == ready
	return func() tea.Msg {
		info, err := c.LookupSelf(ctx)
		return lookupMsg{info: info, err: err, recheck: recheck}
	}
}

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case lookupMsg:
		if msg.save && m.state != ready {
			// A late check of a save: the user is on the login screen already, or logs in.
			return m, nil
		}
		// The question goes: the screen that it was on goes too.
		m.asking = false
		var be *bao.Error
		if msg.err != nil && msg.recheck && (!errors.As(msg.err, &be) || be.Kind != bao.Denied) {
			// During the check at expiry, only Denied means that the token is dead. After another
			// error (a network or server failure), try again later.
			if msg.save {
				var cmd tea.Cmd
				m.browse, cmd = m.browse.tokenChecked()
				return m, cmd
			}
			return m, tickIn(tickEvery)
		}
		if msg.err != nil {
			if errors.As(msg.err, &be) && (be.Kind == bao.Denied || be.Kind == bao.Untrusted) {
				// A denied token cannot work, and the TLS settings are read only at start: enter on
				// the empty field does not try the same lookup again.
				m.client.SetToken("")
			}
			if msg.recheck {
				// A save that runs can end on the login screen (writeMsg), so it keeps browse too.
				m.keep = m.browse.sec.hasChanges() || m.browse.sec.saving
			}
			m.state, m.errMsg = login, errorMessage(msg.err, m.client.Address())
			return m, nil
		}
		m.state, m.info, m.errMsg = ready, msg.info, ""
		var load tea.Cmd
		switch {
		case !msg.recheck && m.keep:
			// A new login after a dead token with changes keeps browse, and with it the changes.
			m.gen++
			m.keep = false
			m.browse, load = m.browse.relogin(m.gen)
			m = m.resize()
		case !msg.recheck:
			// A new login makes the tree again; the check at expiry keeps it.
			m.gen++
			m.browse, load = newBrowse(m.ctx, m.client, m.opts, m.gen, m.clock, m.written)
			m.sent = m.browseSize()
			m.browse, _ = m.browse.update(m.sent)
		}
		m.expiresAt = time.Time{}
		if !msg.info.NoExpiry {
			m.expiresAt = expiresAt(time.Now(), msg.info.TTL)
		}
		if msg.save {
			// The token of a Denied save is alive: a check read that waits can run now.
			var cmd tea.Cmd
			m.browse, cmd = m.browse.tokenChecked()
			return m, tea.Batch(load, cmd)
		}
		if msg.info.NoExpiry {
			return m, load
		}
		return m, tea.Batch(load, tick(m.expiresAt))
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		return m.resize(), nil
	case tickMsg:
		if m.state != ready {
			return m, nil
		}
		if time.Now().Before(m.expiresAt) {
			// The new frame shows the time that is left now.
			return m, tick(m.expiresAt)
		}
		// The time is up. Ask the server again: a renewed token gets a new TTL. A token that has
		// expired gives an error, and as in the web UI, the user goes back to the login screen.
		return m, m.lookup()
	case quitMsg:
		m.cancel()
		return m, tea.Quit
	case writeMsg, verActMsg, deletePathMsg:
		// The result of a save goes to browse in every state, also on the login screen: it is
		// keyed by its save number, not by the login. The result of a version action and of a
		// delete of a path too, so that a success marks the path.
		var cmd tea.Cmd
		m.browse, cmd = m.browse.update(msg)
		return m.resize(), cmd
	case recheckMsg:
		// A Denied save or version action: check the token. A dead token goes to the login screen.
		if m.state != ready {
			return m, nil
		}
		check := m.lookup()
		return m, func() tea.Msg {
			msg, _ := check().(lookupMsg)
			msg.save = true
			return msg
		}
	case tea.KeyPressMsg:
		if m.state != ready && m.asking {
			// y or a second ctrl+c quits. Every other key is no, and is not typed.
			m.asking = false
			if key.Matches(msg, keyYes) || key.Matches(msg, keyCtrlC) {
				m.cancel()
				return m, tea.Quit
			}
			return m, nil
		}
		// With kept changes, ctrl+c on the login screen asks, and q or ctrl+c while the new login
		// connects (LookupSelf can wait long on a server that does not answer).
		if m.browse.sec.hasChanges() && (m.state == login && key.Matches(msg, keyCtrlC) ||
			m.state == connecting && key.Matches(msg, keyCtrlC, keyQuit)) {
			m.asking = true
			return m, nil
		}
		// With changes in the secret view, q and ctrl+c go to browse: they ask the quit question.
		asks := m.state == ready && m.browse.asksQuit()
		switch {
		case key.Matches(msg, keyCtrlC) && !asks,
			key.Matches(msg, keyQuit) && (m.state == connecting || m.state == ready && !m.browse.inputActive() && !asks):
			m.cancel()
			return m, tea.Quit
		case key.Matches(msg, keyHelp) && m.state == ready && !m.browse.inputActive():
			// ? is the next key after a copy, so the note goes.
			m.help.ShowAll = !m.help.ShowAll
			m.browse.sec.note, m.browse.treeNote = "", ""
			return m.resize(), nil
		case key.Matches(msg, keyEnter) && m.state == login:
			// enter on the empty field tries the token again after an error that is not Denied
			// (unreachable, sealed): the client still has it.
			token := m.input.Value()
			if token == "" && !m.client.HasToken() {
				return m, nil
			}
			if token != "" {
				m.input.Reset()
				m.client.SetToken(token)
			}
			m.state = connecting
			return m, m.lookup()
		}
	}
	if m.state == login {
		var cmd tea.Cmd
		m.input, cmd = m.input.Update(msg)
		return m, cmd
	}
	if m.state == ready {
		var cmd tea.Cmd
		m.browse, cmd = m.browse.update(msg)
		// The screen can change (key focus, an input, a note), and with it the height of the help.
		return m.resize(), cmd
	}
	return m, nil
}

// resize gives browse its size when it changed.
func (m model) resize() model {
	if s := m.browseSize(); m.state == ready && s != m.sent {
		m.sent = s
		m.browse, _ = m.browse.update(s)
	}
	return m
}

// browseSize is the size of the browse area: the window without the status line and the key help.
func (m model) browseSize() tea.WindowSizeMsg {
	return tea.WindowSizeMsg{Width: m.width, Height: m.height - 1 - strings.Count(m.helpText(m.helpMax()), "\n") - 1}
}

// helpMax is the most lines that the help takes: 1 for the short help. The full help leaves 3
// lines for the browse area, the least that it can show.
func (m model) helpMax() int {
	if !m.help.ShowAll {
		return 1
	}
	return max(m.height-1-3, 1)
}

func (m model) View() tea.View {
	var b strings.Builder
	switch m.state {
	case connecting:
		b.WriteString("lazybao   " + m.client.Address() + "\n\nConnecting to " + m.client.Address() + "…\n\n" +
			m.keptText() + m.helpText(1) + "\n")
	case login:
		b.WriteString("lazybao   " + m.client.Address() + "\n\nToken: " + m.input.View() + "\n\n")
		if m.errMsg != "" {
			b.WriteString("✗ " + m.errMsg + "\n\n")
		}
		b.WriteString(m.keptText() + m.helpText(1) + "\n")
	case ready:
		size := m.browseSize()
		b.WriteString(statusLine(m.info, m.expiresAt, time.Now(), m.width) + "\n" + m.browse.view(size.Width, size.Height) +
			"\n" + m.helpText(m.helpMax()))
	}
	return tea.NewView(b.String())
}

// keptText is the text of the login and the connecting screen about kept changes, and the quit
// question when it shows. It is "" without changes.
func (m model) keptText() string {
	var s string
	if m.browse.sec.hasChanges() {
		s = "Your staged changes for " + clean(m.browse.sec.mount+"/"+m.browse.sec.path) +
			" are kept. Log in again to save them.\n\n"
	}
	if m.asking {
		s += "Quit and discard the staged changes? y/N\n\n"
	}
	return s
}

// bindings gives the help list of the screen that shows now.
func (m model) bindings() []key.Binding {
	all := m.help.ShowAll
	switch {
	case m.state != ready && m.asking:
		return askHelp
	case m.state == connecting:
		return connectingHelp
	case m.state == login && m.input.Value() == "" && m.client.HasToken():
		return retryHelp
	case m.state == login:
		return loginHelp
	case m.browse.focus == keysFocus && m.browse.sec.vask != nil && m.browse.sec.vask.op == opDestroy:
		return destroyHelp
	case m.browse.focus == keysFocus && m.browse.sec.vask != nil:
		return askHelp
	case m.browse.focus == keysFocus && m.browse.sec.acting:
		// While a version action runs, only ctrl+c does something.
		return connectingHelp
	case m.browse.focus == keysFocus && m.browse.sec.hist != nil:
		return m.withoutEdit(m.browse.sec.hist.bindings(all))
	case m.browse.focus == keysFocus && m.browse.sec.isEmpty() && !m.browse.sec.editing && all:
		return m.withoutEdit(emptyFullHelp)
	case m.browse.focus == keysFocus && m.browse.sec.isEmpty() && !m.browse.sec.editing:
		return m.withoutEdit(emptyShortHelp)
	case m.browse.focus == keysFocus && m.browse.sec.canHistory() && !m.browse.sec.hasKeys():
		// A deleted or destroyed current version.
		return m.withoutEdit(pick(all, goneShortHelp, goneFullHelp))
	case m.browse.focus == keysFocus && !m.browse.sec.hasKeys() && !m.browse.sec.editing && all:
		return noKeysFullHelp
	case m.browse.focus == keysFocus && !m.browse.sec.hasKeys() && !m.browse.sec.editing:
		return noKeysShortHelp
	case m.browse.focus == keysFocus && m.browse.sec.ask != askNone:
		return askHelp
	case m.browse.focus == keysFocus && m.browse.sec.saving:
		// While a save runs, only ctrl+c does something.
		return connectingHelp
	case m.browse.focus == keysFocus && m.browse.sec.editorOpen() && m.browse.sec.ed.newName:
		return nameEditorHelp
	case m.browse.focus == keysFocus && m.browse.sec.editorOpen() && m.browse.sec.ed.multi:
		return areaEditorHelp
	case m.browse.focus == keysFocus && m.browse.sec.editorOpen():
		return lineEditorHelp
	case m.browse.focus == keysFocus && m.browse.sec.editing && all:
		return editFullHelp
	case m.browse.focus == keysFocus && m.browse.sec.editing:
		return editShortHelp
	case m.browse.focus == keysFocus && all:
		return m.withoutEdit(secretFullHelp)
	case m.browse.focus == keysFocus:
		return m.withoutEdit(secretShortHelp)
	case m.browse.del != nil:
		return deletePathHelp
	case m.browse.going && m.browse.goNew:
		return newPathHelp
	case m.browse.going:
		return goToHelp
	case m.browse.filtering:
		return filterHelp
	case m.browse.finding:
		return findHelp
	case m.browse.find != nil && all:
		return searchFullHelp
	case m.browse.find != nil:
		return searchShortHelp
	case all:
		return m.withoutEdit(treeFullHelp)
	}
	return m.withoutEdit(treeShortHelp)
}

// withoutEdit gives bs with e, n, the version actions and the delete of a path disabled when
// lazybao runs with --read-only, so that the help does not show them.
func (m model) withoutEdit(bs []key.Binding) []key.Binding {
	if !m.opts.ReadOnly {
		return bs
	}
	bs = slices.Clone(bs)
	for i := range bs {
		if slices.ContainsFunc([]key.Binding{keyEdit, keyNew, keyDeleteVer, keyUndelete, keyDestroy}, func(w key.Binding) bool {
			return slices.Equal(bs[i].Keys(), w.Keys())
		}) || bs[i].Help() == keyDeletePath.Help() {
			// keyDeletePath is matched by its help: keyDiff is also d, and its help stays.
			bs[i].SetEnabled(false)
		}
	}
	return bs
}

// helpText is the key help in at most maxLines lines of the window width. A note (of a copy, or of
// n with --read-only) shows in its place, until the next key.
func (m model) helpText(maxLines int) string {
	if m.state == ready && m.browse.focus == keysFocus && m.browse.sec.note != "" {
		return cut(m.browse.sec.note, m.width)
	}
	if m.state == ready && m.browse.focus == treeFocus && m.browse.treeNote != "" {
		return cut(m.browse.treeNote, m.width)
	}
	return helpView(m.help, m.bindings(), m.width, maxLines)
}

// statusLine returns the top line with the facts about the token at now, in width cells. It never
// holds the token. The text from the server is cleaned of control characters. The expiry comes
// before the policies. When the line does not fit, the display name is shortened so that the
// expiry stays, with room for the "…" of the cut policies.
func statusLine(info bao.TokenInfo, expiresAt, now time.Time, width int) string {
	policies := make([]string, len(info.Policies))
	for i, p := range info.Policies {
		policies[i] = clean(p)
	}
	const head = "lazybao   token: "
	name, exp, rest := clean(info.DisplayName), " · "+expiry(expiresAt, now), " · policies: "+strings.Join(policies, ", ")
	if lipgloss.Width(head+name+exp+rest) > width {
		name = cutMiddle(name, max(width-lipgloss.Width(head+exp)-1, 1))
	}
	return cut(head+name+exp+rest, width)
}
