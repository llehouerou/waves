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

	case tea.MouseMsg:
		return m.handleWheel(msg)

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

// handleWheel turns what the popup shows one row at a time for one notch of
// the wheel, as up and down do: the cursor of the list of the step shown. A
// query being typed takes nothing, and at the top of the artist list the wheel
// stops where k would go back to the field.
func (m *Model) handleWheel(msg tea.MouseMsg) (popup.Popup, tea.Cmd) {
	rows := popup.WheelStep(msg)
	if rows == popup.WheelNone {
		return m, nil
	}

	switch {
	case m.state.IsReleasesPhase():
		if m.relSearching {
			return m, nil
		}
		cur := &m.relCursors[m.relTab]
		n := len(m.visibleReleases())
		m.moveCursor(cur, cur.Pos()+rows, n)
	case m.state.IsSearchPhase():
		if m.state == StateArtistResults {
			n := len(m.artistResults)
			m.moveCursor(&m.artistCursor, m.artistCursor.Pos()+rows, n)
		}
	case m.state.IsReleaseGroupPhase():
		if m.state == StateReleaseGroupResults {
			m.moveCursor(&m.releaseGroupCursor, m.releaseGroupCursor.Pos()+rows, len(m.releaseGroups))
		}
	case m.state.IsReleasePhase():
		if m.state == StateReleaseResults {
			m.moveCursor(&m.releaseCursor, m.releaseCursor.Pos()+rows, len(m.releases))
		}
	case m.state.IsSlskdPhase():
		if m.state == StateSlskdResults {
			m.moveCursor(&m.slskdCursor, m.slskdCursor.Pos()+rows, len(m.slskdResults))
		}
	}

	return m, nil
}

// Init initializes the download view.
func (m *Model) Init() tea.Cmd {
	return textinput.Blink
}
