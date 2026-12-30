package app

import (
	"database/sql"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/llehouerou/waves/internal/app/navctl"
	"github.com/llehouerou/waves/internal/core"
	"github.com/llehouerou/waves/internal/errmsg"
	"github.com/llehouerou/waves/internal/ui/action"
	"github.com/llehouerou/waves/internal/ui/albumview"
	"github.com/llehouerou/waves/internal/ui/queuepanel"
	"github.com/llehouerou/waves/internal/ui/testutil"
)

const readingLine = "Reading folder"

// musicDir makes the folder the tests queue from. The files have no tags to
// read: each gives a track titled by its name.
//
//	a/a1.mp3  b/b1.mp3  b/b2.mp3  empty/  r1.mp3  r2.mp3
func musicDir(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	mkdirs(t, dir, "a", "b", "empty")
	for _, name := range []string{"a/a1.mp3", "b/b1.mp3", "b/b2.mp3", "r1.mp3", "r2.mp3"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("x"), 0o600); err != nil {
			t.Fatalf("write %s: %v", name, err)
		}
	}
	return dir
}

// newReadingModel is a model in the Files view of dir, playing old1 of a queue
// of old1 and old2, added one after the other so that there is an edit to undo.
func newReadingModel(t *testing.T, dir string) Model {
	t.Helper()
	m := newFilesModel(t, dir, "r1.mp3")
	m.Core.Playback().AddTracks(core.Track{Path: "/old1.mp3"})
	m.Core.Playback().AddTracks(core.Track{Path: "/old2.mp3"})
	if err := m.Core.Playback().Play(); err != nil {
		t.Fatalf("play: %v", err)
	}
	return m
}

// asked is what a key that reads files asked for, not handed to the model yet:
// the tracks read, and the delay after which a read is said to be under way.
type asked struct{ read, delay tea.Msg }

// ask presses key on the entry name of the Files view.
func ask(t *testing.T, m Model, name, key string) (Model, asked) {
	t.Helper()
	m = focusFile(t, m, name)
	m.SetFocus(navctl.FocusNavigator)
	m, cmd := updateModel(t, m, keyMsg(key))
	if cmd == nil {
		t.Fatalf("%s on %s returns no command", key, name)
	}
	// The read is the first command of each batch: the delay, a tick the test
	// would wait out, is made from the request's ID instead.
	// What is batched beside that batch is what the Files view asked for.
	var reads []tea.Cmd
	msg := cmd()
	for batch, ok := msg.(tea.BatchMsg); ok; batch, ok = msg.(tea.BatchMsg) {
		msg = batch[0]()
		if _, nested := msg.(tea.BatchMsg); nested {
			reads = append(reads, batch[1:]...)
		}
	}
	read, ok := msg.(QueueReadMsg)
	if !ok {
		t.Fatalf("%s on %s asked for no read: %#v", key, name, msg)
	}
	return deliverReads(t, m, tea.Batch(reads...)), asked{read: read, delay: readingDelayMsg{id: read.ID}}
}

func land(t *testing.T, m Model, msg tea.Msg) Model {
	t.Helper()
	m, _ = updateModel(t, m, msg)
	return m
}

func queued(m Model) []string {
	tracks := m.Core.Playback().QueueTracks()
	names := make([]string, len(tracks))
	for i, track := range tracks {
		names[i] = filepath.Base(track.Path)
	}
	return names
}

func assertQueued(t *testing.T, m Model, want ...string) {
	t.Helper()
	if got := queued(m); !slices.Equal(got, want) {
		t.Errorf("queue = %v, want %v", got, want)
	}
}

func saysReading(m Model) int {
	return strings.Count(testutil.StripANSI(m.View().Content), readingLine)
}

