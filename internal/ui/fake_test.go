package ui_test

import (
	"context"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/audunru/lazybao/internal/bao"
)

// fakeClient is a bao.Client for the UI tests. lookup gets the token that is set at the call.
type fakeClient struct {
	addr   string
	lookup func(ctx context.Context, token string) (bao.TokenInfo, error)
	mounts func(ctx context.Context) ([]string, error)
	list   func(ctx context.Context, mount, path string) ([]string, error)
	read   func(ctx context.Context, mount, path string) (bao.Secret, error)
	// readVersion and versions are for the version history.
	readVersion func(ctx context.Context, mount, path string, version int) (bao.Secret, error)
	versions    func(ctx context.Context, mount, path string) (bao.History, error)
	write       func(ctx context.Context, mount, path string, data map[string]any, cas int) (int, error)
	// deleteVersion, undeleteVersion and destroyVersion are the version actions; nil is success.
	deleteVersion   func(ctx context.Context, mount, path string, version int) error
	undeleteVersion func(ctx context.Context, mount, path string, version int) error
	destroyVersion  func(ctx context.Context, mount, path string, version int) error
	// deletePath deletes a whole path; nil is success.
	deletePath func(ctx context.Context, mount, path string) error

	mu      sync.Mutex
	token   string
	calls   []string // the token of each LookupSelf call
	nMounts int      // the number of ListMounts calls
	listed  []string // mount + "/" + path of each List call
	reads   []string // mount + "/" + path of each Read call
	// versionReads is mount + "/" + path + "@" + version of each ReadVersion call. histories is
	// mount + "/" + path of each Versions call.
	versionReads []string
	histories    []string
	writes       []fakeWrite
	// versionOps is "<op> " + mount + "/" + path + "@" + version of each version action, e.g.
	// "delete secret/app/db@3".
	versionOps []string
	// deletes is mount + "/" + path of each DeletePath call.
	deletes []string
}

// fakeWrite is one Write call.
type fakeWrite struct {
	Path string // mount + "/" + path
	Data map[string]any
	CAS  int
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

func (f *fakeClient) ListMounts(ctx context.Context) ([]string, error) {
	f.mu.Lock()
	f.nMounts++
	f.mu.Unlock()
	if f.mounts == nil {
		return nil, nil
	}
	return f.mounts(ctx)
}

func (f *fakeClient) List(ctx context.Context, mount, path string) ([]string, error) {
	f.mu.Lock()
	f.listed = append(f.listed, mount+"/"+path)
	f.mu.Unlock()
	if f.list == nil {
		return nil, nil
	}
	return f.list(ctx, mount, path)
}

func (f *fakeClient) Read(ctx context.Context, mount, path string) (bao.Secret, error) {
	f.mu.Lock()
	f.reads = append(f.reads, mount+"/"+path)
	f.mu.Unlock()
	if f.read == nil {
		return bao.Secret{}, nil
	}
	return f.read(ctx, mount, path)
}

func (f *fakeClient) ReadVersion(ctx context.Context, mount, path string, version int) (bao.Secret, error) {
	f.mu.Lock()
	f.versionReads = append(f.versionReads, mount+"/"+path+"@"+strconv.Itoa(version))
	f.mu.Unlock()
	if f.readVersion == nil {
		return bao.Secret{Version: version}, nil
	}
	return f.readVersion(ctx, mount, path, version)
}

func (f *fakeClient) Versions(ctx context.Context, mount, path string) (bao.History, error) {
	f.mu.Lock()
	f.histories = append(f.histories, mount+"/"+path)
	f.mu.Unlock()
	if f.versions == nil {
		return bao.History{}, nil
	}
	return f.versions(ctx, mount, path)
}

func (f *fakeClient) versionReadCalls() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.versionReads...)
}

func (f *fakeClient) historyCalls() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.histories...)
}

