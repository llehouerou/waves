//nolint:goconst // test file with many repeated string literals
package navigator

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/llehouerou/waves/internal/ui/action"
)

// heldSource is a slow source: the listings and the lookups of the IDs held
// wait until released.
type heldSource struct {
	*mockSourceWithParent
	mu        sync.Mutex
	listings  map[string]chan struct{}
	lookups   map[string]chan struct{}
	listed    []string // the IDs listed, in order
	forgotten []string
}

func (s *heldSource) NameOf(id string) string { return id }

func (s *heldSource) ForgetListing(node mockNode) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.forgotten = append(s.forgotten, node.id)
}

func (s *heldSource) Children(parent mockNode) ([]mockNode, error) {
	s.mu.Lock()
	held := s.listings[parent.id]
	s.listed = append(s.listed, parent.id)
	s.mu.Unlock()
	if held != nil {
		<-held
	}
	return s.mockSourceWithParent.Children(parent)
}

func (s *heldSource) NodeFromID(id string) (mockNode, bool, error) {
	s.mu.Lock()
	held := s.lookups[id]
	s.mu.Unlock()
	if held != nil {
		<-held
	}
	return s.mockSourceWithParent.NodeFromID(id)
}

func (s *heldSource) listingsOf(id string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	n := 0
	for _, l := range s.listed {
		if l == id {
			n++
		}
	}
	return n
}

// program runs a navigator of a heldSource as the app does, in a synctest
// bubble: its commands run, the reads they bring go back to Update.
type program struct {
	t       *testing.T
	nav     Model[mockNode]
	src     *heldSource
	msgs    chan tea.Msg
	actions []action.Action
}

func newProgram(t *testing.T) *program {
	t.Helper()
	src := &heldSource{
		mockSourceWithParent: newTestSourceWithParent(),
		listings:             map[string]chan struct{}{},
		lookups:              map[string]chan struct{}{},
	}
	nav, err := New[mockNode](src)
	if err != nil {
		t.Fatalf("New() = %v", err)
	}
	nav.SetFocused(true)
	p := &program{t: t, nav: nav, src: src, msgs: make(chan tea.Msg, 100)}
	p.send(tea.WindowSizeMsg{Width: 80, Height: 20})
	// Every read left held answers before the bubble ends: it fails on a
	// goroutine left waiting.
	t.Cleanup(func() {
		p.src.mu.Lock()
		defer p.src.mu.Unlock()
		for _, held := range []map[string]chan struct{}{p.src.listings, p.src.lookups} {
			for _, c := range held {
				close(c)
			}
		}
	})
	return p
}

// hold makes the reads of id in held wait until release is called.
func (p *program) hold(held map[string]chan struct{}, id string) (release func()) {
	c := make(chan struct{})
	p.src.mu.Lock()
	held[id] = c
	p.src.mu.Unlock()
	return func() {
		p.src.mu.Lock()
		if held[id] == c {
			delete(held, id)
		}
		p.src.mu.Unlock()
		close(c)
		p.settle()
	}
}

func (p *program) holdListing(id string) func() { return p.hold(p.src.listings, id) }

// letThrough lets the listings of id asked from now on answer; the ones
// already held stay so.
func (p *program) letThrough(id string) {
	p.src.mu.Lock()
	defer p.src.mu.Unlock()
	delete(p.src.listings, id)
}

// delete removes the entry id of folder, as a delete on the disk does.
func (p *program) delete(folder, id string) {
	p.src.mu.Lock()
	defer p.src.mu.Unlock()
	p.src.children[folder] = slices.DeleteFunc(slices.Clone(p.src.children[folder]),
		func(n mockNode) bool { return n.id == id })
}

func (p *program) holdLookup(id string) func() { return p.hold(p.src.lookups, id) }

func (p *program) run(cmd tea.Cmd) {
	if cmd == nil {
		return
	}
	go func() {
		switch msg := cmd().(type) {
		case tea.BatchMsg:
			for _, c := range msg {
				p.run(c)
			}
		default:
			p.msgs <- msg
		}
	}()
}

