package popupctl

import (
	"fmt"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/llehouerou/waves/internal/albumpreset"
	"github.com/llehouerou/waves/internal/core"
	"github.com/llehouerou/waves/internal/ui/action"
	"github.com/llehouerou/waves/internal/ui/albumview"
	"github.com/llehouerou/waves/internal/ui/confirm"
	"github.com/llehouerou/waves/internal/ui/download"
	"github.com/llehouerou/waves/internal/ui/mbworkflow"
	"github.com/llehouerou/waves/internal/ui/testutil"
)

var (
	arrowUp   = tea.KeyPressMsg{Code: tea.KeyUp}
	arrowDown = tea.KeyPressMsg{Code: tea.KeyDown}
)

func sizedManager() *Manager {
	p := New()
	p.SetSize(100, 24)
	return p
}

func popupView(p *Manager, typ Type) string {
	return testutil.StripANSI(p.Get(typ).View())
}

// wheel gives the manager a notch, which the popup open must take.
func wheel(t *testing.T, p *Manager, arrow tea.KeyPressMsg) {
	t.Helper()
	if handled, _ := p.HandleWheel(arrow); !handled {
		t.Fatal("the popup open does not take the wheel")
	}
}

// assertStill fails when a notch either way changes what the popup shows.
func assertStill(t *testing.T, p *Manager, typ Type) {
	t.Helper()
	before := popupView(p, typ)
	for _, arrow := range []tea.KeyPressMsg{arrowDown, arrowUp} {
		wheel(t, p, arrow)
		if got := popupView(p, typ); got != before {
			t.Errorf("the wheel changes the popup:\n%s\nwant:\n%s", got, before)
		}
	}
}

func TestManager_WheelIsAnArrowPressInThePopupOpen(t *testing.T) {
	for name, tc := range map[string]struct {
		typ  Type
		show func(*Manager)
	}{
		"help": {Help, func(p *Manager) { p.ShowHelp([]string{"global", "playback", "navigator"}, nil) }},
		"grouping": {AlbumGrouping, func(p *Manager) {
			p.ShowAlbumGrouping(nil, albumview.SortDesc, albumview.DateFieldBest)
		}},
		"sorting": {AlbumSorting, func(p *Manager) { p.ShowAlbumSorting(nil) }},
		"presets": {AlbumPresets, func(p *Manager) {
			p.ShowAlbumPresets([]albumview.Preset{{Name: "One"}, {Name: "Two"}}, albumpreset.Settings{})
		}},
		"library sources": {LibrarySources, func(p *Manager) { p.ShowLibrarySources([]string{"/a", "/b"}) }},
	} {
		t.Run(name, func(t *testing.T) {
			p := sizedManager()
			tc.show(p)
			opened := popupView(p, tc.typ)

			wheel(t, p, arrowDown)
			if popupView(p, tc.typ) == opened {
				t.Error("a notch down changes nothing")
			}
			wheel(t, p, arrowUp)
			if got := popupView(p, tc.typ); got != opened {
				t.Errorf("a notch up does not come back:\n%s\nwant:\n%s", got, opened)
			}
		})
	}
}

func TestManager_WheelDoesNotDismissAnError(t *testing.T) {
	p := sizedManager()
	p.ShowHelp([]string{"global", "playback"}, nil)
	opened := popupView(p, Help)
	p.ShowError("Failed to play")

	wheel(t, p, arrowDown)

	if p.ErrorMsg() == "" {
		t.Error("the wheel dismisses the error")
	}
	if got := popupView(p, Help); got != opened {
		t.Error("the wheel turns the popup under the error")
	}
}

func TestManager_WheelDoesNotDismissAScanReport(t *testing.T) {
	p := sizedManager()
	p.ShowScanReport(&core.ScanStats{})

	assertStill(t, p, ScanReport)

	if !p.IsVisible(ScanReport) {
		t.Error("the wheel closes the scan report")
	}
}

// Enter right after a notch must not act on an option the wheel moved to:
// "Delete from disk" in the delete-track dialog.
func TestManager_WheelDoesNotMoveAConfirmation(t *testing.T) {
	p := sizedManager()
	p.ShowConfirmWithOptions("Delete", "Delete track?",
		[]string{"Remove from library", "Delete from disk", "Cancel"}, nil)

	assertStill(t, p, Confirm)

	wheel(t, p, arrowDown)
	_, cmd := p.HandleKey(testutil.Key("enter"))
	msg, _ := cmd().(action.Msg)
	if result, ok := msg.Action.(confirm.Result); !ok || result.SelectedOption != 0 {
		t.Errorf("enter after a notch asks %#v, want the first option", msg.Action)
	}
}

