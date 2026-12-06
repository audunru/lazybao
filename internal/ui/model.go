// Package ui holds the Bubble Tea models of lazybao.
package ui

import (
	"context"
	"errors"
	"strings"
	"time"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"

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
// is up.
type lookupMsg struct {
	info    bao.TokenInfo
	err     error
	recheck bool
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
}

// Options are the settings of the UI.
type Options struct {
	// Mounts are the KV v2 mounts to show. When it is empty, the UI lists the mounts that the
	// token can see.
	Mounts []string
	// HideAfter is the idle time after which the shown values are hidden. 0 or less means 30 s.
	HideAfter time.Duration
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
		clock: clk,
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
		var be *bao.Error
		if msg.err != nil && msg.recheck && (!errors.As(msg.err, &be) || be.Kind != bao.Denied) {
			// During the check at expiry, only Denied means that the token is dead. After another
			// error (a network or server failure), try again later.
			return m, tickIn(tickEvery)
		}
		if msg.err != nil {
			m.state, m.errMsg = login, errorMessage(msg.err, m.client.Address())
			return m, nil
		}
		m.state, m.info, m.errMsg = ready, msg.info, ""
		var load tea.Cmd
		if !msg.recheck {
			// A new login makes the tree again; the check at expiry keeps it.
			m.gen++
			m.browse, load = newBrowse(m.ctx, m.client, m.opts, m.gen, m.clock)
			m.browse, _ = m.browse.update(m.browseSize())
		}
		if msg.info.NoExpiry {
			m.expiresAt = time.Time{}
			return m, load
		}
		m.expiresAt = expiresAt(time.Now(), msg.info.TTL)
		return m, tea.Batch(load, tick(m.expiresAt))
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		if m.state == ready {
			var cmd tea.Cmd
			m.browse, cmd = m.browse.update(m.browseSize())
			return m, cmd
		}
		return m, nil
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
	case tea.KeyPressMsg:
		switch key := msg.String(); {
		case key == "ctrl+c", key == "q" && m.state == connecting,
			key == "q" && m.state == ready && !m.browse.inputActive():
			m.cancel()
			return m, tea.Quit
		case key == "enter" && m.state == login:
			token := m.input.Value()
			if token == "" {
				return m, nil
			}
			m.input.Reset()
			m.client.SetToken(token)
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
		return m, cmd
	}
	return m, nil
}

// browseSize is the size of the browse area: the window without the status line and the key help.
func (m model) browseSize() tea.WindowSizeMsg {
	return tea.WindowSizeMsg{Width: m.width, Height: m.height - 2}
}

func (m model) View() tea.View {
	var b strings.Builder
	b.WriteString("lazybao   ")
	switch m.state {
	case connecting:
		b.WriteString(m.client.Address() + "\n\nConnecting to " + m.client.Address() + "…\n\nctrl+c quit\n")
	case login:
		b.WriteString(m.client.Address() + "\n\nToken: " + m.input.View() + "\n\n")
		if m.errMsg != "" {
			b.WriteString("✗ " + m.errMsg + "\n\n")
		}
		b.WriteString("enter log in · ctrl+c quit\n")
	case ready:
		size := m.browseSize()
		help := "j/k move · enter open · h close · / filter · g go to path · q quit"
		switch {
		case m.browse.focus == keysFocus:
			help = m.browse.sec.help()
		case m.browse.going:
			help = "enter ok · esc cancel · ctrl+c quit"
		case m.browse.filtering:
			help = "enter keep · esc clear · ctrl+c quit"
		}
		b.WriteString(statusLine(m.info, m.expiresAt, time.Now()) + "\n" + m.browse.view(size.Width, size.Height) +
			"\n" + help)
	}
	return tea.NewView(b.String())
}

// statusLine returns the facts about the token at now. It never holds the token. The text from the
// server is cleaned of control characters.
func statusLine(info bao.TokenInfo, expiresAt, now time.Time) string {
	policies := make([]string, len(info.Policies))
	for i, p := range info.Policies {
		policies[i] = clean(p)
	}
	return "token: " + clean(info.DisplayName) + " · policies: " + strings.Join(policies, ", ") +
		" · " + expiry(expiresAt, now)
}
