// internal/app/integration_test.go
package app

import (
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/llehouerou/waves/internal/app/navctl"
	"github.com/llehouerou/waves/internal/app/popupctl"
	"github.com/llehouerou/waves/internal/core"
	"github.com/llehouerou/waves/internal/player"
	"github.com/llehouerou/waves/internal/ui/queuepanel"
	"github.com/llehouerou/waves/internal/ui/testutil"
)

// Key constants for tests.
const (
	keyEnter  = "enter"
	keyEscape = "esc"
)

// These integration tests verify cross-component interactions and user workflows.

// updateModel is a helper that calls Update and returns the Model.
func updateModel(t *testing.T, m Model, msg tea.Msg) (Model, tea.Cmd) {
	t.Helper()
	newModel, cmd := m.Update(msg)
	result, ok := newModel.(Model)
	if !ok {
		t.Fatalf("Update should return Model, got %T", newModel)
	}
	return result, cmd
}

// --- Queue + Playback Flow Tests ---

func TestIntegration_QueuePlaybackFlow(t *testing.T) {
	t.Run("add tracks then play from beginning", func(t *testing.T) {
		m := newIntegrationTestModel(t)
		m.Core.Playback().AddTracks(
			core.Track{Path: "/a.mp3", Artist: "A", Title: "Track A"},
			core.Track{Path: "/b.mp3", Artist: "B", Title: "Track B"},
			core.Track{Path: "/c.mp3", Artist: "C", Title: "Track C"},
		)

		// Press Home to go to first track
		m, _ = updateModel(t, m, keyMsg("home"))
		if m.Core.Playback().QueueCurrentIndex() != 0 {
			t.Errorf("after home: index = %d, want 0", m.Core.Playback().QueueCurrentIndex())
		}

		// Press End to go to last track
		m, _ = updateModel(t, m, keyMsg("end"))
		if m.Core.Playback().QueueCurrentIndex() != 2 {
			t.Errorf("after end: index = %d, want 2", m.Core.Playback().QueueCurrentIndex())
		}
	})

	t.Run("skip through tracks with pgdown", func(t *testing.T) {
		m := newIntegrationTestModel(t)
		m.Core.Playback().AddTracks(
			core.Track{Path: "/1.mp3"},
			core.Track{Path: "/2.mp3"},
			core.Track{Path: "/3.mp3"},
		)
		m.Core.Playback().QueueMoveTo(0)

		mock := testPlayer(m.Core)
		mock.SetState(player.Playing)

		// Skip to next track
		m, _ = updateModel(t, m, keyMsg("pgdown"))
		if m.Core.Playback().QueueCurrentIndex() != 1 {
			t.Errorf("after pgdown: index = %d, want 1", m.Core.Playback().QueueCurrentIndex())
		}
	})

	t.Run("pgdown moves past the repeated track in repeat one", func(t *testing.T) {
		m := newIntegrationTestModel(t)
		m.Core.Playback().AddTracks(
			core.Track{Path: "/1.mp3"},
			core.Track{Path: "/2.mp3"},
			core.Track{Path: "/3.mp3"},
		)
		m.Core.Playback().QueueMoveTo(0)
		m.Core.Playback().SetRepeatMode(core.RepeatOne)
		testPlayer(m.Core).SetState(player.Playing)

		m, _ = updateModel(t, m, keyMsg("pgdown"))

		if m.Core.Playback().QueueCurrentIndex() != 1 {
			t.Errorf("after pgdown: index = %d, want 1", m.Core.Playback().QueueCurrentIndex())
		}
	})

	t.Run("cannot skip past beginning with pgup", func(t *testing.T) {
		m := newIntegrationTestModel(t)
		m.Core.Playback().AddTracks(core.Track{Path: "/1.mp3"})
		m.Core.Playback().QueueMoveTo(0)

		mock := testPlayer(m.Core)
		mock.SetState(player.Playing)

		// Try to skip before first track
		m, _ = updateModel(t, m, keyMsg("pgup"))
		if m.Core.Playback().QueueCurrentIndex() != 0 {
			t.Errorf("after pgup at start: index = %d, want 0", m.Core.Playback().QueueCurrentIndex())
		}
	})
}

// --- Focus Cycling Tests ---

