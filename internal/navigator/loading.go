package navigator

import (
	"slices"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/llehouerou/waves/internal/ui/request"
)

// listGrace is how long a read of a SlowSource is waited for before it is left
// to run: too short to be noticed, long enough for a disk that answers.
const listGrace = 20 * time.Millisecond

// listing is what a read brought back: the destination of a move with its items
// and its parent's, or the items of a preview.
type listing[T Node] struct {
	found  bool // the move has a destination
	dest   T
	items  []T
	parent []T
	on     func(T) bool // the node the cursor goes to; nil for the first one
	err    error
}

// ReadMsg is the answer of a read that outlived listGrace: hand it to Update.
type ReadMsg[T Node] struct {
	request request.ID
	listing listing[T]
}

// read returns what fn, a read of the source, brings. A SlowSource is waited
// for listGrace at most: then ok is false, pending waits for the answer and
// the command that brings it is kept for Reads. fn runs in a goroutine then:
// it must not touch m.
func (m *Model[T]) read(pending *request.Pending, fn func() listing[T]) (l listing[T], ok bool) {
	if _, slow := m.source.(SlowSource[T]); !slow {
		return fn(), true
	}
	answer := make(chan listing[T], 1)
	go func() { answer <- fn() }()
	// The one wait Update allows itself: too short to be noticed, and a folder
	// that answers within it shows at once, with no "Loading…" flashing.
	select {
	case l = <-answer:
		return l, true
	case <-time.After(listGrace):
	}
	m.reads = append(m.reads, pending.Ask(func(id request.ID) tea.Cmd {
		return func() tea.Msg { return ReadMsg[T]{request: id, listing: <-answer} }
	}))
	return l, false
}

// Reads returns the commands that wait for the reads left running since the
// last call: the caller runs them and hands their ReadMsg to Update.
func (m *Model[T]) Reads() tea.Cmd {
	reads := m.reads
	m.reads = nil
	return tea.Batch(reads...)
}

// listDest reads dest for a move, and its parent's items unless given.
func listDest[T Node](source Source[T], dest T, parent []T) listing[T] {
	items, err := source.Children(dest)
	if err != nil {
		return listing[T]{dest: dest, err: err}
	}
	if parent == nil {
		parent = listParent(source, dest)
	}
	return listing[T]{found: true, dest: dest, items: items, parent: parent}
}

// listParent returns the items of the parent of node, for the left column:
// none at the root, and none when the parent cannot be listed.
func listParent[T Node](source Source[T], node T) []T {
	parent := source.Parent(node)
	if parent == nil {
		return nil
	}
	items, err := source.Children(*parent)
	if err != nil {
		return nil
	}
	return items
}

// move lands on what fn reads, at once or when a slow source answers: until
// then the navigator stays where it is and its header says it opens name. The
// latest move asked wins. It reports whether the navigator has moved, and the
// error of a read that answered at once and failed: it stays then.
func (m *Model[T]) move(name string, fn func() listing[T]) (bool, error) {
	m.moving.Forget()
	l, ok := m.read(&m.moving, fn)
	if !ok {
		m.opening = name
		return false, nil
	}
	return m.land(l)
}

// land applies the listing of a move.
func (m *Model[T]) land(l listing[T]) (bool, error) {
	if l.err != nil || !l.found {
		return false, l.err
	}
	m.current = l.dest
	m.currentItems = l.items
	m.cursor.Reset()
	if l.on != nil {
		m.jumpTo(l.on)
	}
	m.setParent(l.parent)
	m.updatePreview()
	return true, nil
}

// setParent sets the left column, its cursor on the current container.
func (m *Model[T]) setParent(items []T) {
	m.parentItems = items
	currentID := m.current.ID()
	m.parentCursor = slices.IndexFunc(items, func(n T) bool { return n.ID() == currentID })
}

// Refresh reloads the current directory contents. It is no move: it is waited
// for apart from one, and only a new Refresh replaces it.
func (m *Model[T]) Refresh() {
	source, current := m.source, m.current
	if slow, ok := source.(SlowSource[T]); ok {
		// A read still running may predate what is refreshed for, and what is
		// previewed may be what was deleted.
		slow.ForgetListing(current)
		if selected := m.Selected(); selected != nil {
			slow.ForgetListing(*selected)
		}
		m.previewItems = nil
		m.previewing.Forget()
	}
	m.refreshing.Forget()
	l, ok := m.read(&m.refreshing, func() listing[T] { return listDest(source, current, nil) })
	if ok {
		m.refreshed(l)
	}
}

// refreshed applies the listing of a Refresh, unless the navigator has left the
// container it lists. A listing that failed empties the list and is not told.
func (m *Model[T]) refreshed(l listing[T]) {
	if l.dest.ID() != m.current.ID() {
		return
	}
	m.currentItems = l.items
	if l.err == nil {
		m.cursor.ClampToBounds(len(m.currentItems))
		m.setParent(l.parent)
	}
	m.updatePreview()
}

// updatePreview loads the preview content for the selected item.
func (m *Model[T]) updatePreview() {
	m.previewItems = nil
	m.previewLines = nil
	m.previewing.Forget()

	if len(m.currentItems) == 0 || m.cursor.Pos() >= len(m.currentItems) {
		return
	}

	selected := m.currentItems[m.cursor.Pos()]

	// Check if the node provides width-aware preview lines
	if provider, ok := any(selected).(PreviewProviderWithWidth); ok {
		if lines := provider.PreviewLinesWithWidth(m.previewColumnWidth()); lines != nil {
			m.previewLines = lines
			return
		}
	}

	// Check if the node provides custom preview lines
	if provider, ok := any(selected).(PreviewProvider); ok {
		if lines := provider.PreviewLines(); lines != nil {
			m.previewLines = lines
			return
		}
	}

	// Default: show children for containers
	if selected.IsContainer() {
		source := m.source
		l, ok := m.read(&m.previewing, func() listing[T] {
			items, err := source.Children(selected)
			if err != nil {
				return listing[T]{} // a preview that fails shows nothing
			}
			return listing[T]{items: items}
		})
		if ok {
			m.previewItems = l.items
		}
	}
}

// previewColumnWidth calculates the width of the preview column.
func (m *Model[T]) previewColumnWidth() int {
	if m.width == 0 {
		return 40 // reasonable default
	}
	innerWidth := m.width - 4        // border
	availableWidth := innerWidth - 2 // separators
	parentColWidth := availableWidth / 5
	currentColWidth := (availableWidth * 2) / 5
	return availableWidth - parentColWidth - currentColWidth
}