func TestQueueRead_AddsLandInTheOrderAsked(t *testing.T) {
	m := newReadingModel(t, musicDir(t))
	m, a := ask(t, m, "a", "a")
	m, b := ask(t, m, "b", "a")

	m = land(t, m, b.read)
	assertQueued(t, m, "old1.mp3", "old2.mp3")
	m = land(t, m, a.read)

	assertQueued(t, m, "old1.mp3", "old2.mp3", "a1.mp3", "b1.mp3", "b2.mp3")
}

func TestQueueRead_AnAddAskedDuringAReplaceLandsAfterIt(t *testing.T) {
	dir := musicDir(t)
	m := newReadingModel(t, dir)
	m, replace := ask(t, m, "r2.mp3", keyEnter)
	m, add := ask(t, m, "a", "a")

	m = land(t, m, add.read)
	assertQueued(t, m, "old1.mp3", "old2.mp3")
	m = land(t, m, replace.read)

	assertQueued(t, m, "r1.mp3", "r2.mp3", "a1.mp3")
	want := filepath.Join(dir, "r2.mp3")
	if got := testPlayer(m.Core).PlayCalls(); got[len(got)-1] != want {
		t.Errorf("played = %v, want %s last", got, want)
	}
}

// The queue panel's cursor goes to the track an Enter starts.
func TestQueueRead_EnterPutsTheCursorOnThePlayingTrack(t *testing.T) {
	m := showQueuePanel(t, newReadingModel(t, musicDir(t)))
	m, replace := ask(t, m, "r2.mp3", keyEnter)

	m = land(t, m, replace.read)

	m.SetFocus(navctl.FocusQueue)
	got := emitted(t, m, "d")
	if remove, ok := got.(queuepanel.RemoveTracks); !ok || !slices.Equal(remove.Indices, []int{1}) {
		t.Errorf("d emitted %#v, want the removal of row 1, the track playing", got)
	}
}

// A waiting add leaves the queue panel's cursor where the user browses.
func TestQueueRead_ALateAddLeavesTheCursorAlone(t *testing.T) {
	m := showQueuePanel(t, newReadingModel(t, musicDir(t)))
	m, add := ask(t, m, "a", "a")
	m.SetFocus(navctl.FocusQueue)
	m = land(t, m, keyMsg("j"))

	m = land(t, m, add.read)

	got := emitted(t, m, "d")
	if remove, ok := got.(queuepanel.RemoveTracks); !ok || !slices.Equal(remove.Indices, []int{1}) {
		t.Errorf("d emitted %#v, want the removal of row 1, the one browsed to", got)
	}
}

// Enter on a folder queues it and still opens it.
func TestQueueRead_EnterOnAFolderReplacesAndOpensIt(t *testing.T) {
	dir := musicDir(t)
	m := newReadingModel(t, dir)

	m, replace := ask(t, m, "b", keyEnter)
	if got, want := m.Navigation.FileNav().CurrentPath(), filepath.Join(dir, "b"); got != want {
		t.Errorf("files view in %s, want %s", got, want)
	}
	m = land(t, m, replace.read)

	assertQueued(t, m, "b1.mp3", "b2.mp3")
}

func queueAction(t *testing.T, m Model, a action.Action) Model {
	t.Helper()
	m, _ = updateModel(t, m, queuepanel.ActionMsg(a))
	return m
}

// pressQueuePanel presses key in the queue panel and handles what it emits.
func pressQueuePanel(t *testing.T, m Model, key string) Model {
	t.Helper()
	m = showQueuePanel(t, m)
	return queueAction(t, m, emitted(t, m, key))
}

