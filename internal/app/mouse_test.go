package app

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/llehouerou/waves/internal/app/navctl"
	"github.com/llehouerou/waves/internal/core"
	"github.com/llehouerou/waves/internal/ui/action"
	"github.com/llehouerou/waves/internal/ui/librarybrowser"
	"github.com/llehouerou/waves/internal/ui/playerbar"
	"github.com/llehouerou/waves/internal/ui/queuepanel"
	"github.com/llehouerou/waves/internal/ui/search"
	"github.com/llehouerou/waves/internal/ui/testutil"
)

// cellOf returns the screen cell where text is drawn, the last time it is,
// failing the test when the screen does not show it.
func cellOf(t *testing.T, m Model, text string) (x, y int) {
	t.Helper()
	y = -1
	for i, line := range strings.Split(screen(m), "\n") {
		if before, _, found := strings.Cut(line, text); found {
			x, y = len([]rune(before)), i
		}
	}
	if y < 0 {
		t.Fatalf("%q is not on screen:\n%s", text, screen(m))
	}
	return x, y
}

// click presses then releases the left button on the cell where text is drawn.
func click(t *testing.T, m Model, text string) Model {
	t.Helper()
	x, y := cellOf(t, m, text)
	m, _ = updateModel(t, m, tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft})
	m, _ = updateModel(t, m, tea.MouseReleaseMsg{X: x, Y: y, Button: tea.MouseLeft})
	return m
}

// queueCursor is the index of the queue track the queue cursor is on: the
// track enter plays.
func queueCursor(t *testing.T, m Model) int {
	t.Helper()
	panel := *m.Layout.QueuePanel()
	panel.SetFocused(true)
	_, cmd := panel.Update(keyMsg("enter"))
	if cmd == nil {
		t.Fatal("enter on the queue starts nothing")
	}
	msg, _ := cmd().(action.Msg)
	jump, ok := msg.Action.(queuepanel.JumpToTrack)
	if !ok {
		t.Fatalf("enter on the queue asks %#v", msg)
	}
	return jump.Index
}

// A click on a queue track puts the cursor on it, side by side with the
// navigator or below it, scrolled or not, and focuses the queue.
func TestClick_PutsTheQueueCursorOnTheTrackClicked(t *testing.T) {
	for _, width := range []int{140, 100} { // side by side, then narrow
		m := playing(t, newSeededTestModel(t), playerbar.ModeCompact)
		m.Layout.ShowQueue()
		m.SetFocus(navctl.FocusNavigator)
		m, _ = updateModel(t, m, tea.WindowSizeMsg{Width: width, Height: 40})

		m = click(t, m, "Track 5 ")
		if !m.Navigation.IsQueueFocused() {
			t.Errorf("%d wide: the click does not focus the queue", width)
		}
		if got := queueCursor(t, m); got != 5 {
			t.Errorf("%d wide: click on Track 5 puts the cursor on track %d", width, got)
		}

		m, _ = updateModel(t, m, keyMsg("G")) // scroll to the end of the queue
		m = click(t, m, "Track 27 ")
		if got := queueCursor(t, m); got != 27 {
			t.Errorf("%d wide, scrolled: click on Track 27 puts the cursor on track %d", width, got)
		}
	}
}

// A click on the navigator gives it the focus back.
func TestClick_FocusesTheNavigator(t *testing.T) {
	m := playing(t, newSeededTestModel(t), playerbar.ModeCompact)
	m.Layout.ShowQueue()
	m.SetFocus(navctl.FocusQueue)
	m, _ = updateModel(t, m, tea.WindowSizeMsg{Width: 140, Height: 40})

	m = click(t, m, "Album Track 2")

	if !m.Navigation.IsNavigatorFocused() {
		t.Error("a click on the navigator does not focus it")
	}
}

// A click on a library browser row selects it, in its column.
func TestClick_SelectsTheLibraryBrowserRowClicked(t *testing.T) {
	m := inLibraryMode(t, navctl.LibraryModeBrowser)
	m, _ = updateModel(t, m, tea.WindowSizeMsg{Width: 140, Height: 40})

	m = click(t, m, "Album Track 2")

	browser := m.Navigation.LibraryBrowser()
	if browser.ActiveColumn() != librarybrowser.ColumnTracks {
		t.Errorf("active column = %v, want the tracks", browser.ActiveColumn())
	}
	if track := browser.SelectedTrack(); track == nil || track.Title != "Album Track 2" {
		t.Errorf("selected track = %+v, want Album Track 2", track)
	}
}

// A click on a download selects it.
func TestClick_SelectsTheDownloadClicked(t *testing.T) {
	m, _ := newDownloadsTestModel(t)
	other := bobsAlbum()
	other.MBReleaseGroupID, other.MBAlbumTitle, other.SlskdDirectory = "rg2", "Secret Name", `@@bob\Music\Other`
	other.Files = []core.DownloadFile{{Filename: `@@bob\Music\Other\01.flac`, Size: 3}}
	for _, d := range []core.Download{bobsAlbum(), other} {
		if _, err := m.Core.Downloads().Queue(d); err != nil {
			t.Fatalf("queue: %v", err)
		}
		m = pumpUntil[ServiceDownloadsChangedMsg](t, m)
	}
	m.Navigation.SetViewMode(navctl.ViewDownloads)
	m.SetFocus(navctl.FocusNavigator)
	m, _ = updateModel(t, m, tea.WindowSizeMsg{Width: 140, Height: 40})

	for _, title := range []string{"Secret Name", "Trust"} {
		m = click(t, m, title)
		if d := m.DownloadsView.SelectedDownload(); d == nil || d.MBAlbumTitle != title {
			t.Errorf("click on %s selects %+v", title, d)
		}
	}
}

