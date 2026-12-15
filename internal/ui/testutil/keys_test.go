package testutil

import "testing"

func TestKeyNamesItself(t *testing.T) {
	for _, key := range []string{
		"enter", "esc", "space", "pgdown", "f1", "f12",
		"a", "G", "?", "é", "abc",
		"ctrl+u", "shift+tab", "ctrl+alt+d", "alt+enter",
	} {
		if got := Key(key).String(); got != key {
			t.Errorf("Key(%q).String() = %q", key, got)
		}
	}
	if got := Key("space").Text; got != " " {
		t.Errorf(`Key("space").Text = %q, want " "`, got)
	}
}
