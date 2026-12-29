package popup

import (
	"testing"

	tea "charm.land/bubbletea/v2"
)

// The wheel turns one row at a time; a click, a motion and a wheel with no
// direction turn nothing.
func TestWheelStep(t *testing.T) {
	for _, tc := range []struct {
		name string
		msg  tea.MouseMsg
		want int
	}{
		{"wheel down", tea.MouseWheelMsg{Button: tea.MouseWheelDown}, WheelDown},
		{"wheel up", tea.MouseWheelMsg{Button: tea.MouseWheelUp}, WheelUp},
		{"wheel with no direction", tea.MouseWheelMsg{}, WheelNone},
		{"left click", tea.MouseClickMsg{Button: tea.MouseLeft}, WheelNone},
		{"motion", tea.MouseMotionMsg{}, WheelNone},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := WheelStep(tc.msg); got != tc.want {
				t.Errorf("WheelStep of %s = %d, want %d", tc.name, got, tc.want)
			}
		})
	}
}
