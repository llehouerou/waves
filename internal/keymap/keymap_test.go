//nolint:goconst // test cases intentionally repeat strings for readability
package keymap

import (
	"strings"
	"testing"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"
)

func TestByContext(t *testing.T) {
	tests := []struct {
		name            string
		context         string
		expectNonEmpty  bool
		expectMinLength int
	}{
		{"global context", "global", true, 5},
		{"playback context", "playback", true, 5},
		{"navigator context", "navigator", true, 5},
		{"queue context", "queue", true, 5},
		{"playlist context", "playlist", true, 1},
		{"playlist-track context", "playlist-track", true, 1},
		{"library context", "library", true, 1},
		{"filebrowser context", "filebrowser", true, 1},
		{"albumview context", "albumview", true, 1},
		{"unknown context returns empty", "unknown", false, 0},
		{"empty context returns empty", "", false, 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := ByContext(tt.context)

			if tt.expectNonEmpty && len(result) == 0 {
				t.Errorf("ByContext(%q) returned empty, expected non-empty", tt.context)
			}

			if !tt.expectNonEmpty && len(result) != 0 {
				t.Errorf("ByContext(%q) returned %d items, expected empty", tt.context, len(result))
			}

			if len(result) < tt.expectMinLength {
				t.Errorf("ByContext(%q) returned %d items, expected at least %d", tt.context, len(result), tt.expectMinLength)
			}

			// Verify all returned bindings have the correct context
			for _, binding := range result {
				if binding.Context != tt.context {
					t.Errorf("binding context = %q, want %q", binding.Context, tt.context)
				}
			}
		})
	}
}