func TestIntegration_FocusCycling(t *testing.T) {
	t.Run("tab cycles navigator to queue and back", func(t *testing.T) {
		m := newIntegrationTestModel(t)
		m.Layout.ShowQueue()
		m.Navigation.SetFocus(navctl.FocusNavigator)

		// Tab to queue
		m, _ = updateModel(t, m, keyMsg("tab"))
		if m.Navigation.Focus() != navctl.FocusQueue {
			t.Errorf("after first tab: focus = %v, want navctl.FocusQueue", m.Navigation.Focus())
		}

		// Tab back to navigator
		m, _ = updateModel(t, m, keyMsg("tab"))
		if m.Navigation.Focus() != navctl.FocusNavigator {
			t.Errorf("after second tab: focus = %v, want navctl.FocusNavigator", m.Navigation.Focus())
		}
	})

	t.Run("hiding queue resets focus to navigator", func(t *testing.T) {
		m := newIntegrationTestModel(t)
		m.Layout.ShowQueue()
		m.Navigation.SetFocus(navctl.FocusQueue)

		// Hide queue with 'p'
		m, _ = updateModel(t, m, keyMsg("p"))

		if m.Layout.IsQueueVisible() {
			t.Error("queue should be hidden")
		}
		if m.Navigation.Focus() != navctl.FocusNavigator {
			t.Errorf("focus = %v, want navctl.FocusNavigator", m.Navigation.Focus())
		}
	})

	t.Run("tab is noop when queue hidden", func(t *testing.T) {
		m := newIntegrationTestModel(t)
		m.Layout.HideQueue()
		m.Navigation.SetFocus(navctl.FocusNavigator)

		m, _ = updateModel(t, m, keyMsg("tab"))

		if m.Navigation.Focus() != navctl.FocusNavigator {
			t.Errorf("focus = %v, want navctl.FocusNavigator", m.Navigation.Focus())
		}
	})
}

// --- Repeat Mode Tests ---

func TestIntegration_RepeatModes(t *testing.T) {
	t.Run("cycle through repeat modes with R", func(t *testing.T) {
		m := newIntegrationTestModel(t)
		initial := m.Core.Playback().RepeatMode()

		// First R cycles to next mode
		m, _ = updateModel(t, m, keyMsg("R"))
		mode1 := m.Core.Playback().RepeatMode()
		if mode1 == initial {
			t.Error("repeat mode should change after first R")
		}

		// Second R cycles again
		m, _ = updateModel(t, m, keyMsg("R"))
		mode2 := m.Core.Playback().RepeatMode()
		if mode2 == mode1 {
			t.Error("repeat mode should change after second R")
		}

		// Third R should cycle back to initial
		m, _ = updateModel(t, m, keyMsg("R"))
		if m.Core.Playback().RepeatMode() != initial {
			t.Errorf("repeat mode = %v, want %v (back to initial)", m.Core.Playback().RepeatMode(), initial)
		}
	})

	t.Run("toggle shuffle with S", func(t *testing.T) {
		m := newIntegrationTestModel(t)
		initial := m.Core.Playback().Shuffle()

		m, _ = updateModel(t, m, keyMsg("S"))
		if m.Core.Playback().Shuffle() == initial {
			t.Error("shuffle should toggle")
		}

		m, _ = updateModel(t, m, keyMsg("S"))
		if m.Core.Playback().Shuffle() != initial {
			t.Error("shuffle should toggle back")
		}
	})
}

// --- Space Key Tests ---

func TestIntegration_SpaceKey(t *testing.T) {
	t.Run("space toggles play/pause immediately", func(t *testing.T) {
		m := newIntegrationTestModel(t)
		mock := testPlayer(m.Core)
		mock.SetState(player.Playing)

		// Press space - should immediately toggle play/pause
		m, _ = updateModel(t, m, keyMsg("space"))

		// Should trigger pause immediately
		if mock.State() != player.Paused {
			t.Errorf("player state = %v, want Paused", mock.State())
		}
	})

	t.Run("space resumes paused playback", func(t *testing.T) {
		m := newIntegrationTestModel(t)
		mock := testPlayer(m.Core)
		mock.SetState(player.Paused)

		// Press space
		m, _ = updateModel(t, m, keyMsg("space"))

		// Should resume
		if mock.State() != player.Playing {
			t.Errorf("player state = %v, want Playing", mock.State())
		}
	})
}

