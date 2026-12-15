package app

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/llehouerou/waves/internal/app/navctl"
	"github.com/llehouerou/waves/internal/ui/testutil"
)

// A paste types into the search open, its newlines dropped.
func TestPaste_TypesIntoTheSearch(t *testing.T) {
	m := newLibraryTestModel(t, nil)
	m.Navigation.SetViewMode(navctl.ViewPlaylists)
	m, _ = updateModel(t, m, keyMsg("/"))
	if !m.Input.IsSearchActive() {
		t.Fatal("precondition: / opens the search")
	}

	m, _ = updateModel(t, m, tea.PasteMsg{Content: "Low\nTrust"})

	if view := testutil.StripANSI(m.Input.SearchView()); !strings.Contains(view, "LowTrust") {
		t.Errorf("the search does not hold the paste:\n%s", view)
	}
}

// With no text field open, a paste types nothing and presses no key: a
// pasted "q" does not quit.
func TestPaste_ElsewhereDoesNothing(t *testing.T) {
	m := newLibraryTestModel(t, nil)

	m, cmd := updateModel(t, m, tea.PasteMsg{Content: "q"})

	if cmd != nil || m.closing {
		t.Error("a paste outside a text field acts")
	}
}
