package ui_test

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/audunru/lazybao/internal/bao"
)

// fakeClient is a bao.Client for the UI tests. lookup gets the token that is set at the call.
type fakeClient struct {
	addr   string
	lookup func(ctx context.Context, token string) (bao.TokenInfo, error)

	mu    sync.Mutex
	token string
	calls []string // the token of each LookupSelf call
}

func (f *fakeClient) Address() string { return f.addr }

func (f *fakeClient) HasToken() bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.token != ""
}

func (f *fakeClient) SetToken(token string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.token = token
}

func (f *fakeClient) LookupSelf(ctx context.Context) (bao.TokenInfo, error) {
	f.mu.Lock()
	token := f.token
	f.calls = append(f.calls, token)
	f.mu.Unlock()
	return f.lookup(ctx, token)
}

func (f *fakeClient) ListMounts(context.Context) ([]string, error) { return nil, nil }

func (f *fakeClient) List(context.Context, string, string) ([]string, error) { return nil, nil }

func (f *fakeClient) lookups() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.calls...)
}

// recorder wraps a model and keeps the text of each frame, so that a test can look for a string
// in all frames.
type recorder struct {
	inner tea.Model
	rec   *frames
}

type frames struct {
	mu   sync.Mutex
	all  []string
	last string
}

func record(m tea.Model) (recorder, *frames) {
	f := &frames{}
	return recorder{inner: m, rec: f}, f
}

func (r recorder) Init() tea.Cmd { return r.inner.Init() }

func (r recorder) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	m, cmd := r.inner.Update(msg)
	r.inner = m
	return r, cmd
}

func (r recorder) View() tea.View {
	v := r.inner.View()
	r.rec.mu.Lock()
	r.rec.all = append(r.rec.all, v.Content)
	r.rec.last = v.Content
	r.rec.mu.Unlock()
	return v
}

// waitFor waits until the last frame contains s.
func (f *frames) waitFor(t *testing.T, s string) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		f.mu.Lock()
		last := f.last
		f.mu.Unlock()
		if strings.Contains(last, s) {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	t.Fatalf("no frame contains %q; last frame:\n%s", s, f.last)
}

// anyContains reports whether a frame contains s.
func (f *frames) anyContains(s string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, v := range f.all {
		if strings.Contains(v, s) {
			return true
		}
	}
	return false
}
