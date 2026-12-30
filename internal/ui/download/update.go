package download

import (
	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"

	"github.com/llehouerou/waves/internal/core"
	"github.com/llehouerou/waves/internal/keymap"
	"github.com/llehouerou/waves/internal/ui/mbworkflow"
	"github.com/llehouerou/waves/internal/ui/popup"
)

// Compile-time check that Model implements popup.Popup.
var _ popup.Popup = (*Model)(nil)

// Update implements popup.Popup.
func (m *Model) Update(msg tea.Msg) (popup.Popup, tea.Cmd) {
	var cmds []tea.Cmd

	// Track if we were in search state before handling keys
	wasInSearch := m.state == StateSearch

	switch msg := msg.(type) {
	case tea.KeyPressMsg:
		newModel, cmd := m.handleKey(msg)
		if cmd != nil {
			cmds = append(cmds, cmd)
		}
		if newModel != nil {
			return newModel, tea.Batch(cmds...)
		}

	case tea.PasteMsg:
		if m.state.IsReleasesPhase() && m.relSearching {
			m.typeReleasesQuery(msg.Content)
		}
	case mbworkflow.ArtistSearchResultMsg:
		return m.handleArtistSearchResult(msg)

	case mbworkflow.SearchResultMsg:
		return m.handleReleaseGroupResult(msg)

	case mbworkflow.ReleasesResultMsg:
		return m.handleReleaseResult(msg)

	case mbworkflow.ReleaseDetailsResultMsg:
		return m.handleReleaseDetailsResult(msg)

	// The slskd search runs in the core: the app hands over its events.
	case core.SearchProgressed:
		return m.handleSearchProgressed(msg)

	case core.SearchFinished:
		return m.handleSearchFinished(msg)

	case SlskdDownloadQueuedMsg:
		return m.handleDownloadQueued(msg)

	case ReleasesLoadedMsg:
		return m.handleReleasesLoaded(msg)

	// So does the work that keeps the new releases fresh.
	case core.ReleasesRefreshed, core.WarmupFinished:
		return m.handleReleasesEvent(msg)
	}

	// Update text input only if we were already in search state
	// (prevents backspace from deleting text when navigating back)
	if wasInSearch {
		var cmd tea.Cmd
		m.searchInput, cmd = m.searchInput.Update(msg)
		if cmd != nil {
			cmds = append(cmds, cmd)
		}
	}

	return m, tea.Batch(cmds...)
}

// Wheel implements popup.Wheeled. In the artist step, down leaves the search
// field for the list and up on its first artist comes back: the wheel does
// neither.
func (m *Model) Wheel(arrow tea.KeyPressMsg) tea.Cmd {
	atTop := m.state == StateArtistResults && arrow.Code == tea.KeyUp && m.artistCursor.Pos() == 0
	if m.state == StateSearch || atTop {
		return nil
	}
	_, cmd := m.Update(arrow)
	return cmd
}

// handleKey processes keyboard input and routes to phase-specific handlers.
func (m *Model) handleKey(msg tea.KeyPressMsg) (popup.Popup, tea.Cmd) {
	// Esc always closes the popup, except while typing a releases search
	if keymap.Canonical(msg) == "esc" {
		if m.state.IsReleasesPhase() && (m.relSearching || m.relQuery != "") {
			m.clearReleasesSearch()
			return m, nil
		}
		return m, func() tea.Msg { return ActionMsg(Close{}) }
	}

	// Route to phase-specific handler
	switch {
	case m.state.IsReleasesPhase():
		return m.handleReleasesPhaseKey(msg)
	case m.state.IsSearchPhase():
		return m.handleSearchPhaseKey(msg)
	case m.state.IsReleaseGroupPhase():
		return m.handleReleaseGroupPhaseKey(msg)
	case m.state.IsReleasePhase():
		return m.handleReleasePhaseKey(msg)
	case m.state.IsSlskdPhase():
		return m.handleSlskdPhaseKey(msg)
	}

	return nil, nil
}

// Init initializes the download view.
func (m *Model) Init() tea.Cmd {
	return textinput.Blink
}
