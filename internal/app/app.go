// internal/app/app.go
package app

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"syscall"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/llehouerou/waves/internal/app/navctl"
	"github.com/llehouerou/waves/internal/app/popupctl"
	"github.com/llehouerou/waves/internal/config"
	"github.com/llehouerou/waves/internal/core"
	"github.com/llehouerou/waves/internal/keymap"
	"github.com/llehouerou/waves/internal/navigator"
	"github.com/llehouerou/waves/internal/ui/albumart"
	dlview "github.com/llehouerou/waves/internal/ui/downloads"
	"github.com/llehouerou/waves/internal/ui/jobbar"
	"github.com/llehouerou/waves/internal/ui/librarybrowser"
	"github.com/llehouerou/waves/internal/ui/librarynav"
	"github.com/llehouerou/waves/internal/ui/playlistnav"
	"github.com/llehouerou/waves/internal/ui/queuepanel"
	"github.com/llehouerou/waves/internal/ui/request"
)

// loadingPhase represents the current state of the loading screen.
type loadingPhase int

const (
	// loadingWaiting means init is running but loading screen not yet visible.
	loadingWaiting loadingPhase = iota
	// loadingShowing means loading screen is visible.
	loadingShowing
	// loadingDone means loading is complete, show normal UI.
	loadingDone
)

// Model is the root application model containing all state.
type Model struct {
	Navigation           *navctl.Manager
	DownloadsView        dlview.Model
	Popups               *popupctl.Manager
	Input                InputManager
	Layout               LayoutManager
	Core                 *core.Core // playback, queue, library, playlists, downloads, scrobbling, radio, MPRIS, desktop notifications
	Keys                 *keymap.Resolver
	LibraryScanJob       *jobbar.Job
	HasLibrarySources    bool                     // false only once a read of the sources listed none
	Slskd                config.SlskdConfig       // slskd configuration
	MusicBrainz          config.MusicBrainzConfig // MusicBrainz configuration
	LastSeekTime         time.Time
	LastVolumeScrollTime time.Time // Debounce for mouse wheel volume control
	// Tick lifecycle (issue #28): tickGen is the only currently-valid tick
	// generation; tickRunning is true while a chain is alive. Together they
	// guarantee at most one live 1s tick chain. Mutate only via tick.go.
	tickGen     int
	tickRunning bool
	// panels is the header + navigator + queue block, rendered by Update for
	// every message but the playback tick (issue #54). View only reads it.
	panels string

	// Linking a Last.fm account: the core links it, the user authorizes the
	// token in a browser meanwhile.
	lastfmAuthToken      string                 // the token awaiting authorization
	lastfmLinkStart      request.Pending        // the link start the Last.fm popup waits for
	lastfmLinkCompletion request.Pending        // the link completion the Last.fm popup waits for
	openBrowser          func(url string) error // nil: no browser is opened. Tests leave it so.

	// The exports the core runs, each as it was last reported, in the order
	// they were started: what the job bar shows of them.
	exports []core.ExportProgressed

	// Notifications (temporary messages with independent timeouts)
	Notifications      []Notification
	nextNotificationID int64
	// queueRequests are the queue actions not applied yet, in the order asked
	// (see queue_requests.go).
	queueRequests       []queueRequest
	lastQueueRequestID  int
	readingNotification int64 // the "Reading folder…" notification, 0 when not shown

	// pendingNotifications wait for the normal UI: the loading screen has no
	// message bar.
	pendingNotifications []string

	// closing is set by the quit key or a failed initialization: the core
	// finishes its background work and closes, off the Bubble Tea goroutine,
	// and the program ends then. Meanwhile Update handles nothing and View
	// shows closingView, the screen as it was then.
	closing     bool
	closingView string
	// startupErr is why the initialization failed: it ended the session the
	// way the quit key does, and Run returns it.
	startupErr error

	// Loading state
	loadingState    loadingPhase // Current loading phase
	loadingInitDone bool         // True when InitResult received
	loadingShowTime time.Time    // When loading screen became visible
	LoadingStatus   string
	LoadingFrame    int         // Animation frame counter
	initConfig      *initConfig // Stored config for deferred initialization

	// Album art rendering
	AlbumArt *albumart.Renderer
}