func (p *program) settle() {
	for {
		synctest.Wait()
		select {
		case msg := <-p.msgs:
			if a, ok := msg.(action.Msg); ok {
				p.actions = append(p.actions, a.Action)
				continue
			}
			p.update(msg)
		default:
			return
		}
	}
}

func (p *program) update(msg tea.Msg) {
	var cmd tea.Cmd
	p.nav, cmd = p.nav.Update(msg)
	p.run(cmd)
	p.run(p.nav.Reads())
}

// send hands msg to Update and returns how long Update took.
func (p *program) send(msg tea.Msg) time.Duration {
	start := time.Now()
	p.update(msg)
	took := time.Since(start)
	p.settle()
	return took
}

func (p *program) press(key string) time.Duration {
	return p.send(tea.KeyPressMsg{Code: tea.KeyExtended, Text: key})
}

// move asks what a caller outside Update asks: NavigateTo, FocusByID, Refresh.
func (p *program) move(ask func()) {
	ask()
	p.run(p.nav.Reads())
	p.settle()
}

func (p *program) view() string { return stripANSI(p.nav.View()) }

func (p *program) assertOn(current, selected string) {
	p.t.Helper()
	if got := p.nav.Current().ID(); got != current || p.nav.SelectedID() != selected {
		p.t.Errorf("navigator in %q on %q, want in %q on %q", got, p.nav.SelectedID(), current, selected)
	}
}

func ids(nodes []mockNode) []string {
	got := make([]string, 0, len(nodes))
	for _, n := range nodes {
		got = append(got, n.id)
	}
	return got
}

func (p *program) assertPreview(want ...string) {
	p.t.Helper()
	if got := ids(p.nav.previewItems); !slices.Equal(got, want) {
		p.t.Errorf("preview = %v, want %v", got, want)
	}
}

func (p *program) assertItems(want ...string) {
	p.t.Helper()
	if got := ids(p.nav.currentItems); !slices.Equal(got, want) {
		p.t.Errorf("items = %v, want %v", got, want)
	}
}

func (p *program) assertShows(text string, shown bool) {
	p.t.Helper()
	if view := p.view(); strings.Contains(view, text) != shown {
		p.t.Errorf("the view shows %q: %v, want %v:\n%s", text, !shown, shown, view)
	}
}

func TestModel_AFastFolderOfASlowSourceOpensInTheSameUpdate(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		p := newProgram(t)

		nav, cmd := p.nav.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
		p.nav = nav

		p.assertOn("folder1", "subfolder")
		if reads := p.nav.Reads(); reads != nil {
			t.Error("a read is kept for a folder that answered at once")
		}
		if cmd == nil {
			t.Fatal("no command, want NavigationChanged")
		}
		msg, ok := cmd().(action.Msg)
		if want := (NavigationChanged{CurrentPath: "/Folder1", SelectedName: "SubFolder"}); !ok || msg.Action != want {
			t.Errorf("command = %#v, want %#v", msg.Action, want)
		}
	})
}

func TestModel_TheKeysWorkWhileThePreviewIsRead(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		p := newProgram(t)
		p.src.children["folder2"] = []mockNode{{id: "inside", name: "Inside.mp3"}}
		release := p.holdListing("folder2")

		if took := p.press("j"); took != listGrace {
			t.Errorf("Update took %v on a held folder, want %v", took, listGrace)
		}
		p.assertOn("root", "folder2")
		p.assertShows("Loading…", true)

		if took := p.press("j"); took != 0 {
			t.Errorf("Update took %v, want no wait", took)
		}
		p.assertOn("root", "file1")
		p.assertShows("Loading…", false)

		release() // the answer of a folder no longer under the cursor
		p.assertPreview()

		p.press("k")
		p.assertPreview("inside")
	})
}

func TestModel_ThePreviewFillsInWhenTheListingAnswers(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		p := newProgram(t)
		p.src.children["folder2"] = []mockNode{{id: "inside", name: "Inside.mp3"}}
		release := p.holdListing("folder2")
		p.press("j")
		p.send(tea.WindowSizeMsg{Width: 100, Height: 30})

		release()

		p.assertPreview("inside")
		p.assertShows("Loading…", false)
		p.assertShows("Inside.mp3", true)
	})
}

