package navigator

import (
	tea "charm.land/bubbletea/v2"

	"github.com/llehouerou/waves/internal/keymap"
	"github.com/llehouerou/waves/internal/ui"
	"github.com/llehouerou/waves/internal/ui/cursor"
	"github.com/llehouerou/waves/internal/ui/request"
)

type Model[T Node] struct {
	source       Source[T]
	current      T
	currentItems []T
	previewItems []T
	previewLines []string // Custom preview lines (from PreviewProvider)
	parentItems  []T      // Items in the parent directory (for left column)
	parentCursor int      // Index of current in parent's children
	cursor       cursor.Cursor
	width        int
	height       int
	focused      bool
	favorites    map[int64]bool // Track IDs that are favorited

	// The reads of a SlowSource that outlived listGrace (see loading.go).
	moving     request.Pending // the move waited for
	opening    string          // the name of what the move opens
	refreshing bool            // the last move asked is a Refresh
	previewing request.Pending // the preview waited for
	reads      []tea.Cmd       // the commands not handed out by Reads yet
}

func New[T Node](source Source[T]) (Model[T], error) {
	m := Model[T]{
		source: source,
		cursor: cursor.New(ui.ScrollMargin),
	}

	// Not through move: a root that cannot be listed fails the start, which
	// waits for it on the loading screen, not in Update.
	if _, err := m.land(listDest(source, source.Root(), nil)); err != nil {
		return Model[T]{}, err
	}

	return m, nil
}

// SetFocused sets whether the navigator is focused.
func (m *Model[T]) SetFocused(focused bool) {
	m.focused = focused
}

// IsFocused returns whether the navigator is focused.
func (m Model[T]) IsFocused() bool {
	return m.focused
}

// SetFavorites sets the map of favorite track IDs for display.
func (m *Model[T]) SetFavorites(favorites map[int64]bool) {
	m.favorites = favorites
}

// IsFavorite returns true if the given track ID is in the favorites map.
func (m Model[T]) IsFavorite(trackID int64) bool {
	if m.favorites == nil {
		return false
	}
	return m.favorites[trackID]
}

// NavigateTo navigates to the given node ID (for files, navigates to parent and selects).
// It returns false for an ID that names no node, and the error of a lookup
// that failed or of a listing of the container to go to that failed: the
// navigator does not move then. A SlowSource that has not answered yet returns
// true: the navigator moves when it does, or says then what failed.
func (m *Model[T]) NavigateTo(id string) (bool, error) {
	source := m.source
	return m.goTo(id, func() listing[T] {
		node, ok, err := source.NodeFromID(id)
		if err != nil || !ok {
			return listing[T]{err: err}
		}
		if node.IsContainer() {
			return listDest(source, node, nil)
		}

		// Navigate to parent directory and select the file
		parent := source.Parent(node)
		if parent == nil {
			return listing[T]{}
		}
		l := listDest(source, *parent, nil)
		name := node.DisplayName()
		l.on = func(n T) bool { return n.DisplayName() == name }
		return l
	})
}

// FocusByID navigates to the parent of the node and focuses on it. It
// returns false for an ID that names no node, and the error of a lookup that
// failed or of a listing of the parent that failed: the navigator does not
// move then. A SlowSource that has not answered yet returns true, as for
// NavigateTo.
func (m *Model[T]) FocusByID(id string) (bool, error) {
	source := m.source
	return m.goTo(id, func() listing[T] {
		node, ok, err := source.NodeFromID(id)
		if err != nil || !ok {
			return listing[T]{err: err}
		}
		parent := source.Parent(node)
		if parent == nil {
			return listing[T]{}
		}
		l := listDest(source, *parent, nil)
		l.on = func(n T) bool { return n.ID() == id }
		return l
	})
}

// goTo moves to what fn looks up under id. It reports whether the navigator
// has moved or waits to.
func (m *Model[T]) goTo(id string, fn func() listing[T]) (bool, error) {
	name := ""
	if slow, ok := m.source.(SlowSource[T]); ok {
		name = slow.NameOf(id)
	}
	moved, err := m.move(name, false, fn)
	return moved || m.moving.Waiting(), err
}

// CurrentPath returns the display path of the current folder.
func (m Model[T]) CurrentPath() string {
	return m.source.DisplayPath(m.current)
}

// Current returns the current container node.
func (m Model[T]) Current() T {
	return m.current
}

// CurrentItems returns the items in the current directory.
func (m Model[T]) CurrentItems() []T {
	return m.currentItems
}

func (m Model[T]) navigationChangedCmd() tea.Cmd {
	currentPath := m.CurrentPath()
	selectedName := m.SelectedName()
	return func() tea.Msg {
		return ActionMsg(NavigationChanged{
			CurrentPath:  currentPath,
			SelectedName: selectedName,
		})
	}
}

