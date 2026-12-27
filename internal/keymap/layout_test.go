package keymap

import (
	"testing"

	tea "charm.land/bubbletea/v2"
)

// press builds the key press of a character typed on its own, as a terminal
// sends it: the character is both the code and the text.
func press(r rune) tea.KeyPressMsg {
	return tea.KeyPressMsg{Code: r, Text: string(r)}
}

// held builds the key press of a character held with a modifier, which types
// nothing: Bubble Tea names it from the code alone.
func held(r rune, mod tea.KeyMod) tea.KeyPressMsg {
	return tea.KeyPressMsg{Code: r, Mod: mod}
}

// A character a layout types where the US layout has another is read as the
// binding of that position, in both cases and with modifiers.
func TestCanonical_LayoutCharacters(t *testing.T) {
	tests := []struct {
		name string
		msg  tea.KeyPressMsg
		want string
	}{
		{"Russian p", press('з'), "p"},
		{"Russian f", press('а'), "f"},
		{"Russian y", press('н'), "y"},
		{"Russian z", press('я'), "z"},
		{"Russian shift", press('З'), "P"},
		{"Russian favorite", press('А'), "F"},
		{"Russian with ctrl", held('ф', tea.ModCtrl), "ctrl+a"},
		{"Russian undo", held('я', tea.ModCtrl), "ctrl+z"},
		{"Russian search", press('.'), "/"},
		{"Russian help", press(','), "?"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := Canonical(tt.msg); got != tt.want {
				t.Errorf("Canonical = %q, want %q", got, tt.want)
			}
		})
	}
}

// What the US layout types is left as it is: the bindings are written in it.
// "." and "," are the exception: a Russian keyboard types them where the US
// layout has "/" and "?", so they read as those bindings.
func TestCanonical_USCharacters(t *testing.T) {
	for _, r := range "abcdefghijklmnopqrstuvwxyz+-=" {
		if got := Canonical(press(r)); got != string(r) {
			t.Errorf("Canonical(%q) = %q, want %q", r, got, string(r))
		}
	}
}

// Named keys are what Bubble Tea names them, whatever the layout.
func TestCanonical_NamedKeys(t *testing.T) {
	tests := []struct {
		msg  tea.KeyPressMsg
		want string
	}{
		{tea.KeyPressMsg{Code: tea.KeyEnter}, "enter"},
		{tea.KeyPressMsg{Code: tea.KeyEscape}, "esc"},
		{tea.KeyPressMsg{Code: tea.KeyPgDown}, "pgdown"},
		{tea.KeyPressMsg{Code: tea.KeySpace, Text: " "}, "space"},
		{tea.KeyPressMsg{Code: tea.KeyTab, Mod: tea.ModShift}, "shift+tab"},
	}

	for _, tt := range tests {
		t.Run(tt.want, func(t *testing.T) {
			if got := Canonical(tt.msg); got != tt.want {
				t.Errorf("Canonical = %q, want %q", got, tt.want)
			}
		})
	}
}