func TestModel_ASlowFolderOpensWhenItsListingAnswers(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		p := newProgram(t)
		release := p.holdListing("folder1")

		if took := p.press("l"); took != listGrace {
			t.Errorf("Update took %v, want %v", took, listGrace)
		}
		p.assertOn("root", "folder1")
		p.assertShows("Opening Folder1…", true)
		if len(p.actions) != 0 {
			t.Errorf("actions = %v before the folder opened", p.actions)
		}

		release()

		p.assertOn("folder1", "subfolder")
		p.assertShows("Opening", false)
		want := []action.Action{NavigationChanged{CurrentPath: "/Folder1", SelectedName: "SubFolder"}}
		if !slices.Equal(p.actions, want) {
			t.Errorf("actions = %v, want %v", p.actions, want)
		}
	})
}

// The parent of the folder entered is the folder the navigator is in: it is
// not read a second time, a slow one would be waited for twice.
func TestModel_EnteringASlowFolderDoesNotListItsParentAgain(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		p := newProgram(t)
		before := p.src.listingsOf("root")

		p.press("l")

		p.assertOn("folder1", "subfolder")
		if got := p.src.listingsOf("root"); got != before {
			t.Errorf("root listed %d more times", got-before)
		}
		if len(p.nav.parentItems) != 3 || p.nav.parentCursor != 0 {
			t.Errorf("parent column = %d items, cursor %d; want root's 3, on folder1", len(p.nav.parentItems), p.nav.parentCursor)
		}
	})
}

func TestModel_TheLatestActionWinsOverAnOpening(t *testing.T) {
	cursorMoves := map[string]func(p *program){
		"j":           func(p *program) { p.press("j") },
		"end":         func(p *program) { p.send(tea.KeyPressMsg{Code: tea.KeyEnd}) },
		"wheel":       func(p *program) { p.send(tea.MouseWheelMsg{Button: tea.MouseWheelDown}) },
		"SelectByID":  func(p *program) { p.move(func() { p.nav.SelectByID("file1") }) },
		"FocusByName": func(p *program) { p.move(func() { p.nav.FocusByName("Folder2") }) },
	}
	for name, do := range cursorMoves {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				p := newProgram(t)
				release := p.holdListing("folder1")
				p.press("l")

				do(p)
				p.assertShows("Opening", false)
				selected := p.nav.SelectedID()
				release()

				p.assertOn("root", selected)
			})
		})
	}

	t.Run("another opening", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			p := newProgram(t)
			releaseFolder1 := p.holdListing("folder1")
			releaseFolder2 := p.holdListing("folder2")
			p.press("l")
			p.move(func() { _, _ = p.nav.NavigateTo("folder2") })
			p.assertShows("Opening folder2…", true)

			releaseFolder1()
			p.assertOn("root", "folder1")
			releaseFolder2()

			p.assertOn("folder2", "")
		})
	})

	t.Run("going to the parent", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			p := newProgram(t)
			p.press("l")
			p.src.children["subfolder"] = []mockNode{{id: "deep", name: "Deep.mp3"}}
			release := p.holdListing("subfolder")
			p.press("l")

			p.press("h")
			release()

			p.assertOn("root", "folder1")
		})
	})
}

func TestModel_ASlowParentOpensOnTheFolderItComesFrom(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		p := newProgram(t)
		p.press("j")
		p.press("l")
		release := p.holdListing("root")

		p.press("h")
		p.assertOn("folder2", "")
		p.assertShows("Opening Root…", true)
		release()

		p.assertOn("root", "folder2")
	})
}

func TestModel_ASlowLookupOpensOnTheNodeAskedFor(t *testing.T) {
	moves := map[string]func(nav *Model[mockNode], id string) (bool, error){
		"NavigateTo": (*Model[mockNode]).NavigateTo,
		"FocusByID":  (*Model[mockNode]).FocusByID,
	}
	for name, ask := range moves {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				p := newProgram(t)
				release := p.holdLookup("subfile")

				p.move(func() {
					if moving, err := ask(&p.nav, "subfile"); !moving || err != nil {
						t.Errorf("move = %v, %v; want true", moving, err)
					}
				})
				p.assertOn("root", "folder1")
				p.assertShows("Opening subfile…", true)
				release()

				p.assertOn("folder1", "subfile")
			})
		})
	}
}

