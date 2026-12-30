// internal/app/playback_test.go
package app

import (
	"errors"
	"slices"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/llehouerou/waves/internal/app/popupctl"
	"github.com/llehouerou/waves/internal/core"
	"github.com/llehouerou/waves/internal/player"
	"github.com/llehouerou/waves/internal/ui/queuepanel"
)

func TestHandleSpaceAction_WhenStopped_StartsPlayback(t *testing.T) {
	m := newPlaybackTestModel(t)
	m.Core.Playback().AddTracks(core.Track{Path: "/test.mp3"})
	m.Core.Playback().QueueMoveTo(0)

	_ = m.HandleSpaceAction()

	mock := testPlayer(m.Core)
	if mock.State() != player.Playing {
		t.Error("expected player to be playing")
	}
	// Note: Tick commands are now started via service events, not returned directly
}

func TestHandleSpaceAction_WhenPlaying_Pauses(t *testing.T) {
	m := newPlaybackTestModel(t)
	mock := testPlayer(m.Core)
	mock.SetState(player.Playing)

	m.HandleSpaceAction()

	if mock.State() != player.Paused {
		t.Errorf("player state = %v, want Paused", mock.State())
	}
}

func TestHandleSpaceAction_WhenPaused_Resumes(t *testing.T) {
	m := newPlaybackTestModel(t)
	mock := testPlayer(m.Core)
	mock.SetState(player.Paused)

	m.HandleSpaceAction()

	if mock.State() != player.Playing {
		t.Errorf("player state = %v, want Playing", mock.State())
	}
}

func TestHandleSpaceAction_WhenStoppedAndEmptyQueue_DoesNothing(t *testing.T) {
	m := newPlaybackTestModel(t)

	cmd := m.HandleSpaceAction()

	mock := testPlayer(m.Core)
	if mock.State() != player.Stopped {
		t.Errorf("player state = %v, want Stopped", mock.State())
	}
	if cmd != nil {
		t.Error("expected no command for empty queue")
	}
}

func TestStartQueuePlayback_WithEmptyQueue_ReturnsNil(t *testing.T) {
	m := newPlaybackTestModel(t)

	cmd := m.StartQueuePlayback()

	if cmd != nil {
		t.Error("expected nil command for empty queue")
	}
}

func TestStartQueuePlayback_WithTrack_PlaysTrack(t *testing.T) {
	m := newPlaybackTestModel(t)
	m.Core.Playback().AddTracks(core.Track{Path: "/music/song.mp3"})
	m.Core.Playback().QueueMoveTo(0)

	_ = m.StartQueuePlayback()

	mock := testPlayer(m.Core)
	calls := mock.PlayCalls()
	if len(calls) != 1 || calls[0] != "/music/song.mp3" {
		t.Errorf("PlayCalls = %v, want [/music/song.mp3]", calls)
	}
	// Note: Tick commands are now started via service events, not returned directly
}

func TestJumpToQueueIndex_WhenStopped_DoesNotStartPlayback(t *testing.T) {
	m := newPlaybackTestModel(t)
	m.Core.Playback().AddTracks(
		core.Track{Path: "/track1.mp3"},
		core.Track{Path: "/track2.mp3"},
	)

	cmd := m.JumpToQueueIndex(1)

	if m.Core.Playback().QueueCurrentIndex() != 1 {
		t.Errorf("CurrentIndex = %d, want 1", m.Core.Playback().QueueCurrentIndex())
	}
	mock := testPlayer(m.Core)
	if len(mock.PlayCalls()) != 0 {
		t.Error("expected no play calls when stopped")
	}
	if cmd != nil {
		t.Error("expected nil command when stopped")
	}
}

func TestJumpToQueueIndex_WhenPlaying_ReturnsTimeoutCmd(t *testing.T) {
	m := newPlaybackTestModel(t)
	m.Core.Playback().AddTracks(
		core.Track{Path: "/track1.mp3"},
		core.Track{Path: "/track2.mp3"},
	)
	mock := testPlayer(m.Core)
	mock.SetState(player.Playing)

	cmd := m.JumpToQueueIndex(1)

	if cmd == nil {
		t.Error("expected timeout command when playing")
	}
	if m.Core.Playback().QueueCurrentIndex() != 1 {
		t.Errorf("CurrentIndex = %d, want 1", m.Core.Playback().QueueCurrentIndex())
	}
}

