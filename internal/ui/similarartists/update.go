package similarartists

import (
	tea "charm.land/bubbletea/v2"

	"github.com/llehouerou/waves/internal/keymap"
	"github.com/llehouerou/waves/internal/ui/popup"
)

// Update handles messages and returns updated model and commands.
func (m *Model) Update(msg tea.Msg) (popup.Popup, tea.Cmd) {
	switch msg := msg.(type) {
	case FetchResultMsg:
		return m.handleFetchResult(msg), nil
	case tea.MouseMsg:
		// The wheel walks the artists one at a time, as up and down do, and
		// wraps at the ends of the list.
		if rows := popup.WheelStep(msg); rows != popup.WheelNone && m.totalItems() > 0 {
			m.cursor = (m.cursor + rows + m.totalItems()) % m.totalItems()
		}
		return m, nil
	case tea.KeyPressMsg:
		return m.handleKey(msg)
	}
	return m, nil
}

func (m *Model) handleFetchResult(msg FetchResultMsg) *Model {
	if !m.fetch.Take(msg.Request) {
		return m
	}
	m.loading = false
	if msg.Err != nil {
		m.errorMsg = msg.Err.Error()
		return m
	}
	m.inLibrary = msg.InLibrary
	m.notInLibrary = msg.NotInLibrary
	m.cursor = 0
	return m
}

func (m *Model) handleKey(msg tea.KeyPressMsg) (*Model, tea.Cmd) {
	// Allow closing on error state
	if m.errorMsg != "" || m.loading {
		if keymap.Canonical(msg) == "esc" || keymap.Canonical(msg) == "q" {
			return m, func() tea.Msg { return ActionMsg(Close{}) }
		}
		return m, nil
	}

	switch keymap.Canonical(msg) {
	case "esc", "q":
		return m, func() tea.Msg { return ActionMsg(Close{}) }

	case "j", "down":
		if m.totalItems() > 0 {
			m.cursor = (m.cursor + 1) % m.totalItems()
		}
		return m, nil

	case "k", "up":
		if m.totalItems() > 0 {
			m.cursor = (m.cursor - 1 + m.totalItems()) % m.totalItems()
		}
		return m, nil

	case "enter":
		item := m.selectedItem()
		if item == nil {
			return m, nil
		}
		if item.InLibrary {
			return m, func() tea.Msg { return ActionMsg(GoToArtist{Name: item.Name}) }
		}
		return m, func() tea.Msg { return ActionMsg(OpenDownload{Name: item.Name}) }

	case "d":
		item := m.selectedItem()
		if item == nil {
			return m, nil
		}
		return m, func() tea.Msg { return ActionMsg(OpenDownload{Name: item.Name}) }
	}

	return m, nil
}