func TestModel_ALateAnswerThatLeadsNowhereMovesNothing(t *testing.T) {
	broken := errors.New("the share is gone")
	tests := map[string]struct {
		id     string
		set    func(src *heldSource)
		failed bool
	}{
		"no such node":        {"nope", func(*heldSource) {}, false},
		"a failed lookup":     {"subfile", func(s *heldSource) { s.failing = map[string]error{"subfile": broken} }, true},
		"a failed listing":    {"subfile", func(s *heldSource) { s.unlistable = map[string]error{"folder1": broken} }, true},
		"a node with no home": {"root", func(*heldSource) {}, false},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				p := newProgram(t)
				tt.set(p.src)
				release := p.holdLookup(tt.id)
				p.move(func() { _, _ = p.nav.FocusByID(tt.id) })

				release()

				p.assertOn("root", "folder1")
				p.assertShows("Opening", false)
				var want []action.Action
				if tt.failed {
					want = []action.Action{NavigationFailed{Err: broken}}
				}
				if !slices.Equal(p.actions, want) {
					t.Errorf("actions = %v, want %v", p.actions, want)
				}
			})
		})
	}
}

func TestModel_ASlowRefreshKeepsTheCursorAndDropsWhatIsGone(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		p := newProgram(t)
		p.press("l")
		p.src.children["subfolder"] = []mockNode{{id: "deep", name: "Deep.mp3"}}
		releasePreview := p.holdListing("subfolder")
		p.press("j")
		p.press("k") // previews subfolder, held
		release := p.holdListing("folder1")
		p.delete("folder1", "subfolder")

		p.move(p.nav.Refresh)
		releasePreview()
		p.assertPreview() // the folder deleted is not previewed
		p.assertShows("Opening", false)
		p.press("j") // a cursor key leaves the refresh
		release()

		p.assertOn("folder1", "subfile")
		p.assertItems("subfile")
		if !slices.Equal(p.src.forgotten, []string{"folder1", "subfolder"}) {
			t.Errorf("listings forgotten = %v, want folder1 and subfolder: a read running may predate the delete", p.src.forgotten)
		}
	})
}

// Whatever is asked while the refresh after a delete is waited for, the entry
// deleted goes: when the refresh answers, or with the folder opened.
func TestModel_NothingAskedMeanwhileDropsARefresh(t *testing.T) {
	// deleted starts a program on root whose refresh after the delete of id is
	// held.
	deleted := func(t *testing.T, id string) (*program, func()) {
		t.Helper()
		p := newProgram(t)
		release := p.holdListing("root")
		p.delete("root", id)
		p.move(p.nav.Refresh)
		return p, release
	}
	t.Run("j, l, j", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			p, release := deleted(t, "folder1")

			p.press("j")
			p.press("l")
			p.press("j")
			release()

			p.assertOn("root", "file1")
			p.assertItems("folder2", "file1")
		})
	})

	t.Run("l twice", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			p, release := deleted(t, "file1")

			p.press("l")
			p.press("l")
			release()

			p.assertOn("folder1", "subfolder")
			if got := ids(p.nav.parentItems); !slices.Equal(got, []string{"folder1", "folder2"}) {
				t.Errorf("parent column = %v, want folder1 and folder2", got)
			}
		})
	})

	t.Run("going to a path that is not there", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			p, release := deleted(t, "file1")

			p.move(func() { _, _ = p.nav.NavigateTo("nope") })
			release()

			p.assertItems("folder1", "folder2")
		})
	})
}

