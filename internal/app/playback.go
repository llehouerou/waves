// internal/app/playback.go
package app

import (
	tea "charm.land/bubbletea/v2"

	"github.com/llehouerou/waves/internal/core"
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

// JumpToQueueIndex moves to a queue position with debouncing when playing.
func (m *Model) JumpToQueueIndex(index int) tea.Cmd {
	m.Core.Playback().QueueMoveTo(index)
	m.Layout.QueuePanel().SyncCursor()

	if m.Core.Playback().IsStopped() {
		return nil
	}
	m.TrackSkipVersion++
	m.PendingTrackIdx = index
	return TrackSkipTimeoutCmd(m.TrackSkipVersion)
}

// AdvanceToNextTrack moves to the track that follows in the queue, respecting
// shuffle. Repeat one replays the track that ends on its own, so a track asked
// for as the next one moves the queue past it instead of replaying it.
func (m *Model) AdvanceToNextTrack() tea.Cmd {
	playback := m.Core.Playback()
	if playback.QueueIsEmpty() {
		return nil
	}

	var nextTrack *core.Track
	if playback.RepeatMode() == core.RepeatOne {
		if index := playback.QueueCurrentIndex(); index >= 0 {
			nextTrack = playback.QueueMoveTo(index + 1)
		}
	} else {
		nextTrack = playback.QueueAdvance()
	}
	if nextTrack == nil {
		return nil
	}

	m.Layout.QueuePanel().SyncCursor()

	if playback.IsStopped() {
		return nil
	}

	m.TrackSkipVersion++
	m.PendingTrackIdx = playback.QueueCurrentIndex()
	return TrackSkipTimeoutCmd(m.TrackSkipVersion)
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