// The wheel scrolls the panel under the pointer and leaves the focus alone.
func TestWheel_ScrollsThePanelUnderThePointer(t *testing.T) {
	m := playing(t, newSeededTestModel(t), playerbar.ModeCompact)
	m.Layout.ShowQueue()
	m.SetFocus(navctl.FocusNavigator)
	m, _ = updateModel(t, m, tea.WindowSizeMsg{Width: 140, Height: 40})

	x, y := cellOf(t, m, "Track 5 ")
	for range 3 {
		m, _ = updateModel(t, m, tea.MouseWheelMsg{X: x, Y: y, Button: tea.MouseWheelDown})
	}

	if !m.Navigation.IsNavigatorFocused() {
		t.Error("the wheel moves the focus")
	}
	if got := queueCursor(t, m); got != 3 {
		t.Errorf("three wheel steps over the queue put its cursor on track %d, want 3", got)
	}
}

// While a popup is open, the panels under it take no click.
func TestClick_UnderAPopupDoesNothing(t *testing.T) {
	m := playing(t, newSeededTestModel(t), playerbar.ModeCompact)
	m.Layout.ShowQueue()
	m.SetFocus(navctl.FocusNavigator)
	m, _ = updateModel(t, m, tea.WindowSizeMsg{Width: 140, Height: 40})
	x, y := cellOf(t, m, "Track 5 ")
	m, _ = updateModel(t, m, keyMsg("?"))

	m, _ = updateModel(t, m, tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft})

	if !m.Navigation.IsNavigatorFocused() {
		t.Error("a click under the help popup focuses the queue")
	}
}

// The wheel turns what the help popup shows, filtered or not, and leaves the
// panels under it where they are. Nothing else of the mouse does anything.
func TestWheel_ScrollsTheOpenHelpPopup(t *testing.T) {
	m := playing(t, newSeededTestModel(t), playerbar.ModeCompact)
	m.Layout.ShowQueue()
	m.SetFocus(navctl.FocusNavigator)
	m, _ = updateModel(t, m, tea.WindowSizeMsg{Width: 140, Height: 24})
	m, _ = updateModel(t, m, keyMsg("?"))

	turn := func(button tea.MouseButton) {
		for range 3 {
			m, _ = updateModel(t, m, tea.MouseWheelMsg{X: 70, Y: 12, Button: button})
		}
	}
	for _, list := range []struct {
		name string
		keys []string // typed in the help before the wheel turns
	}{{"the whole list", nil}, {"filtered", []string{"/", "e"}}} {
		for _, key := range list.keys {
			m, _ = updateModel(t, m, keyMsg(key))
		}
		opened := screen(m)

		turn(tea.MouseWheelDown)
		if screen(m) == opened {
			t.Errorf("%s: three notches down do not turn the help", list.name)
		}
		turn(tea.MouseWheelUp)
		if got := screen(m); got != opened {
			t.Errorf("%s: three notches up do not bring the help back:\n%s\nwant:\n%s", list.name, got, opened)
		}
	}

	turn(tea.MouseWheelDown)
	scrolled := screen(m)
	for _, msg := range []tea.MouseMsg{
		tea.MouseClickMsg{X: 70, Y: 12, Button: tea.MouseLeft},
		tea.MouseMotionMsg{X: 70, Y: 12},
		tea.MouseWheelMsg{X: 70, Y: 12, Button: tea.MouseWheelLeft},
		tea.MouseWheelMsg{X: 70, Y: 12, Button: tea.MouseWheelRight},
	} {
		m, _ = updateModel(t, m, msg)
		if got := screen(m); got != scrolled {
			t.Errorf("%#v turns the help:\n%s\nwant:\n%s", msg, got, scrolled)
		}
	}
	if !m.Navigation.IsNavigatorFocused() {
		t.Error("the mouse moves the focus under the popup")
	}
}

// searchItem is a search result of a name, for a test of the search overlay.
type searchItem string

func (s searchItem) FilterValue() string { return string(s) }

func (s searchItem) DisplayText() string { return string(s) }

// The wheel walks the search results while the search is open.
func TestWheel_WalksTheSearchResults(t *testing.T) {
	m := newSeededTestModel(t)
	m, _ = updateModel(t, m, tea.WindowSizeMsg{Width: 120, Height: 40})
	m.Input.StartLocalSearch([]search.Item{searchItem("Album Artist"), searchItem("Other Artist")})

	// The search marks the result its cursor is on with "> ".
	for _, step := range []struct {
		button tea.MouseButton
		want   string
	}{{tea.MouseWheelDown, "Other Artist"}, {tea.MouseWheelUp, "Album Artist"}} {
		m, _ = updateModel(t, m, tea.MouseWheelMsg{X: 60, Y: 10, Button: step.button})
		if view := testutil.StripANSI(m.Input.SearchView()); !testutil.ContainsLine(view, "> "+step.want) {
			t.Errorf("the wheel marks no %q:\n%s", step.want, view)
		}
	}
}