// --- Stop Behavior Tests ---

func TestIntegration_StopBehavior(t *testing.T) {
	t.Run("s stops playback from any state", func(t *testing.T) {
		states := []player.State{player.Playing, player.Paused}

		for _, initialState := range states {
			t.Run(initialState.String(), func(t *testing.T) {
				m := newIntegrationTestModel(t)
				mock := testPlayer(m.Core)
				mock.SetState(initialState)

				m, _ = updateModel(t, m, keyMsg("s"))

				if mock.State() != player.Stopped {
					t.Errorf("player state = %v, want Stopped", mock.State())
				}
			})
		}
	})
}

// --- Queue Panel Interaction Tests ---

func TestIntegration_QueuePanelInteraction(t *testing.T) {
	t.Run("jump to track from queue panel", func(t *testing.T) {
		m := newIntegrationTestModel(t)
		m.Core.Playback().AddTracks(
			core.Track{Path: "/a.mp3"},
			core.Track{Path: "/b.mp3"},
			core.Track{Path: "/c.mp3"},
		)
		m.Layout.ShowQueue()
		m.Navigation.SetFocus(navctl.FocusQueue)

		// Simulate JumpToTrack action (normally sent by queue panel)
		m, _ = updateModel(t, m, queuepanel.ActionMsg(queuepanel.JumpToTrack{Index: 2}))

		if m.Core.Playback().QueueCurrentIndex() != 2 {
			t.Errorf("queue index = %d, want 2", m.Core.Playback().QueueCurrentIndex())
		}
		// Note: PlayTrackAtIndex now uses PlaybackService.Play() which triggers
		// async events instead of returning commands directly
		mock := testPlayer(m.Core)
		if mock.State() != player.Playing {
			t.Errorf("player state = %v, want Playing", mock.State())
		}
	})
}

// --- Error Handling Tests ---

func TestIntegration_ErrorHandling(t *testing.T) {
	t.Run("error overlay blocks all keys until dismissed", func(t *testing.T) {
		m := newIntegrationTestModel(t)
		m.Popups.ShowError("Test error")
		initialFocus := m.Navigation.Focus()

		// Try to toggle queue - should be blocked by error overlay
		m, _ = updateModel(t, m, keyMsg("p"))

		// Error should be dismissed (any key dismisses)
		if m.Popups.ErrorMsg() != "" {
			t.Error("error should be dismissed after key press")
		}
		// Focus should be unchanged (key was consumed by error dismissal)
		if m.Navigation.Focus() != initialFocus {
			t.Errorf("focus = %v, want %v", m.Navigation.Focus(), initialFocus)
		}
	})

	t.Run("any key dismisses error overlay", func(t *testing.T) {
		keys := []string{"x", keyEnter, keyEscape, " ", "tab"}

		for _, key := range keys {
			t.Run(key, func(t *testing.T) {
				m := newIntegrationTestModel(t)
				m.Popups.ShowError("Test error")

				m, _ = updateModel(t, m, keyMsg(key))

				if m.Popups.ErrorMsg() != "" {
					t.Errorf("ErrorMsg = %q, want empty after %q", m.Popups.ErrorMsg(), key)
				}
			})
		}
	})
}

// --- Quit Tests ---

func TestIntegration_QuitBehavior(t *testing.T) {
	t.Run("q stops player and closes state", func(t *testing.T) {
		m := newIntegrationTestModel(t)
		mock := testPlayer(m.Core)
		mock.SetState(player.Playing)

		_, cmd := m.Update(keyMsg("q"))

		if cmd == nil {
			t.Fatal("expected quit command")
		}
		if _, ok := cmd().(tea.QuitMsg); !ok {
			t.Error("the quit command does not end the program")
		}
		if mock.State() != player.Stopped {
			t.Error("player should be stopped")
		}
	})

	t.Run("ctrl+c stops player and closes state", func(t *testing.T) {
		m := newIntegrationTestModel(t)
		mock := testPlayer(m.Core)
		mock.SetState(player.Playing)

		_, cmd := m.Update(tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl})

		if cmd == nil {
			t.Fatal("expected quit command")
		}
		if _, ok := cmd().(tea.QuitMsg); !ok {
			t.Error("the quit command does not end the program")
		}
		if mock.State() != player.Stopped {
			t.Error("player should be stopped")
		}
	})
}

