// Package ui holds the Bubble Tea models of lazybao.
package ui

import (
	"context"
	"strings"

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

// lookupMsg is the result of LookupSelf.
type lookupMsg struct {
	info bao.TokenInfo
	err  error
}

type model struct {
	client bao.Client
	state  state
	input  textinput.Model
	info   bao.TokenInfo
	errMsg string
	// ctx ends the running request when the user quits.
	ctx    context.Context
	cancel context.CancelFunc
}

// New returns the root model. It starts with the login screen when c has no token.
func New(c bao.Client) tea.Model {
	in := textinput.New()
	in.Prompt = ""
	// The token is not shown, not even as mask characters: its length stays hidden too.
	in.EchoMode = textinput.EchoNone
	// ctrl+v reads the system clipboard with an external program (xclip, pbpaste); over SSH that
	// is the clipboard of the server. Paste from the terminal (tea.PasteMsg) still works.
	in.KeyMap.Paste.SetEnabled(false)
	in.Focus()
	ctx, cancel := context.WithCancel(context.Background())
	m := model{client: c, state: login, input: in, ctx: ctx, cancel: cancel}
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
	c, ctx := m.client, m.ctx
	return func() tea.Msg {
		info, err := c.LookupSelf(ctx)
		return lookupMsg{info: info, err: err}
	}
}

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case lookupMsg:
		if msg.err != nil {
			m.state, m.errMsg = login, errorMessage(msg.err, m.client.Address())
			return m, nil
		}
		m.state, m.info, m.errMsg = ready, msg.info, ""
		return m, nil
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
		b.WriteString(statusLine(m.info) + "\n\nq quit\n")
	}
	return tea.NewView(b.String())
}

// statusLine returns the facts about the token. It never holds the token.
func statusLine(info bao.TokenInfo) string {
	expires := "never expires"
	if !info.NoExpiry {
		expires = "expires in " + formatTTL(info.TTL)
	}
	return "token: " + info.DisplayName + " · policies: " + strings.Join(info.Policies, ", ") + " · " + expires
}