func (m Model[T]) Init() tea.Cmd {
	return nil
}

func (m Model[T]) Update(msg tea.Msg) (Model[T], tea.Cmd) {
	var navChanged bool
	var err error

	switch msg := msg.(type) {
	case ReadMsg[T]:
		switch {
		case m.moving.Take(msg.request):
			navChanged, err = m.land(msg.listing)
			if m.refreshing {
				err = nil // not told, as for a Refresh that answers at once
			}
		case m.previewing.Take(msg.request) && msg.listing.err == nil:
			m.previewItems = msg.listing.items
		}

	case tea.WindowSizeMsg:
		firstSize := m.height == 0
		m.width = msg.Width
		m.height = msg.Height
		if firstSize {
			// Center cursor on first size (startup with restored selection)
			m.cursor.Center(len(m.currentItems), m.listHeight())
		}

	case tea.MouseMsg:
		navChanged, err = m.handleMouse(msg)

	case tea.KeyPressMsg:
		navChanged, err = m.handleKey(keymap.Canonical(msg))
	}

	if err != nil {
		return m, func() tea.Msg { return ActionMsg(NavigationFailed{Err: err}) }
	}
	if navChanged {
		return m, m.navigationChangedCmd()
	}
	return m, nil
}

// handleMouse handles mouse input for navigation. It returns true if the
// navigation state changed, and the error of a move it refused.
func (m *Model[T]) handleMouse(msg tea.MouseMsg) (bool, error) {
	mouse := msg.Mouse()

	// Handle wheel scroll
	if mouse.Button == tea.MouseWheelUp {
		if m.cursor.Pos() > 0 {
			m.cursor.Move(-1, len(m.currentItems), m.listHeight())
			m.cursorMoved()
			return true, nil
		}
		return false, nil
	}

	if mouse.Button == tea.MouseWheelDown {
		if m.cursor.Pos() < len(m.currentItems)-1 {
			m.cursor.Move(1, len(m.currentItems), m.listHeight())
			m.cursorMoved()
			return true, nil
		}
		return false, nil
	}

	// Handle clicks (only on press)
	if _, press := msg.(tea.MouseClickMsg); !press {
		return false, nil
	}

	if mouse.Button == tea.MouseMiddle {
		// Middle click: navigate into container (tracks handled by app)
		return m.enterSelected()
	}

	if mouse.Button == tea.MouseRight {
		// Right click: navigate to parent
		return m.goToParent()
	}

	return false, nil
}

// handleKey handles keyboard input for navigation. It returns true if the
// navigation state changed, and the error of a move it refused.
func (m *Model[T]) handleKey(key string) (bool, error) {
	// Handle common list navigation keys via cursor
	oldPos := m.cursor.Pos()
	if m.cursor.HandleKey(key, len(m.currentItems), m.listHeight()) {
		if m.cursor.Pos() != oldPos {
			m.cursorMoved()
			return true, nil
		}
		return false, nil
	}

	// Handle container navigation
	switch key {
	case "left", "h":
		return m.goToParent()
	case "right", "l", "enter":
		return m.enterSelected()
	}

	return false, nil
}

// enterSelected moves into the container under the cursor. It returns true
// if it moved, and the error of a listing that failed: it stays then.
func (m *Model[T]) enterSelected() (bool, error) {
	if len(m.currentItems) == 0 {
		return false, nil
	}
	selected := m.currentItems[m.cursor.Pos()]
	if !selected.IsContainer() {
		return false, nil
	}
	source := m.source
	// A slow folder is not listed twice: the parent of the one entered is the
	// folder shown, unless a refresh waited for says what is shown may be gone.
	var parent []T
	_, slow := source.(SlowSource[T])
	stale := m.refreshing && m.moving.Waiting()
	if slow && !stale {
		parent = m.currentItems
	}
	return m.move(selected.DisplayName(), false, func() listing[T] { return listDest(source, selected, parent) })
}

// goToParent moves to the parent of the current container, its cursor on the
// container it comes from. It returns true if it moved, and the error of a
// listing that failed: it stays then.
func (m *Model[T]) goToParent() (bool, error) {
	parent := m.source.Parent(m.current)
	if parent == nil {
		return false, nil
	}
	source, dest, prevID := m.source, *parent, m.current.ID()
	return m.move(dest.DisplayName(), false, func() listing[T] {
		l := listDest(source, dest, nil)
		l.on = func(n T) bool { return n.ID() == prevID }
		return l
	})
}

// listHeight returns the available height for the list, 0 when the panel has
// no room for one.
func (m Model[T]) listHeight() int {
	return max(m.height-ui.PanelOverhead, 0)
}