// A replace still being read is cancelled by a newer command: its tracks
// change nothing when they land, and nothing starts.
func TestQueueRead_ANewerCommandCancelsAReplace(t *testing.T) {
	old := []string{"old1.mp3", "old2.mp3"}
	cases := []struct {
		name   string
		cancel func(t *testing.T, m Model) Model
		want   []string
	}{
		{"stop", func(t *testing.T, m Model) Model { return land(t, m, keyMsg("s")) }, old},
		{"pause", func(t *testing.T, m Model) Model { return land(t, m, keyMsg("space")) }, old},
		{"next", func(t *testing.T, m Model) Model { return land(t, m, keyMsg("pgdown")) }, old},
		{"jump in the queue panel", func(t *testing.T, m Model) Model {
			return queueAction(t, m, queuepanel.JumpToTrack{Index: 1})
		}, old},
		{"clear", func(t *testing.T, m Model) Model { return pressQueuePanel(t, m, "c") }, []string{"old1.mp3"}},
		{"undo", func(t *testing.T, m Model) Model { return land(t, m, keyMsg("ctrl+z")) }, old},
		{"redo", func(t *testing.T, m Model) Model { return land(t, m, keyMsg("ctrl+y")) }, old},
		{"MPRIS stop", func(_ *testing.T, m Model) Model { _ = m.Core.Playback().Stop(); return m }, old},
		{"MPRIS pause", func(_ *testing.T, m Model) Model { _ = m.Core.Playback().Pause(); return m }, old},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			m := newReadingModel(t, musicDir(t))
			m, replace := ask(t, m, "r2.mp3", keyEnter)

			m = c.cancel(t, m)
			played := len(testPlayer(m.Core).PlayCalls())
			m = land(t, m, replace.read)

			assertQueued(t, m, c.want...)
			if got := testPlayer(m.Core).PlayCalls(); len(got) != played {
				t.Errorf("the cancelled replace started %v", got[played:])
			}
		})
	}
}

// What a track, the radio or the user does without asking for another track
// leaves a replace to land.
func TestQueueRead_AReplaceSurvivesWhatDoesNotStartOrStop(t *testing.T) {
	cases := []struct {
		name string
		do   func(t *testing.T, m Model) Model
	}{
		{"volume", func(t *testing.T, m Model) Model { return land(t, m, keyMsg("-")) }},
		{"repeat mode", func(t *testing.T, m Model) Model { return land(t, m, keyMsg("R")) }},
		{"seek", func(_ *testing.T, m Model) Model { _ = m.Core.Playback().Seek(time.Second); return m }},
		{"removal", func(t *testing.T, m Model) Model {
			return queueAction(t, m, queuepanel.RemoveTracks{Indices: []int{1}})
		}},
		{"move", func(t *testing.T, m Model) Model {
			return queueAction(t, m, queuepanel.MoveTracks{Indices: []int{1}, Delta: -1})
		}},
		{"radio fill", func(_ *testing.T, m Model) Model {
			m.Core.Playback().AddTracks(core.Track{Path: "/radio.mp3"})
			return m
		}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			m := newReadingModel(t, musicDir(t))
			m, replace := ask(t, m, "r2.mp3", keyEnter)

			m = c.do(t, m)
			m = land(t, m, replace.read)

			assertQueued(t, m, "r1.mp3", "r2.mp3")
		})
	}
}

// An add whose replace is cancelled, fails or reads nothing is still kept.
func TestQueueRead_AnAddIsKeptWhenTheReplaceAfterItChangesNothing(t *testing.T) {
	cases := []struct {
		name string
		then func(t *testing.T, m Model, replace asked) Model
		file string
	}{
		{"cancelled", func(t *testing.T, m Model, replace asked) Model {
			m = land(t, m, keyMsg("s"))
			return land(t, m, replace.read)
		}, "r2.mp3"},
		{"reads nothing", func(t *testing.T, m Model, replace asked) Model {
			return land(t, m, replace.read)
		}, "empty"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			m := newReadingModel(t, musicDir(t))
			m, add := ask(t, m, "a", "a")
			m, replace := ask(t, m, c.file, keyEnter)

			m = c.then(t, m, replace)
			m = land(t, m, add.read)

			assertQueued(t, m, "old1.mp3", "old2.mp3", "a1.mp3")
		})
	}
}

