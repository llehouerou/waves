// internal/app/update.go
package app

import (
	"fmt"
	"image"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/llehouerou/waves/internal/app/handler"
	"github.com/llehouerou/waves/internal/app/navctl"
	"github.com/llehouerou/waves/internal/app/popupctl"
	"github.com/llehouerou/waves/internal/core"
	"github.com/llehouerou/waves/internal/errmsg"
	"github.com/llehouerou/waves/internal/keymap"
	"github.com/llehouerou/waves/internal/navigator"
	"github.com/llehouerou/waves/internal/ui/action"
	"github.com/llehouerou/waves/internal/ui/download"
	exportui "github.com/llehouerou/waves/internal/ui/export"
	"github.com/llehouerou/waves/internal/ui/headerbar"
	"github.com/llehouerou/waves/internal/ui/importpopup"
	"github.com/llehouerou/waves/internal/ui/lastfmauth"
	lyricsui "github.com/llehouerou/waves/internal/ui/lyrics"
	"github.com/llehouerou/waves/internal/ui/mbworkflow"
	"github.com/llehouerou/waves/internal/ui/retag"
	"github.com/llehouerou/waves/internal/ui/similarartists"
)

// Update handles messages and returns updated model and commands.
//
// It also re-renders the panels block (see renderPanels) once per message,
// except for the playback tick which only moves the player bar (issue #54).
//
// Once the quit key or a failed initialization set closing, it takes the
// screen as it is then, and handles nothing more: the core is closing,
// nothing may reach it, and the screen stays until the program ends.
func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if m.closing {
		return m, nil
	}
	next, cmd := m.update(msg)
	nm, ok := next.(Model)
	if !ok {
		return next, cmd
	}
	// After every message: any may have cancelled a pending replace, or brought
	// the tracks others waited for. Not once closing: nothing may reach the core.
	settled := false
	if !nm.closing {
		pending := len(nm.queueRequests)
		nm.settleQueueRequests()
		settled = len(nm.queueRequests) != pending
		// Any message may have asked the Files view for a folder that is slow
		// to answer.
		cmd = tea.Batch(cmd, nm.Navigation.FileNav().Reads())
	}
	// A tick moves the player bar only, unless it found a request to settle.
	if _, tick := msg.(TickMsg); (!tick || settled) && nm.loadingState == loadingDone {
		nm.panels = nm.renderPanels()
	}
	if nm.closing {
		nm.closingView = nm.closingScreen()
	}
	return nm, cmd
}

