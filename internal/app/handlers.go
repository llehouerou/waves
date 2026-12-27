// internal/app/handlers.go
package app

import (
	"io"

	tea "charm.land/bubbletea/v2"

	"github.com/llehouerou/waves/internal/app/handler"
	"github.com/llehouerou/waves/internal/keymap"
)

// closingMessage is what the screen says while the core closes.
const closingMessage = "Finishing the background work before quitting…"

// handleQuitKeys handles q and ctrl+c: the navigation state is saved as it is
// now, the screen says waves is finishing its background work, and Update
// keeps it as it is until the core has closed.
func (m *Model) handleQuitKeys(key string) handler.Result {
	if m.Keys.Resolve(key) != keymap.ActionQuit {
		return handler.NotHandled
	}
	m.saveNavigationAtQuit()
	m.addNotification(closingMessage)
	m.closing = true
	return handler.Handled(closeCoreCmd(m.Core))
}

// addNotification shows message in the notification bar and returns its ID.
func (m *Model) addNotification(message string) int64 {
	m.nextNotificationID++
	m.Notifications = append(m.Notifications, Notification{ID: m.nextNotificationID, Message: message})
	m.ResizeComponents()
	return m.nextNotificationID
}

// removeNotification takes the notification of that ID off the bar.
func (m *Model) removeNotification(id int64) {
	for i, n := range m.Notifications {
		if n.ID == id {
			m.Notifications = append(m.Notifications[:i], m.Notifications[i+1:]...)
			break
		}
	}
	m.ResizeComponents()
}

// notify shows message in the notification bar for NotificationDuration. Until
// the normal UI shows, it waits: the loading screen has no notification bar.
func (m *Model) notify(message string) tea.Cmd {
	if m.loadingState != loadingDone {
		m.pendingNotifications = append(m.pendingNotifications, message)
		return nil
	}
	return NotificationClearCmd(m.addNotification(message))
}

// closeCoreCmd closes the core, then ends the program. Close leaves the
// session bus, stops playback, waits for the background work, saves the
// queue and the volume a last time, and closes the database.
func closeCoreCmd(c io.Closer) tea.Cmd {
	return func() tea.Msg {
		// Run closes the core again once the program ended, gets the same
		// error and reports it.
		_ = c.Close() //nolint:errcheck // see above
		return tea.QuitMsg{}
	}
}