func TestManager_WheelTypesNothingInATextInput(t *testing.T) {
	p := sizedManager()
	p.ShowTextInput(InputNewFolder, "New folder", "abc", nil)

	assertStill(t, p, TextInput)
}

// A key clears the error of the path typed: a notch is not meant to.
func TestManager_WheelKeepsTheErrorOfALibrarySourcePath(t *testing.T) {
	p := sizedManager()
	p.ShowLibrarySources(nil)
	for _, key := range []string{"a", "x", "enter"} {
		p.HandleKey(testutil.Key(key))
	}
	if !strings.Contains(popupView(p, LibrarySources), "Path does not exist") {
		t.Fatalf("no error to keep:\n%s", popupView(p, LibrarySources))
	}

	assertStill(t, p, LibrarySources)
}

type fakeImporter struct{ importedInto string }

func (f *fakeImporter) PrepareImport(int64) (core.ImportPlan, error) {
	plan := core.ImportPlan{Release: &core.MBReleaseDetails{}}
	for i := range 30 {
		name := fmt.Sprintf("track%02d.flac", i+1)
		plan.Release.Tracks = append(plan.Release.Tracks, core.MBTrack{Position: i + 1})
		plan.Files = append(plan.Files, core.ImportFile{Source: "/dl/" + name, Filename: name, Track: i, Dest: name})
	}
	return plan, nil
}

func (f *fakeImporter) Import(_ core.ImportPlan, source string) error {
	f.importedInto = source
	return nil
}

// With several library sources the arrows of the path preview pick one: the
// wheel scrolls the files and leaves the destination alone.
func TestManager_WheelScrollsTheImportFilesAndKeepsTheDestination(t *testing.T) {
	p := sizedManager()
	imp := &fakeImporter{}
	cmd := p.ShowImport(&core.Download{}, []string{"/music/a", "/music/b"}, imp)
	p.Import().Update(cmd())
	p.HandleKey(testutil.Key("enter")) // to the path preview
	opened := popupView(p, Import)

	wheel(t, p, arrowDown)
	if popupView(p, Import) == opened {
		t.Error("a notch down does not scroll the files")
	}
	wheel(t, p, arrowUp)
	if got := popupView(p, Import); got != opened {
		t.Errorf("a notch up does not come back:\n%s\nwant:\n%s", got, opened)
	}

	wheel(t, p, arrowDown)
	p.HandleKey(testutil.Key("enter"))
	if imp.importedInto != "/music/a" {
		t.Errorf("imported into %q, want /music/a", imp.importedInto)
	}
}

type fakeArtists struct{ mbworkflow.Client }

func (fakeArtists) SearchArtists(string) ([]core.MBArtist, error) {
	return []core.MBArtist{{Name: "First"}, {Name: "Second"}}, nil
}

// The arrows of the artist step go between the field and the list: the wheel
// stays on the side it is on.
func TestManager_WheelStaysInTheArtistListOrTheField(t *testing.T) {
	p := sizedManager()
	dl := download.New(nil, fakeArtists{}, download.FilterConfig{}, nil)
	p.Show(Download, dl)
	p.HandleKey(testutil.Key("x"))
	_, search := p.HandleKey(testutil.Key("enter"))
	dl.Update(search())
	opened := popupView(p, Download)

	wheel(t, p, arrowUp)
	if dl.State() != download.StateArtistResults {
		t.Fatalf("a notch up on the first artist leaves the list: state %d", dl.State())
	}
	wheel(t, p, arrowDown)
	if popupView(p, Download) == opened {
		t.Error("a notch down does not move in the list")
	}
	wheel(t, p, arrowUp)
	if got := popupView(p, Download); got != opened {
		t.Errorf("a notch up does not come back:\n%s\nwant:\n%s", got, opened)
	}

	p.HandleKey(testutil.Key("/")) // back to the field
	assertStill(t, p, Download)
	if dl.State() != download.StateSearch {
		t.Errorf("a notch leaves the field: state %d", dl.State())
	}
}
