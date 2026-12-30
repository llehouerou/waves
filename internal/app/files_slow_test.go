package app

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/llehouerou/waves/internal/app/navctl"
	"github.com/llehouerou/waves/internal/errmsg"
	"github.com/llehouerou/waves/internal/navigator"
	"github.com/llehouerou/waves/internal/ui/action"
	"github.com/llehouerou/waves/internal/ui/confirm"
	"github.com/llehouerou/waves/internal/ui/queuepanel"
	"github.com/llehouerou/waves/internal/ui/search"
	"github.com/llehouerou/waves/internal/ui/testutil"
)

// share is a slow folder: its listing waits until it answers.
type share struct {
	mu     sync.Mutex
	folder string
	held   chan struct{}
	err    error
}

// hold makes the listings of folder wait until release, which answers with err.
func (s *share) hold(t *testing.T, folder string) (release func(err error)) {
	t.Helper()
	held := make(chan struct{})
	s.mu.Lock()
	s.folder, s.held, s.err = folder, held, nil
	s.mu.Unlock()
	release = func(err error) {
		s.mu.Lock()
		defer s.mu.Unlock()
		if s.held != held {
			return
		}
		s.held, s.err = nil, err
		close(held)
	}
	t.Cleanup(func() { release(nil) })
	return release
}

// wait waits for the share to answer for folder, when it is the one held.
func (s *share) wait(folder string) error {
	s.mu.Lock()
	held := s.held
	if folder != s.folder {
		held = nil
	}
	s.mu.Unlock()
	if held == nil {
		return nil
	}
	<-held
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.err
}

// shareSource is a file source whose listings go through a share.
type shareSource struct {
	*navigator.FileSource
	share *share
}

func (s shareSource) Children(parent navigator.FileNode) ([]navigator.FileNode, error) {
	if err := s.share.wait(parent.ID()); err != nil {
		return nil, err
	}
	return s.FileSource.Children(parent)
}

// newShareNav is a file navigator in dir whose listings go through s.
func newShareNav(t *testing.T, dir string, s *share) navigator.Model[navigator.FileNode] {
	t.Helper()
	source, err := navigator.NewFileSource(dir)
	if err != nil {
		t.Fatalf("new file source: %v", err)
	}
	nav, err := navigator.New[navigator.FileNode](shareSource{source, s})
	if err != nil {
		t.Fatalf("new navigator: %v", err)
	}
	return nav
}

// newShareModel is a model in the Files view, as newFilesModel has it, in a
// folder holding a/ and b/song.mp3, on a; its listings go through the share.
func newShareModel(t *testing.T) (m Model, dir string, s *share) {
	t.Helper()
	dir = t.TempDir()
	mkdirs(t, dir, "a", "b")
	if err := os.WriteFile(filepath.Join(dir, "b", "song.mp3"), nil, 0o600); err != nil {
		t.Fatalf("write: %v", err)
	}
	s = &share{}
	m = newIntegrationTestModel(t)
	m.Navigation.SetFileNav(newShareNav(t, dir, s))
	m.Navigation.SetViewMode(navctl.ViewFileBrowser)
	m.SetFocus(navctl.FocusNavigator)
	m, _ = updateModel(t, m, tea.WindowSizeMsg{Width: 120, Height: 40})
	return m, dir, s
}

// landLate feeds m what cmd brings, a command an Update returned while the
// share was held, run once it answered, and what that brings in turn. moved is
// the folders the navigator said it went to, which the app saves.
func landLate(t *testing.T, m Model, cmd tea.Cmd) (landed Model, moved []string) {
	t.Helper()
	pending, blocked := drain(t, cmd)
	if blocked {
		t.Fatal("a command still waits for the share")
	}
	for len(pending) > 0 {
		msg := pending[0]
		if a, ok := msg.(action.Msg); ok {
			if changed, ok := a.Action.(navigator.NavigationChanged); ok {
				moved = append(moved, changed.CurrentPath)
			}
		}
		var next tea.Cmd
		m, next = updateModel(t, m, msg)
		msgs, _ := drain(t, next)
		pending = append(pending[1:], msgs...)
	}
	return m, moved
}