func (m Model) update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	// Standard tea messages first
	case tea.KeyPressMsg:
		if m.loadingState != loadingDone {
			return m.handleStartupKey(msg)
		}
		return m.handleKeyMsg(msg)
	case tea.PasteMsg:
		if m.loadingState != loadingDone {
			return m, nil
		}
		return m.handlePaste(msg)
	case tea.MouseMsg:
		if m.loadingState != loadingDone {
			return m, nil // the normal UI is not on screen
		}
		return m.handleMouseMsg(msg)
	case tea.WindowSizeMsg:
		return m.handleWindowSize(msg)
	case tea.ImageSupportMsg:
		return m.handleImageSupport(msg)

	// Category-based routing for local messages
	case LoadingMessage:
		return m.handleLoadingMsg(msg)
	case PlaybackMessage:
		return m.handlePlaybackMsg(msg)
	case NavigationMessage:
		return m.handleNavigationMsg(msg)
	case InputMessage:
		return m.handleInputMsg(msg)
	case LibraryScanMessage:
		return m.handleLibraryScanMsg(msg)
	case DownloadMessage:
		return m.handleDownloadMsgCategory(msg)

	// UI component actions (wrapped in action.Msg)
	case action.Msg:
		return m.handleUIAction(msg)

	// Pass-through messages for download popup internal workflows
	case download.SlskdDownloadQueuedMsg:
		return m.handleDownloadQueued(msg)
	case download.ReleasesLoadedMsg:
		return m.handleDownloadMsg(msg)

	// Pass-through messages for import popup internal workflows
	case importpopup.PreparedMsg:
		return m.handleImportMsg(msg)

	// Pass-through messages for retag popup internal workflows
	case retag.TagsReadMsg:
		return m.handleRetagMsg(msg)

	// The retag the core runs
	case ServiceRetagMsg:
		cmd := m.handleRetagEvent(msg.Event)
		return m, tea.Batch(cmd, m.WatchServiceEvents())

	// Workflow messages - route to active popup (download or retag)
	case mbworkflow.ArtistSearchResultMsg,
		mbworkflow.SearchResultMsg,
		mbworkflow.ReleasesResultMsg,
		mbworkflow.ReleaseDetailsResultMsg,
		mbworkflow.CoverArtResultMsg:
		return m.handleWorkflowMsg(msg)

	// Pass-through messages for export popup internal workflows
	case exportui.VolumesLoadedMsg,
		exportui.TargetsLoadedMsg,
		exportui.TargetCreatedMsg,
		exportui.DirectoriesLoadedMsg:
		return m.handleExportPopupMsg(msg)

	// Pass-through messages for lyrics popup internal workflows
	case lyricsui.FetchedMsg:
		return m.handleLyricsMsg(msg)

	// Pass-through messages for similar artists popup internal workflows
	case similarartists.FetchResultMsg:
		return m.handleSimilarArtistsMsg(msg)

	// The exports the core runs
	case ServiceExportMsg:
		cmd := m.handleExportEvent(msg.Event)
		return m, tea.Batch(cmd, m.WatchServiceEvents())

	// Notification messages
	case NotificationClearMsg:
		m.removeNotification(msg.ID)
		return m, nil

	// A folder of the Files view slow to answer, whatever the view shown
	case navigator.ReadMsg[navigator.FileNode]:
		nav := m.Navigation.FileNav()
		var cmd tea.Cmd
		*nav, cmd = nav.Update(msg)
		return m, cmd

	// The files of the Files view, read for the queue
	case QueueReadMsg:
		m.handleQueueRead(msg)
		return m, nil
	case readingDelayMsg:
		m.handleReadingDelay(msg)
		return m, nil

	case StderrMsg:
		// Handle stderr output from C libraries
		if isAudioDisconnectError(msg.Line) {
			m.Popups.ShowError("Audio server disconnected. Restart app to restore playback.")
			_ = m.Core.Playback().Stop()
			m.ResizeComponents()
		} else if !isIgnorableStderr(msg.Line) {
			m.Popups.ShowError("Audio: " + msg.Line)
		}
		return m, WatchStderr()

	// Last.fm messages
	case LastfmLinkStartedMsg,
		LastfmLinkedMsg:
		return m.handleLastfmMsg(msg)

	case lastfmauth.ActionMsg:
		return m.handleLastfmMsg(msg)
	}

	return m, nil
}

func (m Model) handleMouseMsg(msg tea.MouseMsg) (tea.Model, tea.Cmd) {
	// Handle scroll on player bar for volume control (with debounce)
	if m.isMouseOnPlayerBar(msg) {
		switch msg.Mouse().Button { //nolint:exhaustive // only handling scroll
		case tea.MouseWheelUp, tea.MouseWheelDown:
			// Debounce: ignore scroll events within 100ms of the last one
			now := time.Now()
			if now.Sub(m.LastVolumeScrollTime) < 100*time.Millisecond {
				return m, nil
			}
			m.LastVolumeScrollTime = now

			if msg.Mouse().Button == tea.MouseWheelDown {
				m.Core.Playback().VolumeDown()
			} else {
				m.Core.Playback().VolumeUp()
			}
			return m, nil
		}
	}

	// A popup or the search covers the panels: what is under them takes nothing,
	// and a notch of the wheel is one arrow press in what covers them.
	if m.Popups.ActivePopup() != popupctl.None || m.Input.IsSearchActive() {
		arrow, ok := wheelArrow(msg)
		if !ok {
			return m, nil
		}
		if handled, cmd := m.Popups.HandleWheel(arrow); handled {
			return m, cmd
		}
		return m, m.Input.UpdateSearch(arrow)
	}

	// The panel under the pointer takes the event, in its own coordinates; a
	// click focuses it first, the wheel leaves the focus alone.
	mouse := msg.Mouse()
	target, origin, ok := m.panelAt(image.Pt(mouse.X, mouse.Y))
	if !ok {
		return m, nil
	}
	if _, click := msg.(tea.MouseClickMsg); click && m.Navigation.Focus() != target {
		m.SetFocus(target)
	}
	msg = relativeTo(msg, origin)

	if target == navctl.FocusQueue {
		panel, cmd := m.Layout.QueuePanel().Update(msg)
		m.Layout.SetQueuePanel(panel)
		return m, cmd
	}
	return m.handleNavigatorMouse(msg)
}

