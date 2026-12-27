package keymap

import (
	"strings"
	"testing"
	"unicode"
	"unicode/utf8"
)

// russianOf returns the character a Russian keyboard types where the US layout
// has us, and 0 when the layout types us on that key itself.
func russianOf(us rune) rune {
	for ru, mapped := range positions {
		if mapped == us {
			return ru
		}
	}
	return 0
}

// Every binding is reachable on a Russian keyboard: a letter reads back from the
// Cyrillic character its key types, and a character the layout types itself
// ("/" from ".", "?" from ",") reads as the binding written for it. A binding no
// press can reach fails here rather than staying dead on a Russian keyboard.
func TestEveryBindingIsReachableOnARussianKeyboard(t *testing.T) {
	names := producibleKeyNames()

	for _, b := range Bindings {
		for _, key := range b.Keys {
			for part := range strings.SplitSeq(key, " ") {
				name := part
				if i := strings.LastIndex(part, "+"); i > 0 {
					name = part[i+1:] // modifiers are named in Latin on any layout
				}

				r, size := utf8.DecodeRuneInString(name)
				if size != len(name) {
					// A named key ("tab", "f1"): Bubble Tea names it whatever the layout.
					if !names[name] {
						t.Errorf("%s: key %q has the part %q, which no layout produces", b.Action, key, name)
					}
					continue
				}

				ru := russianOf(r)
				if ru == 0 && unicode.IsLetter(r) {
					t.Errorf("%s: key %q has no Russian keyboard press that reads as it", b.Action, key)
					continue
				}
				if ru == 0 {
					ru = r // the layout types this character on the key itself
				}
				if got := Canonical(press(ru)); got != name {
					t.Errorf("%s: Canonical(%q) = %q, want %q", b.Action, ru, got, name)
				}
			}
		}
	}
}