func assertFilesIn(t *testing.T, m Model, folder, selected string) {
	t.Helper()
	nav := m.Navigation.FileNav()
	if nav.CurrentPath() != folder || nav.SelectedName() != selected {
		t.Errorf("files view in %q on %q, want %q on %q", nav.CurrentPath(), nav.SelectedName(), folder, selected)
	}
}

func filesView(m Model) string { return testutil.StripANSI(m.Navigation.FileNav().View()) }

func TestFiles_GoingToAFileOfASlowFolderLandsWhenTheFolderAnswers(t *testing.T) {
	// The two ways to ask the Files view for b/song.mp3.
	asks := map[string]func(dir string) tea.Msg{
		"search result": func(dir string) tea.Msg {
			item := navigator.FileItem{Path: filepath.Join(dir, "b", "song.mp3"), RelPath: "b/song.mp3"}
			return action.Msg{Source: "search", Action: search.Result{Item: item}}
		},
		"go to source": func(dir string) tea.Msg {
			act := queuepanel.GoToSource{Path: filepath.Join(dir, "b", "song.mp3")}
			return action.Msg{Source: "queuepanel", Action: act}
		},
	}
	for name, ask := range asks {
		t.Run(name, func(t *testing.T) {
			m, dir, s := newShareModel(t)
			release := s.hold(t, filepath.Join(dir, "b"))
			m.SetFocus(navctl.FocusQueue)

			m, cmd := updateModel(t, m, ask(dir))

			assertFilesIn(t, m, dir, "a")
			if !m.Navigation.IsNavigatorFocused() {
				t.Error("the navigator is not focused")
			}
			if view := filesView(m); !strings.Contains(view, "Opening song.mp3…") {
				t.Errorf("the header does not say what is being opened:\n%s", view)
			}
			m = press(t, m, "tab") // the keys work meanwhile
			if m.Navigation.IsNavigatorFocused() {
				t.Error("tab did not move the focus")
			}

			release(nil)
			m, moved := landLate(t, m, cmd)

			assertFilesIn(t, m, filepath.Join(dir, "b"), "song.mp3")
			if m.Navigation.IsNavigatorFocused() {
				t.Error("the late answer took the focus back")
			}
			if want := []string{filepath.Join(dir, "b")}; !slices.Equal(moved, want) {
				t.Errorf("navigation changes = %v, want %v", moved, want)
			}
		})
	}
}

// slowEnter presses j then l in the share model: it enters b, held.
func slowEnter(t *testing.T) (m Model, dir string, release func(error), cmd tea.Cmd) {
	t.Helper()
	m, dir, s := newShareModel(t)
	release = s.hold(t, filepath.Join(dir, "b"))
	m, _ = updateModel(t, m, keyMsg("j"))
	// The preview's read of b is still held: l asks for it again.
	m, cmd = updateModel(t, m, keyMsg("l"))
	return m, dir, release, cmd
}

func TestFiles_AFolderAnsweringAfterTheViewChangedIsStillOpened(t *testing.T) {
	m, dir, release, cmd := slowEnter(t)
	b := filepath.Join(dir, "b")

	m = press(t, m, "f1")
	if m.Navigation.ViewMode() != navctl.ViewLibrary {
		t.Fatalf("view = %v, want the library", m.Navigation.ViewMode())
	}
	release(nil)
	m, moved := landLate(t, m, cmd)

	assertFilesIn(t, m, b, "song.mp3")
	if m.Navigation.ViewMode() != navctl.ViewLibrary {
		t.Errorf("view = %v, want the library", m.Navigation.ViewMode())
	}
	if !slices.Equal(moved, []string{b}) {
		t.Errorf("navigation changes = %v, want %q", moved, b)
	}
}

