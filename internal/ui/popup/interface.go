package popup

import tea "charm.land/bubbletea/v2"

// Popup defines the contract for modal popup components.
type Popup interface {
	// Init returns any initial command (e.g., focus text input).
	Init() tea.Cmd

	// Update handles messages and returns updated popup + command.
	Update(msg tea.Msg) (Popup, tea.Cmd)

	// View renders the popup content (without outer border/centering).
	View() string

	// SetSize sets the available dimensions for the popup content.
	SetSize(width, height int)
}

// Growing is a popup whose box may grow taller than the height it is sized
// to, while its view needs the rows: the manager tells it the tallest box it
// may be, the rows above the player bar. A popup told nothing does not grow.
type Growing interface {
	SetMaxHeight(height int)
}

// Wheeled is a popup that does not take a notch of the mouse wheel as a press
// of the up or down arrow: it is handed the arrow, and does its own with it.
type Wheeled interface {
	Wheel(arrow tea.KeyPressMsg) tea.Cmd
}
