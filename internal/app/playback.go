// internal/app/playback.go
package app

import (
	tea "charm.land/bubbletea/v2"

	"github.com/llehouerou/waves/internal/errmsg"
	"github.com/llehouerou/waves/internal/ui/playerbar"
)

// HandleSpaceAction handles the space key: toggle pause/resume or start playback.
func (m *Model) HandleSpaceAction() tea.Cmd {
	if !m.Core.Playback().IsStopped() {
		if err := m.Core.Playback().Toggle(); err != nil {
			m.Popups.ShowOpError(errmsg.OpPlaybackStart, err)
		}
		return nil
	}
	return m.StartQueuePlayback()
}

// StartQueuePlayback starts playback from the current queue position.
func (m *Model) StartQueuePlayback() tea.Cmd {
	if m.Core.Playback().QueueIsEmpty() {
		return nil
	}
	m.Layout.QueuePanel().SyncCursor()
	if err := m.Core.Playback().Play(); err != nil {
		m.Popups.ShowOpError(errmsg.OpPlaybackStart, err)
		return nil
	}
	// Service emits events; handleServiceStateChanged starts TickCmd
	return nil
}

// JumpToQueueIndex moves to a queue position; a track playing or paused starts
// the one moved to once the skips stop (see Skip in GLOSSARY.md).
func (m *Model) JumpToQueueIndex(index int) tea.Cmd {
	version := m.Core.Playback().SkipTo(index)
	m.Layout.QueuePanel().SyncCursor()
	return trackSkipTimeout(version)
}

// AdvanceToNextTrack advances to the next track, respecting shuffle and leaving
// a track repeat one would replay, started as JumpToQueueIndex starts its track.
func (m *Model) AdvanceToNextTrack() tea.Cmd {
	// Nothing to move to: the cursor stays where the user browsed to.
	if !m.Core.Playback().QueueHasNext() {
		return nil
	}
	version := m.Core.Playback().SkipNext()
	m.Layout.QueuePanel().SyncCursor()
	return trackSkipTimeout(version)
}

// trackSkipTimeout waits for the skip of that version, or for nothing when it
// is 0: no start is pending.
func trackSkipTimeout(version int) tea.Cmd {
	if version == 0 {
		return nil
	}
	return TrackSkipTimeoutCmd(version)
}

// GoToPreviousTrack moves to the previous track (always linear, ignores shuffle).
func (m *Model) GoToPreviousTrack() tea.Cmd {
	if m.Core.Playback().QueueCurrentIndex() <= 0 {
		return nil
	}
	return m.JumpToQueueIndex(m.Core.Playback().QueueCurrentIndex() - 1)
}

// PlayTrackAtIndex plays the track at the given queue index.
// QueueMoveTo emits TrackChange which triggers handleServiceTrackChanged
// to handle notifications, album art, lyrics, etc.
func (m *Model) PlayTrackAtIndex(index int) tea.Cmd {
	track := m.Core.Playback().QueueMoveTo(index)
	if track == nil {
		return nil
	}

	if err := m.Core.Playback().Play(); err != nil {
		m.Popups.ShowOpError(errmsg.OpPlaybackStart, err)
		return nil
	}

	return nil
}

// TogglePlayerDisplayMode cycles between compact and expanded player display.
// Returns a command when switching to expanded needs album art loaded.
func (m *Model) TogglePlayerDisplayMode() tea.Cmd {
	if m.Core.Playback().IsStopped() {
		return nil
	}

	var cmd tea.Cmd
	if m.Layout.PlayerDisplayMode() == playerbar.ModeExpanded {
		m.switchToCompactMode()
	} else {
		cmd = m.switchToExpandedMode()
	}

	m.ResizeComponents()
	m.Layout.QueuePanel().SyncCursor()
	return cmd
}

func (m *Model) switchToCompactMode() {
	m.Layout.SetPlayerDisplayMode(playerbar.ModeCompact)
}

// switchToExpandedMode shows the expanded player, returning a command to load
// album art when there is a track to load it for.
func (m *Model) switchToExpandedMode() tea.Cmd {
	minHeightForExpanded := playerbar.Height(playerbar.ModeExpanded) + 8
	if m.Layout.Height() < minHeightForExpanded {
		return nil
	}
	m.Layout.SetPlayerDisplayMode(playerbar.ModeExpanded)
	return m.albumArtCmdIfNeeded()
}
