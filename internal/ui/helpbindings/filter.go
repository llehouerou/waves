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

// filter narrows the bindings by what has been typed, with the matching the
// search popup uses (internal/ui/search): fuzzy, word by word, best first. The
// list keeps its own order, so the categories stay where they are.
type filter struct {
	items   []search.Item
	matcher *search.TrigramMatcher
	query   string
}

// newFilter builds the matcher over bindings.
func newFilter(bindings []keymap.Binding) filter {
	f := filter{items: make([]search.Item, len(bindings))}
	for i, b := range bindings {
		f.items[i] = bindingItem{binding: b}
	}
	f.matcher = search.NewTrigramMatcher(f.items)
	return f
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
// all of them while nothing is typed.
func (f *filter) matches(bindings []keymap.Binding) []keymap.Binding {
	if f.query == "" {
		return bindings
	}
	found := f.matcher.Search(f.query)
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

// bindingItem is a binding as the matcher sees it: its description and its keys
// to match against.
type bindingItem struct{ binding keymap.Binding }

// FilterValue returns what the query is matched against.
func (i bindingItem) FilterValue() string {
	return i.binding.Description + " " + formatKeys(i.binding.Keys)
}

// DisplayText returns the line the binding is shown as.
func (i bindingItem) DisplayText() string {
	return formatKeys(i.binding.Keys) + "  " + i.binding.Description
}