// A refresh and an opening asked after it do not disturb each other, whichever
// answers first.
func TestModel_ARefreshAndAnOpeningWaitedForTogether(t *testing.T) {
	// both starts a program on root, on folder2, its refresh and the opening of
	// folder2 held apart.
	both := func(t *testing.T) (p *program, refresh, opening func()) {
		t.Helper()
		p = newProgram(t)
		p.press("j")
		refresh = p.holdListing("root")
		p.delete("root", "file1")
		p.move(p.nav.Refresh)
		p.letThrough("root")
		opening = p.holdListing("folder2")
		p.press("l")
		return p, refresh, opening
	}

	t.Run("the refresh first", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			p, refresh, opening := both(t)

			refresh()
			p.assertOn("root", "folder2")
			p.assertItems("folder1", "folder2")
			p.assertShows("Opening Folder2…", true)
			opening()

			p.assertOn("folder2", "")
		})
	})

	t.Run("the opening first", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			p, refresh, opening := both(t)

			opening()
			p.assertOn("folder2", "")
			refresh()

			p.assertOn("folder2", "")
			p.assertItems()
		})
	})
}

func TestModel_ANewRefreshReplacesTheOneWaitedFor(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		p := newProgram(t)
		first := p.holdListing("root")
		p.move(p.nav.Refresh)
		second := p.holdListing("root")
		p.delete("root", "file1")
		p.move(p.nav.Refresh)

		second()
		p.src.children["root"] = nil // what the first one reads
		first()

		p.assertItems("folder1", "folder2")
	})
}

// A refresh that fails empties the list and says nothing.
func TestModel_ASlowRefreshThatFailsEmptiesTheListSilently(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		p := newProgram(t)
		release := p.holdListing("root")
		p.move(p.nav.Refresh)
		p.src.unlistable = map[string]error{"root": errors.New("the share is gone")}
		p.press("j")
		p.press("k") // previews folder1
		p.assertPreview("subfolder", "subfile")
		p.actions = nil

		release()

		p.assertItems()
		p.assertPreview()
		if len(p.actions) != 0 {
			t.Errorf("actions = %v, want none", p.actions)
		}
	})
}

// Only a slow source is spared the second listing of the parent: any other is
// read again for the left column.
func TestModel_EnteringListsTheParentOfASourceThatIsNotSlow(t *testing.T) {
	source := newTestSourceWithParent()
	nav, err := New[mockNode](source)
	if err != nil {
		t.Fatalf("New() = %v", err)
	}
	source.children["root"] = source.children["root"][:1]

	nav, _ = nav.Update(tea.KeyPressMsg{Code: tea.KeyEnter})

	if got := ids(nav.parentItems); !slices.Equal(got, []string{"folder1"}) {
		t.Errorf("parent column = %v, want what root holds now", got)
	}
}

// A folder entered while a refresh is waited for reads its parent: the items
// shown may hold what was just deleted.
func TestModel_EnteringWhileARefreshWaitsListsTheParent(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		p := newProgram(t)
		release := p.holdListing("root")
		p.move(p.nav.Refresh)

		p.press("l")
		release()

		p.assertOn("folder1", "subfolder")
		if got := p.src.listingsOf("root"); got != 3 {
			t.Errorf("root listed %d times, want 3: New, the refresh, the parent of folder1", got)
		}
	})
}

func TestModel_HoldingAKeyOverSlowFoldersShowsTheLastOneOnly(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		p := newProgram(t)
		ids := []string{"a", "b", "c", "d", "e"}
		folders := make([]mockNode, 0, len(ids))
		releases := make([]func(), 0, len(ids))
		for _, id := range ids {
			folders = append(folders, mockNode{id: id, name: id, isContainer: true})
			p.src.children[id] = []mockNode{{id: "in-" + id, name: "in-" + id}}
		}
		p.src.children["root"] = folders
		p.move(p.nav.Refresh)
		for _, f := range folders[1:] {
			releases = append(releases, p.holdListing(f.id))
		}

		for range releases {
			if took := p.press("j"); took != listGrace {
				t.Errorf("Update took %v, want %v", took, listGrace)
			}
		}
		for _, release := range releases {
			release()
		}

		p.assertPreview("in-e")
	})
}

// held makes src list its folders once release is called, and counts the
// reads.
func held(src *FileSource) (release func(), reads func() int) {
	answer := make(chan struct{})
	var mu sync.Mutex
	n := 0
	src.readDir = func(path string) ([]os.DirEntry, error) {
		mu.Lock()
		n++
		mu.Unlock()
		<-answer
		return os.ReadDir(path)
	}
	return func() { close(answer) }, func() int {
		mu.Lock()
		defer mu.Unlock()
		return n
	}
}