// wheelArrow returns the arrow press a notch of the vertical wheel stands for.
func wheelArrow(msg tea.MouseMsg) (tea.KeyPressMsg, bool) {
	if wheel, ok := msg.(tea.MouseWheelMsg); ok {
		switch wheel.Button { //nolint:exhaustive // the horizontal wheel stands for none
		case tea.MouseWheelUp:
			return tea.KeyPressMsg{Code: tea.KeyUp}, true
		case tea.MouseWheelDown:
			return tea.KeyPressMsg{Code: tea.KeyDown}, true
		}
	}
	return tea.KeyPressMsg{}, false
}

// panelAt returns the panel drawn at the screen cell p and its top-left cell,
// or false when no panel is there. The navigator is under the header bar; the
// queue is right of it, or below it in narrow mode.
func (m *Model) panelAt(p image.Point) (navctl.FocusTarget, image.Point, bool) {
	top := headerbar.Height
	nav := image.Rect(0, top, m.Layout.NavigatorWidth(), top+m.NavigatorHeight())
	if p.In(nav) {
		return navctl.FocusNavigator, nav.Min, true
	}
	if !m.Layout.IsQueueVisible() {
		return navctl.FocusNavigator, image.Point{}, false
	}
	queue := image.Rect(nav.Max.X, top, nav.Max.X+m.Layout.QueueWidth(), top+m.QueueHeight())
	if m.Layout.IsNarrowMode() {
		queue = image.Rect(0, nav.Max.Y, m.Layout.QueueWidth(), nav.Max.Y+m.QueueHeight())
	}
	return navctl.FocusQueue, queue.Min, p.In(queue)
}

// relativeTo returns msg with its cell counted from origin.
func relativeTo(msg tea.MouseMsg, origin image.Point) tea.MouseMsg {
	switch msg := msg.(type) {
	case tea.MouseClickMsg:
		msg.X, msg.Y = msg.X-origin.X, msg.Y-origin.Y
		return msg
	case tea.MouseReleaseMsg:
		msg.X, msg.Y = msg.X-origin.X, msg.Y-origin.Y
		return msg
	case tea.MouseWheelMsg:
		msg.X, msg.Y = msg.X-origin.X, msg.Y-origin.Y
		return msg
	case tea.MouseMotionMsg:
		msg.X, msg.Y = msg.X-origin.X, msg.Y-origin.Y
		return msg
	}
	return msg
}

// isMouseOnPlayerBar returns true if the mouse event is within the player bar area.
func (m Model) isMouseOnPlayerBar(msg tea.MouseMsg) bool {
	playerBarRow := m.PlayerBarRow()
	if playerBarRow == 0 {
		return false // Player is stopped, no player bar
	}
	// PlayerBarRow is 1-based, the mouse Y is 0-based
	playerBarStartY := playerBarRow - 1
	playerBarHeight := m.playerBarHeight()
	y := msg.Mouse().Y
	return y >= playerBarStartY && y < playerBarStartY+playerBarHeight
}

func (m Model) handleNavigatorMouse(msg tea.MouseMsg) (tea.Model, tea.Cmd) {
	if m.Navigation.ViewMode() == navctl.ViewDownloads {
		var cmd tea.Cmd
		m.DownloadsView, cmd = m.DownloadsView.Update(msg)
		return m, cmd
	}

	// Album view handles its own mouse events (including middle click)
	if m.Navigation.IsAlbumViewActive() {
		return m.routeMouseToNavigator(msg)
	}

	// Handle middle click for Miller columns: navigate into container OR play track
	if click, ok := msg.(tea.MouseClickMsg); ok && click.Button == tea.MouseMiddle {
		return m.handleNavigatorMiddleClick(msg)
	}

	// Route other mouse events to navigator
	return m.routeMouseToNavigator(msg)
}

func (m Model) handleNavigatorMiddleClick(_ tea.MouseMsg) (tea.Model, tea.Cmd) {
	// Middle click: replace queue and play
	// Container selected: replace queue with contents, play first track
	// Track selected: replace queue with parent container, play selected track
	if m.isSelectedItemContainer() {
		if cmd := m.HandleQueueAction(QueueReplace); cmd != nil {
			return m, cmd
		}
	} else {
		if cmd := m.HandleContainerAndPlay(); cmd != nil {
			return m, cmd
		}
	}
	return m, nil
}

func (m Model) isSelectedItemContainer() bool {
	if node := m.selectedNode(); node != nil {
		return node.IsContainer()
	}
	return false
}

