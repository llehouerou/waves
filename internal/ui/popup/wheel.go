package popup

import tea "charm.land/bubbletea/v2"

// Wheel steps: how far the wheel of a mouse message turns what a popup shows.
const (
	WheelNone = 0
	WheelUp   = -1
	WheelDown = 1
)

// WheelStep is how far the wheel of msg turns: one row down for the wheel
// down, one row up for the wheel up. A click, a motion and any other mouse
// message turn nothing.
func WheelStep(msg tea.MouseMsg) int {
	if _, ok := msg.(tea.MouseWheelMsg); !ok {
		return WheelNone
	}
	switch msg.Mouse().Button { //nolint:exhaustive // only the vertical wheel turns
	case tea.MouseWheelDown:
		return WheelDown
	case tea.MouseWheelUp:
		return WheelUp
	}
	return WheelNone
}
