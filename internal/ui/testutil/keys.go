package testutil

import (
	"fmt"
	"strings"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"
)

// namedKeys are the keys Bubble Tea names rather than reporting as text.
var namedKeys = func() map[string]rune {
	keys := map[string]rune{
		"enter": tea.KeyEnter, "tab": tea.KeyTab, "backspace": tea.KeyBackspace,
		"esc": tea.KeyEscape, "space": tea.KeySpace,
		"up": tea.KeyUp, "down": tea.KeyDown, "left": tea.KeyLeft, "right": tea.KeyRight,
		"home": tea.KeyHome, "end": tea.KeyEnd, "pgup": tea.KeyPgUp, "pgdown": tea.KeyPgDown,
		"insert": tea.KeyInsert, "delete": tea.KeyDelete,
	}
	for i := range 12 {
		keys[fmt.Sprintf("f%d", i+1)] = tea.KeyF1 + rune(i)
	}
	return keys
}()

var modifiers = map[string]tea.KeyMod{"ctrl": tea.ModCtrl, "alt": tea.ModAlt, "shift": tea.ModShift}

// Key returns the key press whose String() is key, as Bubble Tea reports it:
// a named key ("enter", "space", "pgdown"), a key with modifiers ("ctrl+u",
// "shift+tab", "ctrl+alt+d"), a character ("a", "G", "?"), or text typed at
// once ("abc").
func Key(key string) tea.KeyPressMsg {
	if code, ok := namedKeys[key]; ok {
		k := tea.KeyPressMsg{Code: code}
		if code == tea.KeySpace {
			k.Text = " "
		}
		return k
	}
	if r, size := utf8.DecodeRuneInString(key); size == len(key) {
		return tea.KeyPressMsg{Code: r, Text: key}
	}
	if i := strings.LastIndex(key, "+"); i > 0 && i < len(key)-1 {
		var mod tea.KeyMod
		for name := range strings.SplitSeq(key[:i], "+") {
			m, ok := modifiers[name]
			if !ok {
				return tea.KeyPressMsg{Code: tea.KeyExtended, Text: key}
			}
			mod |= m
		}
		k := Key(key[i+1:])
		// A key with ctrl or alt types nothing.
		k.Text, k.Mod = "", mod
		return k
	}
	return tea.KeyPressMsg{Code: tea.KeyExtended, Text: key}
}