// initConfig holds configuration for deferred initialization.
type initConfig struct {
	cfg *config.Config
}

// Init implements tea.Model.
func (m Model) Init() tea.Cmd {
	if m.loadingState == loadingWaiting && m.initConfig != nil {
		return tea.Batch(
			m.startInitialization(),
			ShowLoadingAfterDelayCmd(), // Show loading screen after 400ms if init not done
			WatchStderr(),              // Watch for stderr output from C libraries
			m.requestImageSupport(),
		)
	}
	return tea.Batch(m.WatchServiceEvents(), WatchStderr())
}

// New creates a new application model with deferred initialization, on a
// core it starts. The actual loading happens asynchronously after the UI starts.
func New(cfg *config.Config) (Model, error) {
	// Initialize downloads view with config status
	downloadsView := dlview.New()
	downloadsView.SetConfigured(cfg.HasSlskdConfig(), cfg.Slskd.CompletedPath)

	// Lyrics fetched from lrclib are kept in the user's cache; with nowhere
	// to keep them, they are fetched again each time.
	lyricsCache := ""
	if dir, err := os.UserCacheDir(); err == nil {
		lyricsCache = filepath.Join(dir, "waves", "lyrics")
	}

	database, err := core.DefaultDatabase()
	if err != nil {
		return Model{}, fmt.Errorf("find the database: %w", err)
	}

	// The core opens the database, restores the saved queue and volume, opens
	// the library, the playlists and the downloads, and runs on its own: it
	// also serves MPRIS and sends the desktop notifications.
	c, err := core.New(core.Options{
		Database:       database,
		Lastfm:         cfg.Lastfm,
		Radio:          cfg.GetRadioConfig(),
		LibrarySources: cfg.LibrarySources,
		Slskd:          cfg.Slskd,
		Rename:         cfg.Rename,
		LyricsCache:    lyricsCache,
		Notifications:  cfg.GetNotificationsConfig(),
		MPRIS:          true,
	})
	if err != nil {
		return Model{}, fmt.Errorf("open the database %s: %w", database, err)
	}

	return Model{
		Navigation:    navctl.New(),
		DownloadsView: downloadsView,
		Popups:        popupctl.New(),
		Input:         NewInputManager(),
		Layout:        NewLayoutManager(queuepanel.New(c.Playback())),
		Core:          c,
		Keys:          keymap.NewResolver(keymap.Bindings),
		Slskd:         cfg.Slskd,
		MusicBrainz:   cfg.MusicBrainz,
		openBrowser:   openInBrowser,
		loadingState:  loadingWaiting,
		LoadingStatus: "Loading navigators...",
		initConfig:    &initConfig{cfg: cfg},
		AlbumArt:      newAlbumArt(),
	}, nil
}

// newAlbumArt creates the album art renderer, except when the user disables
// art with WAVES_IMAGE_PROTOCOL=none.
func newAlbumArt() *albumart.Renderer {
	if albumart.Disabled() {
		return nil
	}
	return albumart.New()
}

// ProgramOptions are the options of the program that runs the model: the image
// protocol WAVES_IMAGE_PROTOCOL forces, if any.
func ProgramOptions() []tea.ProgramOption {
	return []tea.ProgramOption{tea.WithImageProtocol(albumart.Protocol())}
}