func (f *fakeClient) Write(ctx context.Context, mount, path string, data map[string]any, cas int) (int, error) {
	f.mu.Lock()
	f.writes = append(f.writes, fakeWrite{Path: mount + "/" + path, Data: data, CAS: cas})
	f.mu.Unlock()
	if f.write == nil {
		return cas + 1, nil
	}
	return f.write(ctx, mount, path, data, cas)
}

func (f *fakeClient) writeCalls() []fakeWrite {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]fakeWrite(nil), f.writes...)
}

func (f *fakeClient) DeleteVersion(ctx context.Context, mount, path string, version int) error {
	return f.versionOp(ctx, "delete", f.deleteVersion, mount, path, version)
}

func (f *fakeClient) UndeleteVersion(ctx context.Context, mount, path string, version int) error {
	return f.versionOp(ctx, "undelete", f.undeleteVersion, mount, path, version)
}

func (f *fakeClient) DestroyVersion(ctx context.Context, mount, path string, version int) error {
	return f.versionOp(ctx, "destroy", f.destroyVersion, mount, path, version)
}

// versionOp records the version action op and calls fn, when it is set.
func (f *fakeClient) versionOp(ctx context.Context, op string, fn func(context.Context, string, string, int) error,
	mount, path string, version int,
) error {
	f.mu.Lock()
	f.versionOps = append(f.versionOps, op+" "+mount+"/"+path+"@"+strconv.Itoa(version))
	f.mu.Unlock()
	if fn == nil {
		return nil
	}
	return fn(ctx, mount, path, version)
}

func (f *fakeClient) versionOpCalls() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.versionOps...)
}

func (f *fakeClient) DeletePath(ctx context.Context, mount, path string) error {
	f.mu.Lock()
	f.deletes = append(f.deletes, mount+"/"+path)
	f.mu.Unlock()
	if f.deletePath == nil {
		return nil
	}
	return f.deletePath(ctx, mount, path)
}

func (f *fakeClient) deletePathCalls() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.deletes...)
}

func (f *fakeClient) mountCalls() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.nMounts
}

func (f *fakeClient) listCalls() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.listed...)
}

func (f *fakeClient) readCalls() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.reads...)
}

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

// sgr matches the SGR escape codes (colors and attributes) in a frame.
var sgr = regexp.MustCompile("\x1b\\[[0-9;]*m")

// plain is frame without its SGR escape codes.
func plain(frame string) string { return sgr.ReplaceAllString(frame, "") }

// waitForPlain waits until the last frame, without its SGR escape codes, contains s.
func (f *frames) waitForPlain(t *testing.T, s string) {
	t.Helper()
	f.waitUntil(t, "with "+strconv.Quote(s), func(frame string) bool { return strings.Contains(plain(frame), s) })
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

// waitCount waits until the last frame contains s at least n times.
func (f *frames) waitCount(t *testing.T, s string, n int) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if strings.Count(f.current(), s) >= n {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("the last frame holds %q fewer than %d times:\n%s", s, n, f.current())
}

// waitGone waits until the last frame does not contain s.
func (f *frames) waitGone(t *testing.T, s string) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if !strings.Contains(f.current(), s) {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("the last frame still contains %q:\n%s", s, f.current())
}

// current returns the last frame.
func (f *frames) current() string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.last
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

// maxLineWidth is the width in cells of the widest line of frame.
func maxLineWidth(frame string) int {
	w := 0
	for l := range strings.SplitSeq(frame, "\n") {
		w = max(w, lipgloss.Width(l))
	}
	return w
}

// waitUntil waits until ok is true for the last frame. what says what ok checks.
func (f *frames) waitUntil(t *testing.T, what string, ok func(frame string) bool) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if ok(f.current()) {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("no frame %s; last frame:\n%s", what, f.current())
}

// lastLine is the last line of frame: the help line.
func lastLine(frame string) string {
	return frame[strings.LastIndex(frame, "\n")+1:]
}

// count is the number of frames so far, for anySince.
func (f *frames) count() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.all)
}

// anySince reports whether a frame after the first from frames contains s.
func (f *frames) anySince(from int, s string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, v := range f.all[from:] {
		if strings.Contains(v, s) {
			return true
		}
	}
	return false
}
