package keymap

import (
	"unicode"

	tea "charm.land/bubbletea/v2"
)

// Canonical returns the binding string of msg, read by the position of the key
// on the keyboard. A terminal sends the character of the user's layout, so the
// key bound to "p" arrives as "з" on a Russian keyboard and matches nothing;
// such a character is mapped back to the position the binding was written for,
// modifiers kept ("ctrl+ф" becomes "ctrl+a").
func Canonical(msg tea.KeyPressMsg) string {
	s := msg.String()

	out := make([]rune, 0, len(s))
	for _, r := range s {
		if mapped, ok := positions[r]; ok {
			out = append(out, mapped)
			continue
		}
		out = append(out, r)
	}
	return string(out)
}

// positions maps the character a layout types on a key to the character the
// binding is written with. Only the keys whose character differs from the US
// layout are listed.
//
// Only the Russian layout is supported. A table per layout would not do: the
// same Cyrillic character sits on different keys in different Cyrillic layouts.
var positions = func() map[rune]rune {
	m := make(map[rune]rune)
	add := func(layout, us string) {
		keys, binds := []rune(layout), []rune(us)
		for i := range keys {
			m[keys[i]] = binds[i]
			m[unicode.ToUpper(keys[i])] = unicode.ToUpper(binds[i])
		}
	}

	// Russian ЙЦУКЕН, in the positions of the US rows. The keys it puts on
	// punctuation elsewhere (х ъ, ж э, б ю) are left out: none of them is bound.
	add("йцукенгшщз", "qwertyuiop")
	add("фывапролд", "asdfghjkl")
	add("ячсмить", "zxcvbnm")

	// The keys the US layout binds to "/" and "?" type "." and "," here, so a
	// press of either opens the search and the help on a Russian keyboard.
	m['.'] = '/'
	m[','] = '?'

	return m
}()
