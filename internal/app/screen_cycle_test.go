package app

import (
	"testing"

	"github.com/llehouerou/waves/internal/app/navctl"
)

// ctrl+right walks the screens forwards and ctrl+left backwards through the four
// F1-F4 open, wrapping at each end: after the Downloads view comes the library,
// before it the file browser.
func TestScreenCycleKeys_walkTheScreens(t *testing.T) {
	m := newLibraryTestModel(t, nil)

	for _, want := range []navctl.ViewMode{
		navctl.ViewFileBrowser, navctl.ViewPlaylists, navctl.ViewDownloads, navctl.ViewLibrary,
	} {
		m, _ = updateModel(t, m, keyMsg("ctrl+right"))
		if got := m.Navigation.ViewMode(); got != want {
			t.Errorf("after ctrl+right: view = %q, want %q", got, want)
		}
		if !m.Navigation.IsNavigatorFocused() {
			t.Error("after ctrl+right: the navigator should hold the focus")
		}
	}

	for _, want := range []navctl.ViewMode{
		navctl.ViewDownloads, navctl.ViewPlaylists, navctl.ViewFileBrowser, navctl.ViewLibrary,
	} {
		m, _ = updateModel(t, m, keyMsg("ctrl+left"))
		if got := m.Navigation.ViewMode(); got != want {
			t.Errorf("after ctrl+left: view = %q, want %q", got, want)
		}
	}
}

// The F keys still open the screen they name: ctrl+right does not take them over.
func TestScreenCycleKeys_leaveTheFKeysAlone(t *testing.T) {
	m := newLibraryTestModel(t, nil)

	m, _ = updateModel(t, m, keyMsg("ctrl+right"))
	m, _ = updateModel(t, m, keyMsg("f3"))
	if got := m.Navigation.ViewMode(); got != navctl.ViewPlaylists {
		t.Errorf("after f3: view = %q, want %q", got, navctl.ViewPlaylists)
	}
}
