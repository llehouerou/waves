package download

import (
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/llehouerou/waves/internal/core"
	"github.com/llehouerou/waves/internal/keymap"
	"github.com/llehouerou/waves/internal/ui/mbworkflow"
	"github.com/llehouerou/waves/internal/ui/popup"
)

// handleSearchPhaseKey handles keyboard input in the search phase: the search
// field, then the list of the artists found under it.
func (m *Model) handleSearchPhaseKey(msg tea.KeyPressMsg) (popup.Popup, tea.Cmd) {
	switch m.state { //nolint:exhaustive // only the search phase reaches here
	case StateSearch:
		return m.handleSearchFieldKey(msg)
	case StateArtistResults:
		return m.handleArtistListKey(msg)
	}
	return m, nil // searching: only esc, handled upstream
}

// handleSearchFieldKey handles a key typed in the search field. A key it
// does not take returns a nil popup: the field takes it.
func (m *Model) handleSearchFieldKey(msg tea.KeyPressMsg) (popup.Popup, tea.Cmd) {
	switch keymap.Canonical(msg) {
	case keyEnter:
		cmd := m.searchArtists()
		return m, cmd
	case keyDown:
		if len(m.artistResults) > 0 {
			m.browseArtists()
		}
		return m, nil
	}
	return nil, nil
}

// handleArtistListKey handles a key in the list of the artists found.
func (m *Model) handleArtistListKey(msg tea.KeyPressMsg) (popup.Popup, tea.Cmd) {
	n := len(m.artistResults)
	switch keymap.Canonical(msg) {
	case keyEnter:
		cmd := m.selectArtist()
		return m, cmd
	case keyUp, "k":
		if m.artistCursor.Pos() == 0 {
			m.editSearch()
			return m, nil
		}
		m.moveCursor(&m.artistCursor, m.artistCursor.Pos()-1, n)
	case keyDown, "j":
		m.moveCursor(&m.artistCursor, m.artistCursor.Pos()+1, n)
	case keyHome, "g":
		m.moveCursor(&m.artistCursor, 0, n)
	case keyEnd, "G":
		m.moveCursor(&m.artistCursor, n-1, n)
	case "/":
		m.editSearch()
	case keyBackspace:
		// Back in the field, the key erases as it would there.
		m.editSearch()
		var cmd tea.Cmd
		m.searchInput, cmd = m.searchInput.Update(msg)
		return m, cmd
	}
	return m, nil
}

// searchArtists searches the artists the query of the field names.
func (m *Model) searchArtists() tea.Cmd {
	query := strings.TrimSpace(m.searchInput.Value())
	if query == "" {
		return nil
	}
	m.searchQuery = query
	m.state = StateArtistSearching
	m.searchInput.Blur()
	m.statusMsg = fmt.Sprintf("Searching MusicBrainz for %q...", query)
	m.errorMsg = ""
	return m.waiting.Ask(mbworkflow.SearchArtists(m.mbClient, query))
}

// selectArtist goes on with the artist under the cursor: its releases.
func (m *Model) selectArtist() tea.Cmd {
	pos := m.artistCursor.Pos()
	if pos >= len(m.artistResults) {
		return nil
	}
	selected := m.artistResults[pos]
	m.selectedArtist = &selected
	m.state = StateReleaseGroupLoading
	m.statusMsg = "Loading releases..."
	m.errorMsg = ""
	return m.waiting.Ask(mbworkflow.ArtistReleaseGroups(m.mbClient, selected.ID))
}

// browseArtists moves from the search field to the list of the artists
// found.
func (m *Model) browseArtists() {
	m.state = StateArtistResults
	m.searchInput.Blur()
}

// editSearch moves from the list of the artists found back to the search
// field, the artists staying listed.
func (m *Model) editSearch() {
	m.state = StateSearch
	m.searchInput.Focus()
	m.searchInput.CursorEnd()
}

// handleArtistSearchResult lists the artists a search found, if the popup
// waits for them, and moves to their list; with none, the field keeps the
// focus.
func (m *Model) handleArtistSearchResult(msg mbworkflow.ArtistSearchResultMsg) (popup.Popup, tea.Cmd) {
	if !m.waiting.Take(msg.Request) {
		return m, nil
	}
	m.statusMsg = ""
	if msg.Err != nil {
		m.errorMsg = fmt.Sprintf("Search error: %v", msg.Err)
		m.editSearch()
		return m, nil
	}

	m.artistResults = msg.Artists
	if m.artistResults == nil {
		m.artistResults = []core.MBArtist{}
	}
	m.artistCursor.Reset()
	if len(m.artistResults) == 0 {
		m.editSearch()
		return m, nil
	}
	m.browseArtists()
	return m, nil
}
