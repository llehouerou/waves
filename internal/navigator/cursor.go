package navigator

import "slices"

// jumpTo moves the cursor to the first item that matches, centered, and
// reports whether one does.
func (m *Model[T]) jumpTo(match func(T) bool) bool {
	i := slices.IndexFunc(m.currentItems, match)
	if i < 0 {
		return false
	}
	m.cursor.Jump(i, len(m.currentItems), m.listHeight())
	m.cursor.Center(len(m.currentItems), m.listHeight())
	return true
}

// CancelOpening drops an opening still waited for, when the user acts on what
// is shown: the latest action wins. A refresh is no opening and stays.
func (m *Model[T]) CancelOpening() {
	if !m.refreshing {
		m.moving.Forget()
	}
}

// cursorMoved follows a move of the cursor: it cancels an opening, and the
// preview follows.
func (m *Model[T]) cursorMoved() {
	m.CancelOpening()
	m.updatePreview()
}

// FocusByName selects the item with the given display name.
// If not found, selection stays at current position.
func (m *Model[T]) FocusByName(name string) {
	if m.jumpTo(func(n T) bool { return n.DisplayName() == name }) {
		m.cursorMoved()
	}
}

// SelectByID selects the item with the given ID in the current view.
// Returns true if found, false otherwise. Does not navigate to other containers.
func (m *Model[T]) SelectByID(id string) bool {
	found := m.jumpTo(func(n T) bool { return n.ID() == id })
	if found {
		m.cursorMoved()
	}
	return found
}

// Selected returns a pointer to the currently selected item, or nil if none.
func (m Model[T]) Selected() *T {
	if len(m.currentItems) == 0 || m.cursor.Pos() >= len(m.currentItems) {
		return nil
	}
	return &m.currentItems[m.cursor.Pos()]
}

// SelectedName returns the display name of the selected item, or empty if none.
func (m Model[T]) SelectedName() string {
	if selected := m.Selected(); selected != nil {
		return (*selected).DisplayName()
	}
	return ""
}

// SelectedID returns the ID of the selected item, or empty if none.
func (m Model[T]) SelectedID() string {
	if selected := m.Selected(); selected != nil {
		return (*selected).ID()
	}
	return ""
}
