// internal/ui/helpbindings/filter.go
package helpbindings

import (
	"unicode/utf8"

	"github.com/llehouerou/waves/internal/keymap"
	"github.com/llehouerou/waves/internal/ui"
	"github.com/llehouerou/waves/internal/ui/search"
)

// maxQueryShown is how many characters of the query the title line shows, the
// newest ones: a long query never widens the box past them.
const maxQueryShown = 10

// filter narrows the list by what has been typed, with the matching the search
// popup uses (internal/ui/search): fuzzy, word by word, best first. The list
// keeps its own order, so the categories stay where they are.
//
// A query of one character is matched against the keys alone, so a key is found
// at once and no description gets in the way.
type filter struct {
	matcher    *search.TrigramMatcher
	keyMatcher *search.TrigramMatcher
	query      string
}

// newFilter builds the matchers over bindings: one over the descriptions and the
// keys, the other over the keys alone.
func newFilter(bindings []keymap.Binding) filter {
	items := make([]search.Item, len(bindings))
	keys := make([]search.Item, len(bindings))
	for i, b := range bindings {
		items[i] = bindingItem{binding: b}
		keys[i] = bindingItem{binding: b, keysOnly: true}
	}
	return filter{
		matcher:    search.NewTrigramMatcher(items),
		keyMatcher: search.NewTrigramMatcher(keys),
	}
}

// add adds what a key press or a paste types to the query, and reports whether
// anything was added.
func (f *filter) add(s string) bool {
	if s = ui.Printable(s); s == "" {
		return false
	}
	f.query += s
	return true
}

// backspace erases the last character of the query, and reports whether one was
// left to erase.
func (f *filter) backspace() bool {
	if f.query == "" {
		return false
	}
	_, size := utf8.DecodeLastRuneInString(f.query)
	f.query = f.query[:len(f.query)-size]
	return true
}

// shown is the query as the title line shows it: its last maxQueryShown
// characters, with "…" in front when older ones are cut away.
func (f filter) shown() string {
	runes := []rune(f.query)
	if len(runes) <= maxQueryShown {
		return f.query
	}
	return "…" + string(runes[len(runes)-maxQueryShown+1:])
}

// matches returns the bindings the query keeps, in the order the list has them:
// all of them while nothing is typed. One character is matched against the keys
// alone; anything longer against the descriptions and the keys.
func (f *filter) matches(bindings []keymap.Binding) []keymap.Binding {
	if f.query == "" {
		return bindings
	}
	matcher := f.matcher
	if utf8.RuneCountInString(f.query) == 1 {
		matcher = f.keyMatcher
	}
	found := matcher.Search(f.query)
	kept := make([]bool, len(bindings))
	for _, match := range found {
		kept[match.Index] = true
	}
	out := make([]keymap.Binding, 0, len(found))
	for i, b := range bindings {
		if kept[i] {
			out = append(out, b)
		}
	}
	return out
}

// bindingItem is a binding as the matcher sees it. keysOnly matches it against
// its keys alone, for a query of one character.
type bindingItem struct {
	binding  keymap.Binding
	keysOnly bool
}

// FilterValue returns what the query is matched against.
func (i bindingItem) FilterValue() string {
	if i.keysOnly {
		return formatKeys(i.binding.Keys)
	}
	return i.binding.Description + " " + formatKeys(i.binding.Keys)
}

// DisplayText returns the line the binding is shown as.
func (i bindingItem) DisplayText() string {
	return formatKeys(i.binding.Keys) + "  " + i.binding.Description
}