// A replace takes the place of what was asked before it, without waiting.
func TestQueueRead_AReplaceDropsWhatWasAskedBeforeIt(t *testing.T) {
	m := newReadingModel(t, musicDir(t))
	m, add := ask(t, m, "a", "a")
	m, replace := ask(t, m, "r2.mp3", keyEnter)

	m = land(t, m, replace.read)
	assertQueued(t, m, "r1.mp3", "r2.mp3")
	m = land(t, m, add.read)

	assertQueued(t, m, "r1.mp3", "r2.mp3")
}

func TestQueueRead_ANewerReplaceCancelsAnOlderOne(t *testing.T) {
	dir := musicDir(t)
	m := newReadingModel(t, dir)
	m, first := ask(t, m, "r2.mp3", keyEnter)
	m, second := ask(t, m, "b", keyEnter)

	m = land(t, m, first.read)
	assertQueued(t, m, "old1.mp3", "old2.mp3")
	m = land(t, m, second.read)

	assertQueued(t, m, "b1.mp3", "b2.mp3")
}

// Undo with a request pending cancels the newest one, and undoes no edit.
func TestQueueRead_UndoCancelsTheNewestPendingRequest(t *testing.T) {
	m := newReadingModel(t, musicDir(t))
	m, a := ask(t, m, "a", "a")
	m, b := ask(t, m, "b", "a")

	m = land(t, m, keyMsg("ctrl+z"))
	assertQueued(t, m, "old1.mp3", "old2.mp3")
	m = land(t, m, b.read)
	m = land(t, m, a.read)
	assertQueued(t, m, "old1.mp3", "old2.mp3", "a1.mp3")

	m = land(t, m, keyMsg("ctrl+z"))
	assertQueued(t, m, "old1.mp3", "old2.mp3")
}

// The library's tracks are in hand, but their add keeps its place behind the
// folder still being read, and their replace drops it.
func TestQueueRead_ALibraryQueueActionWhileAFolderIsRead(t *testing.T) {
	for _, tt := range []struct {
		name    string
		replace bool
		want    []string
	}{
		{"add", false, []string{"a1.mp3", "1.mp3", "2.mp3"}},
		{"replace", true, []string{"1.mp3", "2.mp3"}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			m := newLibraryTestModel(t, func(db *sql.DB) {
				insertSingleAlbum(t, db, "Album Artist", "Album Title", 2)
			})
			m = showFiles(t, m, musicDir(t), "a")
			m, add := ask(t, m, "a", "a")

			m = land(t, m, action.Msg{Source: "albumview", Action: albumview.QueueAlbum{
				AlbumArtist: "Album Artist", Album: "Album Title", Replace: tt.replace,
			}})
			m = land(t, m, add.read)

			assertQueued(t, m, tt.want...)
		})
	}
}

// removeFolderAndAsk presses Enter on a file whose folder is gone by the time
// it is read.
func removeFolderAndAsk(t *testing.T) (Model, asked) {
	t.Helper()
	dir := musicDir(t)
	m := newReadingModel(t, dir)
	if err := os.RemoveAll(dir); err != nil {
		t.Fatal(err)
	}
	return ask(t, m, "r2.mp3", keyEnter)
}

func TestQueueRead_AFailedReadIsToldUnlessItsRequestWasCancelled(t *testing.T) {
	m, replace := removeFolderAndAsk(t)
	m = land(t, m, replace.read)
	if got, want := m.Popups.ErrorMsg(), errmsg.Format(errmsg.OpQueueAdd, os.ErrNotExist); got == "" ||
		!strings.HasPrefix(got, strings.TrimSuffix(want, os.ErrNotExist.Error())) {
		t.Errorf("error popup = %q, want the failure to add to the queue", got)
	}
	assertQueued(t, m, "old1.mp3", "old2.mp3")

	m, replace = removeFolderAndAsk(t)
	m = land(t, m, keyMsg("s"))
	m = land(t, m, replace.read)
	if got := m.Popups.ErrorMsg(); got != "" {
		t.Errorf("error popup of a cancelled request = %q, want none", got)
	}
}

