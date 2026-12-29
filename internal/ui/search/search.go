package search

import (
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"

	"github.com/llehouerou/waves/internal/keymap"
	"github.com/llehouerou/waves/internal/ui"
	"github.com/llehouerou/waves/internal/ui/popup"
)

// Func is a function that searches for items matching a query.
// Used for FTS-backed search where filtering happens externally.
type Func func(query string) ([]Item, error)

// Model is a generic trigram search popup.
type Model struct {
	items      []Item
	matcher    *TrigramMatcher
	searchFunc Func // external search function (for FTS)
	matches    []Match
	query      string
	cursor     int
	offset     int
	loading    bool
	width      int
	height     int
}

// New creates a new search model.
func New() Model {
	return Model{}
}

// SetItems updates the items to search.
func (m *Model) SetItems(items []Item) {
	m.items = items
	m.matcher = NewTrigramMatcher(items)
	m.searchFunc = nil
	m.updateMatches()
}

// SetSearchFunc sets a search function for external filtering (e.g., FTS).
// The search function is called on each query change to get filtered items.
func (m *Model) SetSearchFunc(fn Func) {
	m.searchFunc = fn
	m.matcher = nil
	m.updateMatches()
}

// SetLoading sets the loading indicator.
func (m *Model) SetLoading(loading bool) {
	m.loading = loading
}

// Reset clears the search state.
func (m *Model) Reset() {
	m.query = ""
	m.cursor = 0
	m.offset = 0
	m.items = nil
	m.matcher = nil
	m.searchFunc = nil
	m.matches = nil
	m.loading = false
}

func (m *Model) updateMatches() {
	switch {
	case m.searchFunc != nil:
		// FTS-backed search: call external search function
		items, err := m.searchFunc(m.query)
		if err != nil {
			m.items = nil
			m.matches = nil
			return
		}
		m.items = items
		// Create 1:1 match mapping (items are already filtered/ranked by FTS)
		m.matches = make([]Match, len(items))
		for i := range items {
			m.matches[i] = Match{Index: i}
		}
	case m.matcher != nil:
		// Trigram-backed search: use in-memory matcher
		m.matches = m.matcher.Search(m.query)
	default:
		m.matches = nil
		return
	}

	// Reset cursor if out of bounds
	if m.cursor >= len(m.matches) {
		m.cursor = max(0, len(m.matches)-1)
	}
	m.adjustOffset()
}

func (m *Model) adjustOffset() {
	visible := m.visibleHeight()
	if visible <= 0 {
		return
	}

	if m.cursor < m.offset {
		m.offset = m.cursor
	}
	if m.cursor >= m.offset+visible {
		m.offset = m.cursor - visible + 1
	}
}

// Init implements tea.Model.
func (m Model) Init() tea.Cmd {
	return nil
}

// Update implements tea.Model.
func (m Model) Update(msg tea.Msg) (Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height

	case tea.KeyPressMsg:
		switch keymap.Canonical(msg) {
		case "esc":
			return m, func() tea.Msg {
				return ActionMsg(Result{Canceled: true})
			}

		case "enter":
			var selected Item
			if len(m.matches) > 0 && m.cursor < len(m.matches) {
				selected = m.items[m.matches[m.cursor].Index]
			}
			return m, func() tea.Msg {
				return ActionMsg(Result{Item: selected})
			}

		case "up", "ctrl+p":
			m.walk(-1)

		case "down", "ctrl+n":
			m.walk(1)

		case "backspace":
			if m.query != "" {
				_, size := utf8.DecodeLastRuneInString(m.query)
				m.query = m.query[:len(m.query)-size]
				m.cursor = 0
				m.offset = 0
				m.updateMatches()
			}

		default:
			m.typeText(msg.Text)
		}

	case tea.MouseMsg:
		// The wheel walks the matches one at a time, as up and down do.
		if rows := popup.WheelStep(msg); rows != popup.WheelNone {
			m.walk(rows)
		}

	case tea.PasteMsg:
		m.typeText(msg.Content)
	}

	return m, nil
}

// walk moves the cursor by rows through the matches, stopping at the ends of
// the list, and the window of the list with it.
func (m *Model) walk(rows int) {
	next := min(max(m.cursor+rows, 0), max(len(m.matches)-1, 0))
	if next == m.cursor {
		return
	}
	m.cursor = next
	m.adjustOffset()
}

// typeText adds what a key press or a paste types to the query.
func (m *Model) typeText(s string) {
	if s = ui.Printable(s); s == "" {
		return
	}
	m.query += s
	m.cursor = 0
	m.offset = 0
	m.updateMatches()
}