// skipTimeout runs the command a skip key returned, waiting out its delay, and
// returns the timeout it sends.
func skipTimeout(t *testing.T, cmd tea.Cmd) TrackSkipTimeoutMsg {
	t.Helper()
	if cmd == nil {
		t.Fatal("skip returned no command")
	}
	switch msg := cmd().(type) {
	case TrackSkipTimeoutMsg:
		return msg
	case tea.BatchMsg:
		for _, c := range msg {
			if c == nil {
				continue
			}
			if timeout, ok := c().(TrackSkipTimeoutMsg); ok {
				return timeout
			}
		}
	}
	t.Fatal("skip command sent no TrackSkipTimeoutMsg")
	return TrackSkipTimeoutMsg{}
}

// playingABC returns a model playing A, the first of A, B, C.
func playingABC(t *testing.T) (Model, *player.Mock) {
	t.Helper()
	m := newIntegrationTestModel(t)
	m.Core.Playback().ReplaceTracks(core.Track{Path: "/a.mp3"}, core.Track{Path: "/b.mp3"}, core.Track{Path: "/c.mp3"})
	if err := m.Core.Playback().Play(); err != nil {
		t.Fatalf("play: %v", err)
	}
	return m, testPlayer(m.Core)
}

// update feeds msg to m and returns the model and command it gave back.
func update(m Model, msg tea.Msg) (Model, tea.Cmd) {
	next, cmd := m.Update(msg)
	return next.(Model), cmd //nolint:forcetypeassert // Update returns a Model
}

func TestTrackSkip_StopBeforeTheTimeoutStartsNothing(t *testing.T) {
	m, mock := playingABC(t)

	m, cmd := update(m, keyMsg("pgdown"))
	m, _ = update(m, keyMsg("s"))
	_, _ = update(m, skipTimeout(t, cmd))

	if got := mock.PlayCalls(); !slices.Equal(got, []string{"/a.mp3"}) {
		t.Errorf("PlayCalls = %v, want [/a.mp3]", got)
	}
}

func TestTrackSkip_RapidSkipsStartOnlyTheLast(t *testing.T) {
	m, mock := playingABC(t)

	m, first := update(m, keyMsg("pgdown"))
	m, last := update(m, keyMsg("pgdown"))
	m, _ = update(m, skipTimeout(t, first))
	if got := mock.PlayCalls(); !slices.Equal(got, []string{"/a.mp3"}) {
		t.Fatalf("PlayCalls after the stale timeout = %v, want [/a.mp3]", got)
	}
	_, _ = update(m, skipTimeout(t, last))

	if got := mock.PlayCalls(); !slices.Equal(got, []string{"/a.mp3", "/c.mp3"}) {
		t.Errorf("PlayCalls = %v, want [/a.mp3 /c.mp3]", got)
	}
}

func TestTrackSkip_FailedStartShowsTheError(t *testing.T) {
	m, mock := playingABC(t)
	mock.SetPlayError(errors.New("unreadable"))

	m, cmd := update(m, keyMsg("pgdown"))
	m, _ = update(m, skipTimeout(t, cmd))

	if m.Popups.ActivePopup() == popupctl.None {
		t.Error("a failed start of the skipped track showed no error")
	}
}

func TestAdvanceToNextTrack_EmptyQueue_ReturnsNil(t *testing.T) {
	m := newPlaybackTestModel(t)

	cmd := m.AdvanceToNextTrack()

	if cmd != nil {
		t.Error("expected nil for empty queue")
	}
}

func TestAdvanceToNextTrack_WhenStopped_AdvancesWithoutPlaying(t *testing.T) {
	m := newPlaybackTestModel(t)
	m.Core.Playback().AddTracks(
		core.Track{Path: "/track1.mp3"},
		core.Track{Path: "/track2.mp3"},
	)
	m.Core.Playback().QueueMoveTo(0)

	cmd := m.AdvanceToNextTrack()

	if m.Core.Playback().QueueCurrentIndex() != 1 {
		t.Errorf("CurrentIndex = %d, want 1", m.Core.Playback().QueueCurrentIndex())
	}
	if cmd != nil {
		t.Error("expected nil command when stopped")
	}
}