func TestQueueRead_SaysItReadsOnceAReadHasLasted(t *testing.T) {
	m := newReadingModel(t, musicDir(t))
	m, a := ask(t, m, "a", "a")
	m, b := ask(t, m, "b", "a")
	if n := saysReading(m); n != 0 {
		t.Errorf("says it reads %d times right after the key, want none", n)
	}

	m = land(t, m, a.delay)
	m = land(t, m, b.delay)
	if n := saysReading(m); n != 1 {
		t.Errorf("says it reads %d times with two reads under way, want once", n)
	}
	m = land(t, m, a.read)
	if n := saysReading(m); n != 1 {
		t.Errorf("says it reads %d times with a read under way, want once", n)
	}
	m = land(t, m, b.read)
	if n := saysReading(m); n != 0 {
		t.Errorf("still says it reads once every read landed (%d)", n)
	}
}

func TestQueueRead_AQuickReadSaysNothing(t *testing.T) {
	m := newReadingModel(t, musicDir(t))
	m, a := ask(t, m, "a", "a")

	m = land(t, m, a.read)
	m = land(t, m, a.delay)

	if n := saysReading(m); n != 0 {
		t.Errorf("says it reads after the read landed (%d)", n)
	}
}

func TestQueueRead_TheMessageGoesWithACancelledRead(t *testing.T) {
	m := newReadingModel(t, musicDir(t))
	m, replace := ask(t, m, "r2.mp3", keyEnter)
	m = land(t, m, replace.delay)
	if n := saysReading(m); n != 1 {
		t.Fatalf("says it reads %d times, want once", n)
	}

	m = land(t, m, keyMsg("s"))

	if n := saysReading(m); n != 0 {
		t.Errorf("still says it reads after the read was cancelled (%d)", n)
	}
}

// MPRIS Previous on the first track emits no event: the tick is what finds the
// replace cancelled, and it redraws what the message took.
func TestQueueRead_ATickAfterAnMPRISCancelRedrawsThePanels(t *testing.T) {
	m := newReadingModel(t, musicDir(t))
	m = land(t, m, tea.WindowSizeMsg{Width: 120, Height: 40})
	m, replace := ask(t, m, "r2.mp3", keyEnter)
	before := testutil.StripANSI(m.View().Content)
	m = land(t, m, replace.delay)

	if err := m.Core.Playback().Previous(); err != nil {
		t.Fatal(err)
	}
	m = land(t, m, TickMsg{Gen: m.tickGen})

	if got := testutil.StripANSI(m.View().Content); got != before {
		t.Errorf("the screen after the tick:\n%s\nwant it as before the message:\n%s", got, before)
	}
}

// A replace cancelled since the last message is not what undo cancels.
func TestQueueRead_UndoAfterAnMPRISCancelUndoesTheLastEdit(t *testing.T) {
	m := newReadingModel(t, musicDir(t))
	m, _ = ask(t, m, "r2.mp3", keyEnter)
	if err := m.Core.Playback().Pause(); err != nil {
		t.Fatal(err)
	}

	m = land(t, m, keyMsg("ctrl+z"))

	assertQueued(t, m, "old1.mp3")
}

// The quit key applies nothing, not even an add its message would unblock.
func TestQueueRead_QuitAppliesNoWaitingAdd(t *testing.T) {
	m := newReadingModel(t, musicDir(t))
	m, _ = ask(t, m, "r2.mp3", keyEnter)
	m, add := ask(t, m, "a", "a")
	m = land(t, m, add.read)
	if err := m.Core.Playback().Stop(); err != nil {
		t.Fatal(err)
	}

	m = land(t, m, keyMsg("q"))

	assertQueued(t, m, "old1.mp3", "old2.mp3")
}

