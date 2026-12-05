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
}

// Options are the settings of the UI.
type Options struct {
	// Mounts are the KV v2 mounts to show. When it is empty, the UI lists the mounts that the
	// token can see.
	Mounts []string
}

// New returns the root model. It starts with the login screen when c has no token.
func New(c bao.Client, opts Options) tea.Model {
	in := textinput.New()
	in.Prompt = ""
	// The token is not shown, not even as mask characters: its length stays hidden too.
	in.EchoMode = textinput.EchoNone
	// ctrl+v reads the system clipboard with an external program (xclip, pbpaste); over SSH that
	// is the clipboard of the server. Paste from the terminal (tea.PasteMsg) still works.
	in.KeyMap.Paste.SetEnabled(false)
	in.Focus()
	ctx, cancel := context.WithCancel(context.Background())
	m := model{client: c, opts: opts, state: login, input: in, ctx: ctx, cancel: cancel}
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
		if msg.info.NoExpiry {
			m.expiresAt = time.Time{}
			return m, nil
		}
		m.expiresAt = expiresAt(time.Now(), msg.info.TTL)
		return m, tick(m.expiresAt)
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
		case key == "ctrl+c", key == "q" && m.state != login:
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
	return m, nil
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
		b.WriteString(statusLine(m.info, m.expiresAt, time.Now()) + "\n\nq quit\n")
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