func (m Model) routeMouseToNavigator(msg tea.MouseMsg) (tea.Model, tea.Cmd) {
	cmd := m.Navigation.UpdateActiveNavigator(msg)
	return m, cmd
}

func (m Model) handleWindowSize(msg tea.WindowSizeMsg) (tea.Model, tea.Cmd) {
	m.Layout.SetSize(msg.Width, msg.Height)
	m.Input.SetSize(msg)
	m.ResizeComponents()
	m.Layout.QueuePanel().SyncCursor()
	return m, nil
}

// handleStartupKey handles a key while the normal UI is not on screen (the
// blank screen, then the loading screen): a quit key quits, whatever is open
// underneath; any other key is dropped. The components it would reach may not
// be built yet, and the user cannot see what it would do (issue #276).
func (m Model) handleStartupKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	if r := m.handleQuitKeys(keymap.Canonical(msg)); r.Handled {
		return m, r.Cmd
	}
	return m, nil
}

func (m Model) handleKeyMsg(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	// Handle popups first - they intercept all keys when active
	if handled, cmd := m.Popups.HandleKey(msg); handled {
		return m, cmd
	}

	// Handle search mode (regular search or add-to-playlist)
	if m.Input.IsSearchActive() {
		cmd := m.Input.UpdateSearch(msg)
		return m, cmd
	}

	key := keymap.Canonical(msg)

	// Secret demo mode: Ctrl+Alt+D forces library view with album mode,
	// loaded and on the album selected in the library, as V opens it
	if key == "ctrl+alt+d" {
		m.openAlbumView(m.getCurrentLibraryAlbum())
		return m, nil
	}

	// Handle key sequences starting with 'f'
	if m.Input.IsKeySequence("f") {
		return m.handleFSequence(key)
	}

	// Handle key sequences starting with 'o'
	if m.Input.IsKeySequence("o") {
		return m.handleOSequence(key)
	}

	// Handle queue panel input when focused
	if m.Navigation.IsQueueFocused() && m.Layout.IsQueueVisible() {
		panel, cmd := m.Layout.QueuePanel().Update(msg)
		m.Layout.SetQueuePanel(panel)
		if cmd != nil {
			return m, cmd
		}
	}

	return m.handleGlobalKeys(key, msg)
}

// handlePaste hands a paste to what has a text field: the active popup, then
// the search. Elsewhere a paste types nothing.
func (m Model) handlePaste(msg tea.PasteMsg) (tea.Model, tea.Cmd) {
	if handled, cmd := m.Popups.HandlePaste(msg); handled {
		return m, cmd
	}
	if m.Input.IsSearchActive() {
		return m, m.Input.UpdateSearch(msg)
	}
	return m, nil
}

func (m Model) handleGlobalKeys(key string, msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	handled, cmd := handler.Chain(
		func() handler.Result { return m.handleQuitKeys(key) },
		func() handler.Result { return m.handleViewKeys(key) },
		func() handler.Result { return m.handleFocusKeys(key) },
		func() handler.Result { return m.handleHelpKey(key) },
		func() handler.Result { return m.handleFPrefixKey(key) },
		func() handler.Result { return m.handleOPrefixKey(key) },
		func() handler.Result { return m.handleQueueHistoryKeys(key) },
		func() handler.Result { return m.handlePlaybackKeys(key) },
		func() handler.Result { return m.handleNavigatorActionKeys(key) },
		func() handler.Result { return m.handlePlaylistKeys(key) },
		func() handler.Result { return m.handleLibraryKeys(key) },
		func() handler.Result { return m.handleFileBrowserKeys(key) },
		func() handler.Result { return m.handleExportKey(key) },
	)
	if handled {
		return m, cmd
	}

	// Delegate unhandled keys to downloads view when it's active
	if m.Navigation.ViewMode() == navctl.ViewDownloads && m.Navigation.IsNavigatorFocused() {
		var cmd tea.Cmd
		m.DownloadsView, cmd = m.DownloadsView.Update(msg)
		return m, cmd
	}

	// Delegate unhandled keys to the active navigator
	if m.Navigation.IsNavigatorFocused() {
		cmd := m.Navigation.UpdateActiveNavigator(msg)
		return m, cmd
	}

	return m, nil
}

func (m Model) waitForScan() tea.Cmd {
	return waitForChannel(m.Input.ScanChan(), func(result navigator.ScanResult, ok bool) tea.Msg {
		if !ok {
			return ScanResultMsg{Done: true}
		}
		return ScanResultMsg(result)
	})
}

