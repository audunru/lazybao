package ui

import (
	"testing"

	"github.com/audunru/lazybao/internal/bao"
)

// TestCheckReadKeepsVersionAction checks that the check read of an earlier version action keeps
// the version action that runs and the open question: the result of the action must still change
// the view.
func TestCheckReadKeepsVersionAction(t *testing.T) {
	b := browse{
		client: readStub{s: bao.Secret{Version: 1, Data: map[string]any{"k": "v"}}},
		tree:   newTree([]string{"secret"}), focus: keysFocus, sec: viewOf(map[string]any{"k": "v"}),
		written: map[string]bool{},
	}
	b, _ = b.runVersionOp(opDelete, 1)
	b.sec.vask = &verAsk{op: opUndelete, n: 1}
	b, _ = b.update(readMsg{check: true, s: bao.Secret{Version: 1, Data: map[string]any{"k": "v"}}})
	if !b.sec.acting || b.sec.vask == nil {
		t.Fatalf("acting %v, question %v after the check read; want both kept", b.sec.acting, b.sec.vask != nil)
	}
	b, _ = b.update(verActMsg{mount: "secret", path: "p", op: opDelete, n: 1})
	if b.sec.acting || b.sec.note != "deleted version 1" {
		t.Errorf("acting %v, note %q after the result; want false, %q", b.sec.acting, b.sec.note, "deleted version 1")
	}
}