// keyMsg is the press of key, named as testutil.Key names it.
func keyMsg(key string) tea.Msg {
	return testutil.Key(key)
}

// --- Escape Tests ---

func TestIntegration_EscapeClosesScanReport(t *testing.T) {
	tests := []struct {
		name        string
		key         string
		wantVisible bool
	}{
		{"esc closes it", keyEscape, false},
		{"enter closes it", keyEnter, false},
		{"another key leaves it open", "j", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := newIntegrationTestModel(t)
			m.Popups.ShowScanReport(&core.ScanStats{})

			m, _ = updateModel(t, m, keyMsg(tt.key))

			if got := m.Popups.IsVisible(popupctl.ScanReport); got != tt.wantVisible {
				t.Errorf("scan report visible = %v, want %v", got, tt.wantVisible)
			}
		})
	}
}

// newFocusedQueueModel returns a model with three tracks queued, the queue
// panel visible and focused.
func newFocusedQueueModel(t *testing.T) Model {
	t.Helper()
	m := newIntegrationTestModel(t)
	m.Core.Playback().AddTracks(
		core.Track{Path: "/a.mp3"},
		core.Track{Path: "/b.mp3"},
		core.Track{Path: "/c.mp3"},
	)
	m.Layout.ShowQueue()
	m.SetFocus(navctl.FocusQueue)
	return m
}

// pressKey sends a key to the model, then feeds it the messages of the
// command it returns, as the Bubble Tea runtime would.
func pressKey(t *testing.T, m Model, key string) Model {
	t.Helper()
	m, cmd := updateModel(t, m, keyMsg(key))
	msgs, _ := drain(t, cmd)
	for _, msg := range msgs {
		m, _ = updateModel(t, m, msg)
	}
	return m
}

func TestIntegration_EscapeInQueuePanel(t *testing.T) {
	t.Run("with tracks selected, esc clears the selection and keeps the focus", func(t *testing.T) {
		m := newFocusedQueueModel(t)
		m = pressKey(t, m, "x")
		if !m.Layout.QueuePanel().HasSelection() {
			t.Fatal("x should select the track under the cursor")
		}

		m = pressKey(t, m, keyEscape)

		if m.Layout.QueuePanel().HasSelection() {
			t.Error("selection should be empty after esc")
		}
		if m.Navigation.Focus() != navctl.FocusQueue {
			t.Errorf("focus = %v, want navctl.FocusQueue", m.Navigation.Focus())
		}
		if !m.Layout.QueuePanel().IsFocused() {
			t.Error("queue panel should still report itself focused")
		}
	})

	t.Run("with nothing selected, esc returns the focus to the navigator", func(t *testing.T) {
		m := newFocusedQueueModel(t)

		m = pressKey(t, m, keyEscape)

		if m.Navigation.Focus() != navctl.FocusNavigator {
			t.Errorf("focus = %v, want navctl.FocusNavigator", m.Navigation.Focus())
		}
		if m.Layout.QueuePanel().IsFocused() {
			t.Error("queue panel should no longer report itself focused")
		}
	})

	t.Run("with an empty queue, esc returns the focus to the navigator", func(t *testing.T) {
		m := newIntegrationTestModel(t)
		m.Layout.ShowQueue()
		m.SetFocus(navctl.FocusQueue)

		m = pressKey(t, m, keyEscape)

		if m.Navigation.Focus() != navctl.FocusNavigator {
			t.Errorf("focus = %v, want navctl.FocusNavigator", m.Navigation.Focus())
		}
	})

	t.Run("with tracks selected, two esc clear the selection then leave", func(t *testing.T) {
		m := newFocusedQueueModel(t)
		m = pressKey(t, m, "x")

		m = pressKey(t, m, keyEscape)
		m = pressKey(t, m, keyEscape)

		if m.Layout.QueuePanel().HasSelection() {
			t.Error("selection should be empty")
		}
		if m.Navigation.Focus() != navctl.FocusNavigator {
			t.Errorf("focus = %v, want navctl.FocusNavigator", m.Navigation.Focus())
		}
		if m.Layout.QueuePanel().IsFocused() {
			t.Error("queue panel should no longer report itself focused")
		}
	})
}