// handleDownloadMsg routes messages to the download popup model.
func (m Model) handleDownloadMsg(msg tea.Msg) (tea.Model, tea.Cmd) {
	dl := m.Popups.Download()
	if dl == nil {
		return m, nil
	}
	_, cmd := dl.Update(msg)
	return m, cmd
}

// handleDownloadQueued tells a refused queueing, whether the popup that
// asked for it is still open or not, and hands the outcome to the download
// popup: the one that waits for it takes it.
func (m Model) handleDownloadQueued(msg download.SlskdDownloadQueuedMsg) (tea.Model, tea.Cmd) {
	m.Popups.ShowOpErrorWith(errmsg.OpDownloadQueue, msg.Artist+" - "+msg.Album, msg.Err)
	return m.handleDownloadMsg(msg)
}

// handleImportMsg routes messages to the import popup model.
func (m Model) handleImportMsg(msg tea.Msg) (tea.Model, tea.Cmd) {
	imp := m.Popups.Import()
	if imp == nil {
		return m, nil
	}
	_, cmd := imp.Update(msg)
	return m, cmd
}

// handleImportEvent takes an event of the import the core runs. The popup,
// when it is still open on that import, shows it; the end of the import is
// also the model's: the import changed the library and the downloads, whether
// the user is still looking at it or closed the popup and went on.
func (m *Model) handleImportEvent(e core.Event) tea.Cmd {
	imp := m.Popups.Import()
	if imp != nil {
		imp.Update(e) // it knows its own import from another's
	}
	finished, ok := e.(core.ImportFinished)
	if !ok {
		return nil
	}
	watched := imp != nil && imp.DownloadID() == finished.DownloadID
	imported := finished.Err == nil && core.AllDone(finished.Files)
	switch {
	case imported && watched:
		// The user was waiting for it: show them the album.
		m.Popups.Hide(popupctl.Import)
		m.refreshLibraryNavigator(false)
		m.openAlbumView(finished.Artist, finished.Album)
	case watched:
		// The popup tells what failed; the tracks that made it are in the library.
		m.refreshLibraryViews()
	default:
		// The user went on: stay where they are, and tell a failure there.
		m.refreshLibraryViews()
		if !imported {
			m.Popups.ShowError(workFailure("Import", finished.Artist+" - "+finished.Album, finished.Files, finished.Err))
		}
	}
	// Finish import dropped the download.
	return loadDownloadsCmd(m.Core.Downloads())
}

// refreshLibraryViews reads the library again into the views that show it,
// keeping what is selected, whether they are on screen or not.
func (m *Model) refreshLibraryViews() {
	m.refreshLibraryNavigator(true)
	_ = m.Navigation.AlbumView().Refresh() //nolint:errcheck // the view keeps what it showed
}

// workFailure says what failed in an import or a retag of album whose popup
// is closed: work is "Import" or "Retag".
func workFailure(work, album string, files []core.FileProgress, err error) string {
	if err != nil {
		return fmt.Sprintf("%s of %s: library not updated: %v", work, album, err)
	}
	failed := 0
	for i := range files {
		if s := files[i].State; s != core.FileDone && s != core.FileAlreadyImported {
			failed++
		}
	}
	return fmt.Sprintf("%s of %s: %d of %d files failed", work, album, failed, len(files))
}

// handleRetagEvent takes an event of the retag the core runs. The popup,
// when it is still open on that album, shows it; the end of the retag is also
// the model's: the files say something else, whether the user is still
// looking at the retag or closed the popup and went on, and the library
// views and the playlists that hold its tracks name them again.
func (m *Model) handleRetagEvent(e core.Event) tea.Cmd {
	rt := m.Popups.Retag()
	var cmd tea.Cmd
	if rt != nil {
		_, cmd = rt.Update(e) // it knows its own retag from another's
	}
	finished, ok := e.(core.RetagFinished)
	if !ok {
		return cmd
	}

	was := m.placesOnAlbum(finished.AlbumArtist, finished.Album)
	m.refreshLibraryViews()
	m.followRetaggedAlbum(was, finished)
	m.refreshPlaylistNavigator()
	// The popup tells what failed; with none left, tell it here.
	watched := rt != nil && rt.Retags(finished.AlbumArtist, finished.Album)
	if !watched && (finished.Err != nil || !core.AllDone(finished.Files)) {
		m.Popups.ShowError(workFailure("Retag", finished.AlbumArtist+" - "+finished.Album, finished.Files, finished.Err))
	}
	return cmd
}

