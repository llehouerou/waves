package app

import (
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/llehouerou/waves/internal/app/navctl"
	"github.com/llehouerou/waves/internal/app/popupctl"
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

// The wheel turns nothing over an error or a scan report, which show nothing to
// turn, and neither is dismissed by it.
func TestWheel_TurnsNothingOverAnErrorOrAScanReport(t *testing.T) {
	m := playing(t, newSeededTestModel(t), playerbar.ModeCompact)
	m.Layout.ShowQueue()
	m.SetFocus(navctl.FocusNavigator)
	m, _ = updateModel(t, m, tea.WindowSizeMsg{Width: 140, Height: 24})

	turn := func(m Model) Model {
		for range 3 {
			m, _ = updateModel(t, m, tea.MouseWheelMsg{X: 70, Y: 12, Button: tea.MouseWheelDown})
		}
		return m
	}

	t.Run("an error", func(t *testing.T) {
		m.Popups.ShowError("Failed to play")
		before := screen(m)

		m = turn(m)

		if got := screen(m); got != before {
			t.Errorf("the wheel turns the error popup:\n%s\nwant:\n%s", got, before)
		}
		if m.Popups.ErrorMsg() == "" {
			t.Error("the wheel dismisses the error")
		}
	})

	t.Run("a scan report", func(t *testing.T) {
		m.Popups.ShowScanReport(&core.ScanStats{})
		before := screen(m)

		m = turn(m)

		if got := screen(m); got != before {
			t.Errorf("the wheel turns the scan report:\n%s\nwant:\n%s", got, before)
		}
		if !m.Popups.IsVisible(popupctl.ScanReport) {
			t.Error("the wheel closes the scan report")
		}
	})
}

// The wheel over the player bar steps the volume while a popup is open: the
// player bar is its own zone below the popups, which open above it.
func TestWheel_StepsTheVolumeOverThePlayerBarWithAPopupOpen(t *testing.T) {
	m := playing(t, newSeededTestModel(t), playerbar.ModeCompact)
	m.Layout.ShowQueue()
	m.SetFocus(navctl.FocusNavigator)
	m, _ = updateModel(t, m, tea.WindowSizeMsg{Width: 140, Height: 24})
	m.Popups.ShowError("Failed to play")

	for _, input := range []struct {
		name   string
		button tea.MouseButton
		up     bool
	}{
		{"wheel up", tea.MouseWheelUp, true},
		{"wheel down", tea.MouseWheelDown, false},
	} {
		player := testPlayer(m.Core)
		player.SetVolume(0.5)
		m.LastVolumeScrollTime = time.Time{} // past the debounce

		m, _ = updateModel(t, m, tea.MouseWheelMsg{
			X: 70, Y: m.PlayerBarRow() - 1, Button: input.button,
		})

		if got := player.Volume(); (got > 0.5) != input.up || got == 0.5 {
			t.Errorf("%s over the player bar with a popup open: volume %v from 0.5, want up %v", input.name, got, input.up)
		}
	}
}

// The wheel turns what the help popup shows, and leaves the panels under it
// where they are.
func TestWheel_ScrollsTheOpenHelpPopup(t *testing.T) {
	m := playing(t, newSeededTestModel(t), playerbar.ModeCompact)
	m.Layout.ShowQueue()
	m.SetFocus(navctl.FocusNavigator)
	m, _ = updateModel(t, m, tea.WindowSizeMsg{Width: 140, Height: 24})

	m, _ = updateModel(t, m, keyMsg("?"))
	if active := m.Popups.ActivePopup(); active != popupctl.Help {
		t.Fatalf("popup open = %v, want the help", active)
	}
	opened := screen(m)

	for range 5 {
		m, _ = updateModel(t, m, tea.MouseWheelMsg{X: 70, Y: 12, Button: tea.MouseWheelDown})
	}
	if scrolled := screen(m); scrolled == opened {
		t.Error("five notches down do not turn the help popup")
	}
	if !m.Navigation.IsNavigatorFocused() {
		t.Error("the wheel moves the focus")
	}

	for range 5 {
		m, _ = updateModel(t, m, tea.MouseWheelMsg{X: 70, Y: 12, Button: tea.MouseWheelUp})
	}
	if got := screen(m); got != opened {
		t.Errorf("five notches up do not bring the help back:\n%s\nwant:\n%s", got, opened)
	}
}

// searchItem is a search result of a name, for a test of the search overlay.
type searchItem string

func (s searchItem) FilterValue() string { return string(s) }

func (s searchItem) DisplayText() string { return string(s) }

// The wheel walks the search results while the search is open, and the panels
// under it take nothing.
func TestWheel_WalksTheSearchResults(t *testing.T) {
	m := newSeededTestModel(t)
	m, _ = updateModel(t, m, tea.WindowSizeMsg{Width: 120, Height: 40})
	m.Input.StartLocalSearch([]search.Item{searchItem("Album Artist"), searchItem("Other Artist"), searchItem("Third Artist")})

	// The search marks the result its cursor is on with "> ", the prompt of the
	// input line being "> " too and the query empty.
	steps := []struct {
		name string
		msg  tea.MouseMsg
		want string
	}{
		{"a notch down", tea.MouseWheelMsg{X: 60, Y: 10, Button: tea.MouseWheelDown}, "Other Artist"},
		{"a notch up", tea.MouseWheelMsg{X: 60, Y: 10, Button: tea.MouseWheelUp}, "Album Artist"},
		{"a click", tea.MouseClickMsg{X: 60, Y: 10, Button: tea.MouseLeft}, "Album Artist"},
	}
	for _, step := range steps {
		m, _ = updateModel(t, m, step.msg)
		if view := testutil.StripANSI(m.Input.SearchView()); !testutil.ContainsLine(view, "> "+step.want) {
			t.Errorf("%s over the search marks no %q:\n%s", step.name, step.want, view)
		}
	}
}