// A clear drops what is pending even on an empty queue.
func TestQueueRead_ClearOfAnEmptyQueueDropsThePendingAdd(t *testing.T) {
	m := newFilesModel(t, musicDir(t), "a")
	m, a := ask(t, m, "a", "a")

	m = pressQueuePanel(t, m, "c")
	m = land(t, m, a.read)

	assertQueued(t, m)
}

// heldRead presses `a` on a folder holding a file that cannot be read until it
// is fed, checks that Update returned meanwhile, and runs the read. It returns
// what gives the read's result, feeding the file until then.
func heldRead(t *testing.T) (m Model, result func() tea.Msg) {
	t.Helper()
	dir := musicDir(t)
	held := filepath.Join(dir, "a", "held.mp3")
	if err := syscall.Mkfifo(held, 0o600); err != nil {
		t.Fatalf("mkfifo: %v", err)
	}
	m = newReadingModel(t, dir)
	m = focusFile(t, m, "a")

	type updated struct {
		m   tea.Model
		cmd tea.Cmd
	}
	answered := make(chan updated, 1)
	go func() {
		next, cmd := m.Update(keyMsg("a"))
		answered <- updated{next, cmd}
	}()
	var u updated
	select {
	case u = <-answered:
	case <-time.After(5 * time.Second):
		t.Fatal("Update waits for the files to be read")
	}
	next, ok := u.m.(Model)
	if !ok || u.cmd == nil {
		t.Fatalf("Update returned %T and command %v", u.m, u.cmd)
	}

	read := make(chan tea.Msg, 1)
	batch, ok := u.cmd().(tea.BatchMsg)
	if !ok {
		t.Fatal("`a` asked for no batch of commands")
	}
	for _, cmd := range batch {
		go func() {
			if msg, ok := cmd().(QueueReadMsg); ok {
				read <- msg
			}
		}()
	}
	return next, func() tea.Msg { return feedRead(t, held, read) }
}

// feedRead writes to the FIFO at path until the read of it is through: a read
// that cannot parse what it got may open the file again.
func feedRead(t *testing.T, path string, read <-chan tea.Msg) tea.Msg {
	t.Helper()
	deadline := time.After(5 * time.Second)
	for {
		opened := make(chan *os.File, 1)
		go func() {
			// Opening this end returns once the read has opened the other.
			w, _ := os.OpenFile(path, os.O_WRONLY, 0) //nolint:errcheck // a nil file ignores the write below
			opened <- w
		}()
		select {
		case w := <-opened:
			_, _ = w.WriteString("not audio") //nolint:errcheck // the reader may be gone already
			w.Close()
		case msg := <-read:
			// Let the writer still waiting for a reader go.
			r, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NONBLOCK, 0)
			if err != nil {
				t.Fatal(err)
			}
			(<-opened).Close()
			r.Close()
			return msg
		case <-deadline:
			t.Fatal("the read of the held file is not through")
		}
	}
}

func TestQueueRead_UpdateReturnsBeforeTheReadEnds(t *testing.T) {
	m, read := heldRead(t)
	assertQueued(t, m, "old1.mp3", "old2.mp3")

	m = land(t, m, read())

	assertQueued(t, m, "old1.mp3", "old2.mp3", "a1.mp3", "held.mp3")
}

// Quitting waits for no read, and a read that lands then changes no queue.
func TestQueueRead_QuitWaitsForNoRead(t *testing.T) {
	m, read := heldRead(t)

	closing, quit := updateModel(t, m, keyMsg("q"))
	ended := make(chan tea.Msg, 1)
	go func() { ended <- quit() }()
	select {
	case <-ended:
	case <-time.After(5 * time.Second):
		t.Fatal("quitting waits for the read")
	}
	closing = land(t, closing, read())

	assertQueued(t, closing, "old1.mp3", "old2.mp3")
}