// startInitialization returns a command that performs async initialization.
func (m Model) startInitialization() tea.Cmd {
	cfg := m.initConfig.cfg
	c := m.Core

	return func() tea.Msg {
		result := InitResult{SavedView: navctl.ViewLibrary}

		// Load saved navigation state
		var savedFolder string
		var savedFileSelection string
		var savedLibrarySelection string
		var savedPlaylistsSelection string

		navState, err := c.ClientState().GetNavigation()
		if err == nil && navState != nil {
			savedFolder = navState.CurrentPath
			savedFileSelection = navState.SelectedName
			if navState.ViewMode != "" {
				result.SavedView = ViewMode(navState.ViewMode)
			}
			savedLibrarySelection = navState.LibrarySelectedID
			savedPlaylistsSelection = navState.PlaylistsSelectedID
			result.SavedLibrarySubMode = navState.LibrarySubMode
			result.SavedAlbumSelectedID = navState.AlbumSelectedID
			result.SavedAlbumGroupFields = navState.AlbumGroupFields
			result.SavedAlbumSortCriteria = navState.AlbumSortCriteria
			result.SavedBrowserState = navState.BrowserSelectedState
		} else if err == nil && navState == nil {
			// No saved navigation state - this is first launch
			result.IsFirstLaunch = true
		}

		// Initialize file navigator
		fileNav, err := newFileNav(savedFolder, savedFileSelection, cfg.DefaultFolder)
		if err != nil {
			result.Err = err
			return result
		}
		fileNav.SetFocused(true)
		result.FileNav = fileNav

		// Initialize library navigator
		libSource := librarynav.NewSource(c.Library())
		libNav, err := navigator.New(libSource)
		if err != nil {
			result.Err = err
			return result
		}

		// A saved selection that cannot be read fails no start: the
		// navigator opens as for a selection that is gone, and the error
		// popup tells it once the normal UI is up.
		if savedLibrarySelection != "" {
			if _, err := libNav.FocusByID(savedLibrarySelection); err != nil {
				result.SelectionErr = err
			}
		}
		libNav.SetFocused(true)
		result.LibNav = libNav

		// Initialize library browser
		browser := librarybrowser.New(c.Library())
		_ = browser.Refresh()
		result.LibraryBrowser = browser

		// Initialize playlists navigator
		plsSource := playlistnav.NewSource(c.Playlists())
		plsNav, err := navigator.New(plsSource)
		if err != nil {
			result.Err = err
			return result
		}

		if savedPlaylistsSelection != "" {
			if _, err := plsNav.FocusByID(savedPlaylistsSelection); err != nil {
				result.SelectionErr = errors.Join(result.SelectionErr, err)
			}
		}
		plsNav.SetFocused(true)
		result.PlsNav = plsNav

		return result
	}
}

// newFileNav builds the file navigator in savedFolder, on savedSelection,
// when that folder can be listed. Otherwise, a removed or unreadable saved
// folder or a path that is not a folder alike, it starts in defaultFolder,
// else in the current directory, on their first entry; their errors, one
// that is not a folder included, fail the startup.
func newFileNav(savedFolder, savedSelection, defaultFolder string) (navigator.Model[navigator.FileNode], error) {
	if savedFolder != "" {
		if nav, err := openFileNav(savedFolder); err == nil {
			if savedSelection != "" {
				nav.FocusByName(savedSelection)
			}
			return nav, nil
		}
	}
	startPath := defaultFolder
	if startPath == "" {
		var err error
		startPath, err = os.Getwd()
		if err != nil {
			return navigator.Model[navigator.FileNode]{}, err
		}
	}
	return openFileNav(startPath)
}

// openFileNav builds a file navigator in folder, which it lists. A path
// that is not a folder once links are followed, a file say, fails as a
// missing folder does, with ENOTDIR.
func openFileNav(folder string) (navigator.Model[navigator.FileNode], error) {
	source, err := navigator.NewFileSource(folder)
	if err != nil {
		return navigator.Model[navigator.FileNode]{}, err
	}
	nav, err := navigator.New(source)
	if err != nil {
		return navigator.Model[navigator.FileNode]{}, err
	}
	if !nav.Current().IsContainer() {
		return navigator.Model[navigator.FileNode]{}, &fs.PathError{Op: "open", Path: nav.CurrentPath(), Err: syscall.ENOTDIR}
	}
	return nav, nil
}