func TestByContextGlobalBindings(t *testing.T) {
	globalBindings := ByContext("global")

	// Check that essential global bindings exist
	expectedActions := []Action{
		ActionQuit,
		ActionSwitchFocus,
		ActionToggleQueue,
		ActionHelp,
	}

	for _, action := range expectedActions {
		found := false
		for _, b := range globalBindings {
			if b.Action == action {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("expected action %q in global bindings", action)
		}
	}
}

func TestByContextPlaybackBindings(t *testing.T) {
	playbackBindings := ByContext("playback")

	// Check that essential playback bindings exist
	expectedActions := []Action{
		ActionPlayPause,
		ActionStop,
		ActionNextTrack,
		ActionPrevTrack,
	}

	for _, action := range expectedActions {
		found := false
		for _, b := range playbackBindings {
			if b.Action == action {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("expected action %q in playback bindings", action)
		}
	}
}

func TestBindingsHaveRequiredFields(t *testing.T) {
	for i, b := range Bindings {
		if b.Action == "" {
			t.Errorf("binding[%d] has empty Action", i)
		}
		if len(b.Keys) == 0 {
			t.Errorf("binding[%d] (%s) has no Keys", i, b.Action)
		}
		if b.Description == "" {
			t.Errorf("binding[%d] (%s) has empty Description", i, b.Action)
		}
		if b.Context == "" {
			t.Errorf("binding[%d] (%s) has empty Context", i, b.Action)
		}
	}
}

// The downloads view resolves keys against its own context; the global
// resolver must keep the library meaning of keys shared with it.
func TestGlobalResolverKeepsLibraryKeys(t *testing.T) {
	r := NewResolver(Bindings)
	if got := r.Resolve("i"); got != ActionSimilarArtists {
		t.Errorf("Resolve(i) = %q, want %q (downloads bindings must precede library ones)", got, ActionSimilarArtists)
	}
	if got := NewResolver(ByContext(ContextDownloads)).Resolve("i"); got != ActionImportDownload {
		t.Errorf("downloads Resolve(i) = %q, want %q", got, ActionImportDownload)
	}
}

func TestBindingsHaveValidContexts(t *testing.T) {
	validContexts := map[string]bool{
		"global":         true,
		"navigator":      true,
		"queue":          true,
		"playback":       true,
		"playlist":       true,
		"playlist-track": true,
		"library":        true,
		"filebrowser":    true,
		"albumview":      true,
		"downloads":      true,
	}

	for i, b := range Bindings {
		if !validContexts[b.Context] {
			t.Errorf("binding[%d] (%s) has invalid context: %q", i, b.Action, b.Context)
		}
	}
}

// producibleKeyNames returns every key name Bubble Tea v2 gives a key press:
// the String() of each ASCII and special key code, with any of ctrl, alt and
// shift held.
func producibleKeyNames() map[string]bool {
	names := make(map[string]bool)
	// Special keys follow KeyExtended: the sweep over-approximates on purpose,
	// unknown codes only add names no binding uses.
	var codes []rune
	for c := range rune(0x80) {
		codes = append(codes, c)
	}
	for c := tea.KeyExtended + 1; c <= tea.KeyExtended+1000; c++ {
		codes = append(codes, c)
	}
	for _, code := range codes {
		for mod := range tea.KeyMod(8) { // every set of shift (1), alt (2) and ctrl (4)
			if s := (tea.Key{Code: code, Mod: mod}).String(); s != "" {
				names[s] = true
			}
		}
	}
	return names
}

// A binding Bubble Tea can never produce is a key the user cannot press.
func TestBindingsKeysAreProducibleByBubbleTea(t *testing.T) {
	names := producibleKeyNames()
	for _, b := range Bindings {
		for _, key := range b.Keys {
			parts := []string{key}
			if utf8.RuneCountInString(key) > 1 {
				parts = strings.Split(key, " ")
			}
			for _, part := range parts {
				if utf8.RuneCountInString(part) != 1 && !names[part] {
					t.Errorf("%s: key %q has part %q, which Bubble Tea never produces", b.Action, key, part)
				}
			}
		}
	}
}

// A terminal on the legacy xterm encoding drops the shift of an arrow, so
// Alt+Shift+Left arrives as alt alone: the long seek is bound to alt+left and
// alt+right as well, and both keys reach it.
func TestLongSeekIsBoundToAltAlone(t *testing.T) {
	r := NewResolver(Bindings)
	for _, tc := range []struct {
		key  string
		want Action
	}{
		{"alt+shift+left", ActionSeekBackLong},
		{"alt+left", ActionSeekBackLong},
		{"alt+shift+right", ActionSeekForwardLong},
		{"alt+right", ActionSeekForwardLong},
		{"shift+left", ActionSeekBack},
		{"shift+right", ActionSeekForward},
	} {
		if got := r.Resolve(tc.key); got != tc.want {
			t.Errorf("Resolve(%s) = %q, want %q", tc.key, got, tc.want)
		}
	}
}

// D keeps only the selection in the queue and clears the completed downloads
// in the downloads view: each view resolves it against its own context.
func TestQueueResolverKeepsSelectedOnD(t *testing.T) {
	if got := NewResolver(ByContext(ContextQueue)).Resolve("D"); got != ActionKeepSelected {
		t.Errorf("queue Resolve(D) = %q, want %q", got, ActionKeepSelected)
	}
	if got := NewResolver(ByContext(ContextDownloads)).Resolve("D"); got != ActionClearCompleted {
		t.Errorf("downloads Resolve(D) = %q, want %q", got, ActionClearCompleted)
	}
}

// Every key the shared list cursor moves on in the queue has a queue binding,
// so the help lists it when the queue has the focus. home and end are the
// exception: they are Playback keys (first/last track), listed in the
// Playback section the help shows next to the queue's.
func TestQueueBindsEveryCursorKey(t *testing.T) {
	r := NewResolver(ByContext(ContextQueue))
	for key, want := range map[string]Action{
		"j": ActionMoveDown, "down": ActionMoveDown,
		"k": ActionMoveUp, "up": ActionMoveUp,
		"g": ActionJumpStart, "G": ActionJumpEnd,
		"ctrl+d": ActionPageDown, "ctrl+u": ActionPageUp,
	} {
		if got := r.Resolve(key); got != want {
			t.Errorf("queue Resolve(%q) = %q, want %q", key, got, want)
		}
	}
}