func TestFiles_ASlowFolderThatFailsTellsWhy(t *testing.T) {
	m, dir, release, cmd := slowEnter(t)
	m = press(t, m, "f1")

	failure := &os.PathError{Op: "open", Path: filepath.Join(dir, "b"), Err: os.ErrDeadlineExceeded}
	release(failure)
	m, _ = landLate(t, m, cmd)

	assertFilesIn(t, m, dir, "b")
	if got, want := m.Popups.ErrorMsg(), errmsg.Format(errmsg.OpNavigate, failure); got != want {
		t.Errorf("error popup = %q, want %q", got, want)
	}
}

// The delete lists the folder again: a share slow by then holds nothing up,
// and the entry is gone once it answers.
func TestFiles_DeletingInASlowFolderDropsTheEntryWhenTheFolderAnswers(t *testing.T) {
	m, dir, s := newShareModel(t)
	m = press(t, m, "j")
	release := s.hold(t, dir)

	m, cmd := updateModel(t, m, action.Msg{Source: "confirm", Action: confirm.Result{
		Confirmed: true,
		Context:   FileDeleteContext{Path: filepath.Join(dir, "b"), Name: "b", IsDir: true},
	}})
	if view := filesView(m); strings.Contains(view, "song.mp3") {
		t.Errorf("the folder deleted is still previewed:\n%s", view)
	}
	release(nil)
	m, _ = landLate(t, m, cmd)

	assertFilesIn(t, m, dir, "a")
	if n := len(m.Navigation.FileNav().CurrentItems()); n != 1 {
		t.Errorf("%d entries, want a only:\n%s", n, filesView(m))
	}
}

// The folder asked to be deleted must not open under the confirmation: the
// view would be left inside a folder that is gone.
func TestFiles_AskingToDeleteCancelsAPendingOpening(t *testing.T) {
	m, dir, release, cmd := slowEnter(t)

	m, _ = updateModel(t, m, keyMsg("d"))
	release(nil)
	m, moved := landLate(t, m, cmd)

	assertFilesIn(t, m, dir, "b")
	if len(moved) != 0 {
		t.Errorf("navigation changes = %v, want none", moved)
	}
}

func TestFiles_QuittingDoesNotWaitForASlowFolder(t *testing.T) {
	m, dir, release, cmd := slowEnter(t)

	m, quit := updateModel(t, m, keyMsg("q"))
	if msgs, blocked := drain(t, quit); blocked || len(msgs) != 1 {
		t.Fatalf("quitting brought %v (blocked: %v), want the program to end", msgs, blocked)
	}
	release(nil)
	msgs, _ := drain(t, cmd)
	for _, msg := range msgs {
		var after tea.Cmd
		if m, after = updateModel(t, m, msg); after != nil {
			t.Errorf("a command once closing, after %T", msg)
		}
	}

	assertFilesIn(t, m, dir, "b")
}

// The preview of the folder the Files view starts on is kept by the navigator
// the initialization builds: the update that applies it must run it.
func TestInitResult_RunsTheReadTheFileNavigatorKept(t *testing.T) {
	dir := t.TempDir()
	mkdirs(t, dir, "album/disc")
	s := &share{}
	release := s.hold(t, filepath.Join(dir, "album"))
	nav := newShareNav(t, dir, s)
	m := newIntegrationTestModel(t)
	m.loadingState = loadingWaiting

	m, cmd := updateModel(t, m, InitResult{FileNav: nav, SavedView: navctl.ViewFileBrowser})
	release(nil)
	// The other commands of the initialization wait on the core's events.
	msgs, _ := drain(t, cmd)
	for _, msg := range msgs {
		if _, ok := msg.(navigator.ReadMsg[navigator.FileNode]); ok {
			m, _ = updateModel(t, m, msg)
		}
	}
	m, _ = updateModel(t, m, tea.WindowSizeMsg{Width: 120, Height: 40})

	if view := filesView(m); !strings.Contains(view, "disc") || strings.Contains(view, "Loading…") {
		t.Errorf("the preview did not fill in:\n%s", view)
	}
}