// handleRetagMsg routes messages to the retag popup model.
func (m Model) handleRetagMsg(msg tea.Msg) (tea.Model, tea.Cmd) {
	rt := m.Popups.Retag()
	if rt == nil {
		return m, nil
	}
	_, cmd := rt.Update(msg)
	return m, cmd
}

// handleWorkflowMsg routes workflow messages to the active popup (download or retag).
func (m Model) handleWorkflowMsg(msg tea.Msg) (tea.Model, tea.Cmd) {
	// Try download popup first
	if dl := m.Popups.Download(); dl != nil {
		_, cmd := dl.Update(msg)
		return m, cmd
	}
	// Try retag popup
	if rt := m.Popups.Retag(); rt != nil {
		_, cmd := rt.Update(msg)
		return m, cmd
	}
	return m, nil
}

// handleExportPopupMsg routes messages to the export popup model.
func (m Model) handleExportPopupMsg(msg tea.Msg) (tea.Model, tea.Cmd) {
	exp := m.Popups.Export()
	if exp == nil {
		return m, nil
	}
	_, cmd := exp.Update(msg)
	return m, cmd
}

// handleLyricsMsg routes messages to the lyrics popup model.
func (m Model) handleLyricsMsg(msg tea.Msg) (tea.Model, tea.Cmd) {
	lyr := m.Popups.Lyrics()
	if lyr == nil {
		return m, nil
	}
	_, cmd := lyr.Update(msg)
	return m, cmd
}

// handleSimilarArtistsMsg routes messages to the similar artists popup.
func (m Model) handleSimilarArtistsMsg(msg tea.Msg) (tea.Model, tea.Cmd) {
	sa := m.Popups.SimilarArtists()
	if sa == nil {
		return m, nil
	}
	_, cmd := sa.Update(msg)
	return m, cmd
}

// isAudioDisconnectError checks if a stderr message indicates the audio server disconnected.
func isAudioDisconnectError(line string) bool {
	lower := strings.ToLower(line)
	// Specific error patterns that indicate actual audio failure
	// (not just ALSA informational messages printed on init)
	disconnectPatterns := []string{
		"broken pipe",
		"connection refused",
		"device or resource busy",
		"underrun occurred",
		"i/o error",
		"cannot recover",
	}
	for _, pattern := range disconnectPatterns {
		if strings.Contains(lower, pattern) {
			return true
		}
	}
	return false
}

// isIgnorableStderr checks if a stderr message is a harmless init warning that should be ignored.
func isIgnorableStderr(line string) bool {
	lower := strings.ToLower(line)
	// ALSA init warnings about missing plugins or config - not actual errors
	ignorePatterns := []string{
		"cannot be opened",           // plugin loading warnings
		"was not defined inside",     // plugin symbol warnings
		"unknown pcm",                // config warnings
		"cannot find card",           // missing card warnings
		"unable to open slave",       // slave device warnings
		"snd_pcm_open_conf",          // config open warnings
		"cannot open shared library", // library warnings
	}
	for _, pattern := range ignorePatterns {
		if strings.Contains(lower, pattern) {
			return true
		}
	}
	return false
}

// toDownloadPopup hands an event of the core to the download popup, when it
// is open: it knows which ones are its own.
func (m Model) toDownloadPopup(e core.Event) tea.Cmd {
	dl := m.Popups.Download()
	if dl == nil {
		return nil
	}
	_, cmd := dl.Update(e)
	return cmd
}

// handleDownloadMsgCategory handles download-related messages.
func (m Model) handleDownloadMsgCategory(msg DownloadMessage) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case ServiceDownloadsChangedMsg:
		m.DownloadsView.SetDownloads(msg.Downloads)
		return m, m.WatchServiceEvents()

	case ServiceSearchMsg:
		return m, tea.Batch(m.toDownloadPopup(msg.Event), m.WatchServiceEvents())

	case ServiceReleasesMsg:
		// With the list closed there is nothing to do: the core remembers
		// how the refresh ended, and the list asks it when it opens.
		return m, tea.Batch(m.toDownloadPopup(msg.Event), m.WatchServiceEvents())

	case ServiceImportMsg:
		cmd := m.handleImportEvent(msg.Event)
		return m, tea.Batch(cmd, m.WatchServiceEvents())

	case DownloadsChangedMsg:
		if msg.Downloads != nil {
			m.DownloadsView.SetDownloads(msg.Downloads)
		}
		m.Popups.ShowOpError(msg.Op, msg.Err)
		return m, nil
	}

	return m, nil
}
