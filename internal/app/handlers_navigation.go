// internal/app/handlers_navigation.go
package app

import (
	tea "charm.land/bubbletea/v2"

	"github.com/llehouerou/waves/internal/app/handler"
	"github.com/llehouerou/waves/internal/app/navctl"
	"github.com/llehouerou/waves/internal/keymap"
)

// handleViewKeys handles F1-F4 view switching and ctrl+right / ctrl+left.
func (m *Model) handleViewKeys(key string) handler.Result {
	var newMode navctl.ViewMode
	switch m.Keys.Resolve(key) { //nolint:exhaustive // only handling view switching actions
	case keymap.ActionViewLibrary:
		newMode = navctl.ViewLibrary
	case keymap.ActionViewFileBrowser:
		newMode = navctl.ViewFileBrowser
	case keymap.ActionViewPlaylists:
		newMode = navctl.ViewPlaylists
	case keymap.ActionViewDownloads:
		newMode = navctl.ViewDownloads
	case keymap.ActionViewNextScreen:
		newMode = navctl.NextScreen(m.Navigation.ViewMode())
	case keymap.ActionViewPrevScreen:
		newMode = navctl.PrevScreen(m.Navigation.ViewMode())
	default:
		return handler.NotHandled
	}

	return handler.Handled(m.switchTo(newMode))
}

func (m *Model) switchTo(mode navctl.ViewMode) tea.Cmd {
	if m.Navigation.ViewMode() == mode {
		return nil
	}

	m.Navigation.SetViewMode(mode)
	m.SetFocus(navctl.FocusNavigator)
	m.SaveNavigationState()

	if mode == navctl.ViewDownloads && m.Core.Downloads().Configured() {
		return m.loadAndRefreshDownloads()
	}
	return nil
}

// loadAndRefreshDownloads shows the downloads as recorded and asks the core
// for a Sync now: what it changes comes back as an event of the core.
func (m *Model) loadAndRefreshDownloads() tea.Cmd {
	m.Core.Downloads().Sync()
	return loadDownloadsCmd(m.Core.Downloads())
}

// handleFocusKeys handles tab and p (queue toggle).
func (m *Model) handleFocusKeys(key string) handler.Result {
	switch m.Keys.Resolve(key) { //nolint:exhaustive // only handling focus actions
	case keymap.ActionToggleQueue:
		m.Layout.ToggleQueue()
		if !m.Layout.IsQueueVisible() && m.Navigation.IsQueueFocused() {
			m.SetFocus(navctl.FocusNavigator)
		}
		m.ResizeComponents()
		m.Layout.QueuePanel().SyncCursor()
		return handler.HandledNoCmd
	case keymap.ActionSwitchFocus:
		if m.Layout.IsQueueVisible() {
			if m.Navigation.IsQueueFocused() {
				m.SetFocus(navctl.FocusNavigator)
			} else {
				m.SetFocus(navctl.FocusQueue)
			}
		}
		return handler.HandledNoCmd
	}
	return handler.NotHandled
}

// handleHelpKey handles '?' to show help popup.
func (m *Model) handleHelpKey(key string) handler.Result {
	if m.Keys.Resolve(key) != keymap.ActionHelp {
		return handler.NotHandled
	}
	m.Popups.ShowHelp(m.helpScope())
	return handler.HandledNoCmd
}

// helpScope returns what the help lists in the current state: the binding
// contexts that apply, and the actions of those contexts that do nothing in
// the view shown.
func (m *Model) helpScope() (contexts []string, inactive []keymap.Action) {
	contexts = []string{"global", "playback"}
	if !m.Navigation.ViewMode().HasSearch() {
		inactive = []keymap.Action{keymap.ActionSearch, keymap.ActionDeepSearch}
	}

	switch m.Navigation.Focus() {
	case navctl.FocusNavigator:
		switch m.Navigation.ViewMode() {
		case navctl.ViewPlaylists:
			contexts = append(contexts, "navigator", "playlist", "playlist-track")
		case navctl.ViewLibrary:
			contexts = append(contexts, "navigator", "library")
			if m.Navigation.IsAlbumViewActive() {
				contexts = append(contexts, "albumview")
			}
		case navctl.ViewFileBrowser:
			contexts = append(contexts, "navigator", "filebrowser")
		case navctl.ViewDownloads:
			// The downloads view is no navigator: its context holds its keys.
			contexts = append(contexts, "downloads")
		}
	case navctl.FocusQueue:
		contexts = append(contexts, "queue")
	}

	return contexts, inactive
}
