package ui_test

import (
	"bytes"
	"io"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/exp/teatest/v2"

	"github.com/audunru/lazybao/internal/ui"
)

func quitWith(t *testing.T, key tea.KeyPressMsg) {
	t.Helper()
	tm := teatest.NewTestModel(t, ui.New(), teatest.WithInitialTermSize(80, 24))
	tm.Send(key)
	tm.WaitFinished(t, teatest.WithFinalTimeout(time.Second))
	out, err := io.ReadAll(tm.FinalOutput(t))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(out, []byte("lazybao")) {
		t.Errorf("final output does not contain %q", "lazybao")
	}
}

func TestQuitWithQ(t *testing.T) {
	quitWith(t, tea.KeyPressMsg{Code: 'q', Text: "q"})
}

func TestQuitWithCtrlC(t *testing.T) {
	quitWith(t, tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl})
}

func TestViewZeroSize(_ *testing.T) {
	m, _ := ui.New().Update(tea.WindowSizeMsg{Width: 0, Height: 0})
	_ = m.View()
}
