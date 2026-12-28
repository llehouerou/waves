// internal/app/queue_requests.go
package app

import (
	"slices"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/llehouerou/waves/internal/core"
	"github.com/llehouerou/waves/internal/errmsg"
)

// readingDelay is how long a read lasts before the notification bar says so: a
// quick one does not make the layout jump.
const readingDelay = 300 * time.Millisecond

const readingMessage = "Reading folder…"

// queueRequest is a queue action not applied yet (see Queue request in
// GLOSSARY.md): the files of the Files view being read, or tracks in hand
// waiting behind them.
type queueRequest struct {
	id       int // names its read; 0 for tracks asked in hand
	action   QueueAction
	commands uint64 // Playback().CommandCount() when a read was asked
	read     bool   // tracks, index and err are known
	tracks   []core.Track
	index    int // the track a replace plays from
	err      error
}

// QueueReadMsg carries the tracks read for a queue request.
type QueueReadMsg struct {
	ID     int
	Tracks []core.Track
	Index  int
	Err    error
}

// readingDelayMsg says readingDelay passed since the read of a request began.
type readingDelayMsg struct{ id int }

// queueReadCmd reads the tracks at path: reading the tags of a folder takes
// seconds, so never in Update.
//
// shortcut: the read of a request dropped meanwhile runs to its end and its
// result is ignored; give it a context if dropped reads of huge folders ever
// slow down the ones that count.
func queueReadCmd(id int, action QueueAction, path string) tea.Cmd {
	return func() tea.Msg {
		msg := QueueReadMsg{ID: id}
		if action == QueueAdd {
			msg.Tracks, msg.Err = core.TracksUnder(path)
		} else {
			msg.Tracks, msg.Index, msg.Err = core.FolderTracks(path)
		}
		return msg
	}
}

// readSelectedFiles asks for the tracks at the path selected in the Files view
// to be queued, once read.
func (m *Model) readSelectedFiles(action QueueAction) tea.Cmd {
	selected := m.Navigation.FileNav().Selected()
	if selected == nil {
		return nil
	}
	if action == QueueReplace {
		// A newer replace cancels the one still being read. So there is never
		// more than one, and applying it cancels none behind it.
		m.queueRequests = slices.DeleteFunc(m.queueRequests, func(r queueRequest) bool {
			return r.action == QueueReplace
		})
	}
	m.lastQueueRequestID++
	id := m.lastQueueRequestID
	m.queueRequests = append(m.queueRequests, queueRequest{
		id: id, action: action, commands: m.Core.Playback().CommandCount(),
	})
	return tea.Batch(
		queueReadCmd(id, action, selected.ID()),
		tea.Tick(readingDelay, func(time.Time) tea.Msg { return readingDelayMsg{id: id} }),
	)
}

// queueTracks queues tracks in hand. A replace applies at once and drops what
// was asked before it; an add applies at once too, unless a read is pending:
// then it takes its turn. No track changes nothing.
func (m *Model) queueTracks(action QueueAction, tracks []core.Track, index int) {
	if len(tracks) == 0 {
		return
	}
	if action == QueueAdd && len(m.queueRequests) > 0 {
		m.queueRequests = append(m.queueRequests, queueRequest{action: action, read: true, tracks: tracks})
		return
	}
	if action == QueueReplace {
		m.queueRequests = nil
	}
	m.applyQueueTracks(action, tracks, index)
}

// applyQueueTracks adds tracks to the queue, or replaces it with them and plays
// from the one at index.
func (m *Model) applyQueueTracks(action QueueAction, tracks []core.Track, index int) {
	if action == QueueAdd {
		m.Core.Playback().AddTracks(tracks...)
		m.queueEdited()
		return
	}
	m.Core.Playback().ReplaceTracks(tracks...)
	track := m.Core.Playback().QueueMoveTo(index)
	m.queueEdited()
	if track != nil {
		if err := m.Core.Playback().Play(); err != nil {
			m.Popups.ShowOpError(errmsg.OpPlaybackStart, err)
		}
	}
}

// handleQueueRead keeps what a read found for its request, which
// settleQueueRequests applies in its turn. A request dropped meanwhile takes
// nothing.
func (m *Model) handleQueueRead(msg QueueReadMsg) {
	i := slices.IndexFunc(m.queueRequests, func(r queueRequest) bool { return r.id == msg.ID })
	if i < 0 {
		return
	}
	r := &m.queueRequests[i]
	r.read, r.tracks, r.index, r.err = true, msg.Tracks, msg.Index, msg.Err
}

// handleReadingDelay says a folder is being read, once, when a read has lasted
// readingDelay.
func (m *Model) handleReadingDelay(msg readingDelayMsg) {
	reading := slices.ContainsFunc(m.queueRequests, func(r queueRequest) bool {
		return r.id == msg.id && !r.read
	})
	if reading && m.readingNotification == 0 {
		m.readingNotification = m.addNotification(readingMessage)
	}
}

// dropCancelledReplace drops a pending replace a playback command came after.
func (m *Model) dropCancelledReplace() {
	if len(m.queueRequests) == 0 {
		return
	}
	commands := m.Core.Playback().CommandCount()
	m.queueRequests = slices.DeleteFunc(m.queueRequests, func(r queueRequest) bool {
		return r.action == QueueReplace && r.commands != commands
	})
}

// cancelNewestQueueRequest drops the newest pending request, and reports
// whether there was one.
func (m *Model) cancelNewestQueueRequest() bool {
	m.dropCancelledReplace()
	if len(m.queueRequests) == 0 {
		return false
	}
	m.queueRequests = m.queueRequests[:len(m.queueRequests)-1]
	return true
}

// settleQueueRequests drops a cancelled replace, applies the requests that can
// be, in the order asked, and takes the reading message away once none is left.
func (m *Model) settleQueueRequests() {
	m.dropCancelledReplace()

	// A replace with tracks waits for nothing asked before it: it replaces
	// that. Not before it has them: one that fails, reads nothing or is
	// cancelled drops no add.
	if i := slices.IndexFunc(m.queueRequests, func(r queueRequest) bool {
		return r.action == QueueReplace && len(r.tracks) > 0
	}); i > 0 {
		m.queueRequests = m.queueRequests[i:]
	}

	for len(m.queueRequests) > 0 && m.queueRequests[0].read {
		r := m.queueRequests[0]
		m.queueRequests = m.queueRequests[1:]
		switch {
		case r.err != nil:
			m.Popups.ShowOpError(errmsg.OpQueueAdd, r.err)
		case len(r.tracks) == 0:
		case r.action == QueueAdd:
			// A late add: the queue panel's cursor stays where the user browses.
			m.Core.Playback().AddTracks(r.tracks...)
			m.Layout.QueuePanel().QueueChanged()
		default:
			m.applyQueueTracks(r.action, r.tracks, r.index)
		}
	}

	if len(m.queueRequests) == 0 && m.readingNotification != 0 {
		m.removeNotification(m.readingNotification)
		m.readingNotification = 0
	}
}
