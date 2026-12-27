// internal/app/layout_keys_test.go
package app

import (
	"testing"

	"github.com/llehouerou/waves/internal/app/popupctl"
)

// The bindings in internal/keymap are written as the keys of the US layout. A
// terminal sends the character of the user's layout, so the key bound to "p"
// arrives as "з" on a Russian keyboard and matches nothing. These tests press
// the same physical keys of both layouts and ask for the action each binding
// names: US "p" is RU "з", US "f" is RU "а", US "y" is RU "н".

// The US layout: every key below is pressed as it is written in the bindings.
func TestKeys_USLayout(t *testing.T) {
	t.Run("p hides the queue panel", func(t *testing.T) {
		m := newIntegrationTestModel(t)
		m.Layout.ShowQueue()

		m, _ = updateModel(t, m, keyMsg("p"))

		if m.Layout.IsQueueVisible() {
			t.Error("the queue panel is still shown")
		}
	})

	t.Run("f p opens the library sources", func(t *testing.T) {
		m := newIntegrationTestModel(t)

		m, _ = updateModel(t, m, keyMsg("f"))
		m, _ = updateModel(t, m, keyMsg("p"))

		if !m.Popups.IsVisible(popupctl.LibrarySources) {
			t.Error("the library sources popup is not open")
		}
	})

	t.Run("f y with no track playing says so", func(t *testing.T) {
		m := newIntegrationTestModel(t)

		m, _ = updateModel(t, m, keyMsg("f"))
		m, _ = updateModel(t, m, keyMsg("y"))

		if m.Popups.ErrorMsg() == "" {
			t.Error("no error about the missing track")
		}
	})
}

// The Russian layout: the same physical keys, typed as ЙЦУКЕН puts them.
func TestKeys_RussianLayout(t *testing.T) {
	t.Run("з hides the queue panel", func(t *testing.T) {
		m := newIntegrationTestModel(t)
		m.Layout.ShowQueue()

		m, _ = updateModel(t, m, keyMsg("з"))

		if m.Layout.IsQueueVisible() {
			t.Error("the queue panel is still shown")
		}
	})

	t.Run("а then з opens the library sources", func(t *testing.T) {
		m := newIntegrationTestModel(t)

		m, _ = updateModel(t, m, keyMsg("а"))
		m, _ = updateModel(t, m, keyMsg("з"))

		if !m.Popups.IsVisible(popupctl.LibrarySources) {
			t.Error("the library sources popup is not open")
		}
	})

	t.Run("а then н with no track playing says so", func(t *testing.T) {
		m := newIntegrationTestModel(t)

		m, _ = updateModel(t, m, keyMsg("а"))
		m, _ = updateModel(t, m, keyMsg("н"))

		if m.Popups.ErrorMsg() == "" {
			t.Error("no error about the missing track")
		}
	})
}