func TestGoToPreviousTrack_AtStart_ReturnsNil(t *testing.T) {
	m := newPlaybackTestModel(t)
	m.Core.Playback().AddTracks(core.Track{Path: "/track1.mp3"})
	m.Core.Playback().QueueMoveTo(0)

	cmd := m.GoToPreviousTrack()

	if cmd != nil {
		t.Error("expected nil at start of queue")
	}
	if m.Core.Playback().QueueCurrentIndex() != 0 {
		t.Errorf("CurrentIndex = %d, want 0", m.Core.Playback().QueueCurrentIndex())
	}
}

func TestGoToPreviousTrack_NotAtStart_MovesPrevious(t *testing.T) {
	m := newPlaybackTestModel(t)
	m.Core.Playback().AddTracks(
		core.Track{Path: "/track1.mp3"},
		core.Track{Path: "/track2.mp3"},
	)
	m.Core.Playback().QueueMoveTo(1)

	m.GoToPreviousTrack()

	if m.Core.Playback().QueueCurrentIndex() != 0 {
		t.Errorf("CurrentIndex = %d, want 0", m.Core.Playback().QueueCurrentIndex())
	}
}

func TestPlayTrackAtIndex_ValidIndex_PlaysTrack(t *testing.T) {
	m := newPlaybackTestModel(t)
	m.Core.Playback().AddTracks(
		core.Track{Path: "/track1.mp3"},
		core.Track{Path: "/track2.mp3"},
	)

	_ = m.PlayTrackAtIndex(1)

	mock := testPlayer(m.Core)
	calls := mock.PlayCalls()
	if len(calls) != 1 || calls[0] != "/track2.mp3" {
		t.Errorf("PlayCalls = %v, want [/track2.mp3]", calls)
	}
	// Note: Tick commands are now started via service events, not returned directly
}

func TestPlayTrackAtIndex_InvalidIndex_ReturnsNil(t *testing.T) {
	m := newPlaybackTestModel(t)
	m.Core.Playback().AddTracks(core.Track{Path: "/track1.mp3"})

	cmd := m.PlayTrackAtIndex(5)

	if cmd != nil {
		t.Error("expected nil for invalid index")
	}
}

func TestTogglePlayerDisplayMode_WhenStopped_DoesNothing(t *testing.T) {
	m := newPlaybackTestModel(t)

	m.TogglePlayerDisplayMode()

	// No panic means success - mode unchanged when stopped
}

// newPlaybackTestModel creates a started model for playback tests.
func newPlaybackTestModel(t testing.TB) *Model {
	t.Helper()
	c := newTestCore(t)
	return &Model{
		Core:         c,
		Layout:       NewLayoutManager(queuepanel.New(c.Playback())),
		loadingState: loadingDone,
	}
}

// Volume up is on + and on =, so it needs no shift; - lowers it. The wheel over
// the player bar does the same.
func TestVolumeInputs_RaiseAndLowerTheVolume(t *testing.T) {
	m, mock := playingABC(t)
	m.loadingState = loadingDone
	wheel := func(button tea.MouseButton) tea.Msg {
		return tea.MouseWheelMsg{Y: m.PlayerBarRow() - 1, Button: button}
	}

	for _, input := range []struct {
		name string
		msg  tea.Msg
		up   bool
	}{
		{"=", keyMsg("="), true},
		{"+", keyMsg("+"), true},
		{"-", keyMsg("-"), false},
		{"wheel up", wheel(tea.MouseWheelUp), true},
		{"wheel down", wheel(tea.MouseWheelDown), false},
	} {
		mock.SetVolume(0.5)
		m.LastVolumeScrollTime = time.Time{} // past the debounce
		m, _ = updateModel(t, m, input.msg)
		if got := m.Core.Playback().Volume(); (got > 0.5) != input.up || got == 0.5 {
			t.Errorf("volume after %s = %v from 0.5, want up %v", input.name, got, input.up)
		}
	}
}

// Every press of the seek keys reaches the player, one after another: the
// player accumulates the deltas of a burst onto one target, so nothing is
// dropped on the way.
func TestSeekKeys_ReachThePlayerOneAfterAnother(t *testing.T) {
	m, mock := playingABC(t)
	m.loadingState = loadingDone

	for _, key := range []string{"shift+right", "shift+right", "shift+left"} {
		m, _ = updateModel(t, m, keyMsg(key))
	}

	want := []time.Duration{5 * time.Second, 5 * time.Second, -5 * time.Second}
	if got := mock.SeekCalls(); !slices.Equal(got, want) {
		t.Errorf("seek calls = %v, want %v", got, want)
	}
}