func TestFileSourceChildren_AFolderBeingReadIsReadOnce(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		dir := t.TempDir()
		if err := os.Mkdir(filepath.Join(dir, "album"), 0o755); err != nil {
			t.Fatalf("mkdir: %v", err)
		}
		src, err := NewFileSource(dir)
		if err != nil {
			t.Fatalf("new file source: %v", err)
		}
		release, reads := held(src)
		var got [3][]FileNode
		var wg sync.WaitGroup
		list := func(i int) {
			wg.Go(func() { got[i], _ = src.Children(src.Root()) })
			synctest.Wait()
		}

		list(0)
		list(1)
		if n := reads(); n != 1 {
			t.Errorf("%d reads of a folder listed twice at once, want 1", n)
		}
		src.ForgetListing(src.Root())
		list(2)
		if n := reads(); n != 2 {
			t.Errorf("%d reads after ForgetListing, want 2", n)
		}

		release()
		wg.Wait()
		for i, nodes := range got {
			if len(nodes) != 1 || nodes[0].name != "album" {
				t.Errorf("listing %d = %v, want album", i, nodes)
			}
		}
		if &got[0][0] == &got[1][0] {
			t.Error("two callers share one slice")
		}
	})
}

// A folder on a disk that answers is listed, entered and left as with no read
// in the background. The bubble's clock stands still while the disk is read,
// however loaded the machine is.
func TestModel_AFolderThatAnswersIsOpenedInTheSameUpdate(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		dir := t.TempDir()
		album := filepath.Join(dir, "album")
		if err := os.MkdirAll(filepath.Join(album, "disc"), 0o755); err != nil {
			t.Fatalf("mkdir: %v", err)
		}
		src, err := NewFileSource(dir)
		if err != nil {
			t.Fatalf("new file source: %v", err)
		}
		nav, err := New[FileNode](src)
		if err != nil {
			t.Fatalf("New() = %v", err)
		}
		at := func(path, selected string) {
			t.Helper()
			if nav.CurrentPath() != path || nav.SelectedName() != selected {
				t.Errorf("navigator in %q on %q, want %q on %q", nav.CurrentPath(), nav.SelectedName(), path, selected)
			}
			if nav.Reads() != nil {
				t.Error("a read is kept")
			}
		}

		at(dir, "album")
		nav, _ = nav.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
		at(album, "disc")
		nav, _ = nav.Update(tea.KeyPressMsg{Code: tea.KeyLeft})
		at(dir, "album")
		if ok, err := nav.NavigateTo(filepath.Join(album, "disc")); !ok || err != nil {
			t.Fatalf("NavigateTo = %v, %v", ok, err)
		}
		at(filepath.Join(album, "disc"), "")
		if ok, err := nav.FocusByID(album); !ok || err != nil {
			t.Fatalf("FocusByID = %v, %v", ok, err)
		}
		at(dir, "album")
		nav.Refresh()
		at(dir, "album")
		if ok, err := nav.NavigateTo(filepath.Join(dir, "nope")); ok || err != nil {
			t.Errorf("NavigateTo a path that is not there = %v, %v; want false", ok, err)
		}
	})
}

func TestNew_ASlowPreviewDoesNotHoldIt(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		dir := t.TempDir()
		if err := os.Mkdir(filepath.Join(dir, "album"), 0o755); err != nil {
			t.Fatalf("mkdir: %v", err)
		}
		src, err := NewFileSource(dir)
		if err != nil {
			t.Fatalf("new file source: %v", err)
		}
		answer := make(chan struct{})
		src.readDir = func(path string) ([]os.DirEntry, error) {
			if filepath.Base(path) == "album" {
				<-answer
			}
			return os.ReadDir(path)
		}

		nav, err := New[FileNode](src)
		if err != nil {
			t.Fatalf("New() = %v", err)
		}

		reads := nav.Reads()
		if reads == nil {
			t.Fatal("no read kept for the preview")
		}
		close(answer)
		nav, _ = nav.Update(reads())
		if nav.previewing.Waiting() {
			t.Error("the preview is still waited for")
		}
	})
}
