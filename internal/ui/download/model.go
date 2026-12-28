// Package download provides a download manager view integrating MusicBrainz and slskd.
package download

import (
	"charm.land/bubbles/v2/textinput"

	"github.com/llehouerou/waves/internal/core"
	"github.com/llehouerou/waves/internal/ui"
	"github.com/llehouerou/waves/internal/ui/cursor"
	"github.com/llehouerou/waves/internal/ui/fit"
	"github.com/llehouerou/waves/internal/ui/mbworkflow"
	"github.com/llehouerou/waves/internal/ui/request"
	"github.com/llehouerou/waves/internal/ui/styles"
)

// Downloads is what the popup asks of the downloads: whether there is a
// slskd, a search of it, and queueing what the user picked. The search
// reports through core.SearchProgressed and core.SearchFinished, which carry
// the ID Search returned and which the app hands to Update.
type Downloads interface {
	Configured() bool
	Search(query string) (id int64, err error)
	Queue(d core.Download) (id int64, err error)
}

// Layout constants
const (
	// CompactWidthThreshold is the width below which compact layout is used.
	// In compact mode, the Directory column is hidden to fit narrow screens.
	CompactWidthThreshold = 90
)

// Model is the Bubble Tea model for the download view.
type Model struct {
	state       State
	searchInput textinput.Model
	searchQuery string // the query of the last artist search

	// Phase 0: new releases list
	newReleases    Releases // nil until the list is opened
	relRows        []core.Release
	relTab         relTab
	relFilter      relFilter
	relCursors     [2]cursor.Cursor
	relQueued      map[string]bool // release groups queued this session, in memory only
	relDiscoveries bool            // a Last.fm API key is configured
	relRefreshing  bool
	relQuery       string // incremental search over "Artist Title"
	relSearching   bool   // typing the search query
	relErr         string
	fromReleases   bool // the flow was entered from the releases list
	// relEntered is the row the flow was entered with: the header shows it
	// until the release details bring the release group.
	relEntered *core.Release
	relRead    request.Pending // the read of the list waited for

	// Artist results: nil before a search, empty when it found nothing
	artistResults  []core.MBArtist
	artistCursor   cursor.Cursor
	selectedArtist *core.MBArtist

	// Release group results (grouped by type)
	releaseGroupsRaw     []core.MBReleaseGroup // Unfiltered release groups
	releaseGroups        []core.MBReleaseGroup // Filtered release groups
	releaseGroupsCut     mbworkflow.Cut        // the cut of the release groups read
	releaseGroupCursor   cursor.Cursor
	selectedReleaseGroup *core.MBReleaseGroup

	// Release results (for track count selection)
	releasesRaw            []core.MBRelease // Unfiltered releases
	releases               []core.MBRelease // Filtered/deduplicated releases
	releasesCut            mbworkflow.Cut   // the cut of the releases read
	releaseCursor          cursor.Cursor
	selectedRelease        *core.MBRelease        // The release user selected
	selectedReleaseDetails *core.MBReleaseDetails // Full release details with tracks
	expectedTracks         int                    // Expected track count from MB (0 = no filtering)
	deduplicateRelease     bool                   // Deduplicate releases by track count/year/format

	// slskd state
	downloads        Downloads            // nil in tests that never reach slskd
	slskdSearch      int64                // the search asked of the downloads, as Search returned it: its events carry it; 0 when none
	slskdRawResponse []core.SlskdResponse // Raw responses for re-filtering
	slskdResults     []core.SlskdResult
	slskdCursor      cursor.Cursor
	filterStats      core.FilterStats

	// Filter settings
	formatFilter     core.FormatFilter // Lossy/Lossless/Both
	filterNoSlot     bool              // Filter out users with no free slot
	filterTrackCount bool              // Filter out results with fewer tracks than majority
	albumsOnly       bool              // Filter release groups to albums only

	// MusicBrainz requests
	mbClient mbworkflow.Client
	waiting  request.Pending // the one MusicBrainz request whose result the popup takes: the result of a request made before, or by a popup closed since, is dropped

	// The queueing of the download picked, waited for in StateDownloading
	queueing request.Pending

	// Library for checking existing albums
	lib           Library
	libraryAlbums map[string]struct{} // Normalized album titles for current artist

	// Status message
	statusMsg string
	errorMsg  string

	ui.Base
	fit.Box // the box the views are fitted to; it implements popup.Growing

	// Download complete flag - true after successful download
	downloadComplete bool
}

// FilterConfig holds default filter settings.
type FilterConfig struct {
	Format     string // "both", "lossless", "lossy"
	NoSlot     *bool  // nil means use default (true)
	TrackCount *bool  // nil means use default (true)
	AlbumsOnly *bool  // nil means use default (true) - filter to albums only
}

// New creates a new download view model. Searching slskd and queueing go
// through dls, MusicBrainz requests through mb.
func New(dls Downloads, mb mbworkflow.Client, filters FilterConfig, lib Library) *Model {
	ti := textinput.New()
	ti.Placeholder = "artist name"
	ti.Prompt = ""
	ti.Focus()
	ti.CharLimit = 256
	ti.SetWidth(50)
	t := styles.T()
	tiStyles := ti.Styles()
	tiStyles.Focused.Text = t.S().Base
	tiStyles.Focused.Placeholder = t.S().Subtle
	tiStyles.Focused.Prompt = t.S().Base
	tiStyles.Cursor.Color = t.FgBase
	// Blurred while the list of the artists found is browsed: the query
	// searched stays readable.
	tiStyles.Blurred.Text = t.S().Base
	tiStyles.Blurred.Placeholder = t.S().Subtle
	ti.SetStyles(tiStyles)

	// Determine format filter
	formatFilter := core.FormatBoth
	switch filters.Format {
	case "lossless":
		formatFilter = core.FormatLossless
	case "lossy":
		formatFilter = core.FormatLossy
	}

	// Determine boolean filters (default to true if not specified)
	filterNoSlot := true
	if filters.NoSlot != nil {
		filterNoSlot = *filters.NoSlot
	}
	filterTrackCount := true
	if filters.TrackCount != nil {
		filterTrackCount = *filters.TrackCount
	}
	albumsOnly := true
	if filters.AlbumsOnly != nil {
		albumsOnly = *filters.AlbumsOnly
	}

	m := &Model{
		state:              StateSearch,
		searchInput:        ti,
		mbClient:           mb,
		downloads:          dls,
		relQueued:          make(map[string]bool),
		relCursors:         [2]cursor.Cursor{cursor.New(2), cursor.New(2)},
		formatFilter:       formatFilter,
		filterNoSlot:       filterNoSlot,
		filterTrackCount:   filterTrackCount,
		albumsOnly:         albumsOnly,
		deduplicateRelease: true,
		artistCursor:       cursor.New(2),
		releaseGroupCursor: cursor.New(2),
		releaseCursor:      cursor.New(2),
		slskdCursor:        cursor.New(2),
		lib:                lib,
	}
	m.SetFocused(true)
	return m
}

// SetSize sets the dimensions of the download view.
func (m *Model) SetSize(width, height int) {
	m.Base.SetSize(width, height)
	m.searchInput.SetWidth(max(width-4, 0)) // Leave some margin
}

// SetFocused sets whether the download view is focused.
func (m *Model) SetFocused(focused bool) {
	m.Base.SetFocused(focused)
	if focused && m.state == StateSearch {
		m.searchInput.Focus()
	}
}

// SetSearchQuery sets the search input value.
func (m *Model) SetSearchQuery(query string) {
	m.searchInput.SetValue(query)
}

// State returns the current state.
func (m *Model) State() State {
	return m.state
}

// SelectedReleaseGroup returns the currently selected MusicBrainz release group.
func (m *Model) SelectedReleaseGroup() *core.MBReleaseGroup {
	return m.selectedReleaseGroup
}

// Reset clears all state and returns to search mode.
func (m *Model) Reset() {
	m.state = StateSearch
	m.searchInput.SetValue("")
	m.searchInput.Focus()
	m.searchQuery = ""
	m.artistResults = nil
	m.artistCursor.Reset()
	m.selectedArtist = nil
	m.releaseGroupsRaw = nil
	m.releaseGroups = nil
	m.releaseGroupsCut = mbworkflow.Cut{}
	m.releaseGroupCursor.Reset()
	m.selectedReleaseGroup = nil
	m.relEntered = nil
	m.libraryAlbums = nil
	m.releasesRaw = nil
	m.releases = nil
	m.releasesCut = mbworkflow.Cut{}
	m.releaseCursor.Reset()
	m.selectedRelease = nil
	m.selectedReleaseDetails = nil
	m.expectedTracks = 0
	m.slskdSearch = 0
	m.slskdRawResponse = nil
	m.slskdResults = nil
	m.slskdCursor.Reset()
	m.statusMsg = ""
	m.errorMsg = ""
	m.downloadComplete = false
	m.waiting.Forget()
	m.queueing.Forget()
	// The releases list, its cursors, filter and tab survive, and so does the
	// read of the list: entering the download flow from it always comes back
	// to it.
	if m.fromReleases {
		m.state = StateReleasesResults
	}
}

// IsDownloadComplete returns true if download succeeded and popup can be closed.
func (m *Model) IsDownloadComplete() bool {
	return m.downloadComplete
}

// slskdConfigured reports whether there is a slskd to search and download
// from.
func (m *Model) slskdConfigured() bool {
	return m.downloads != nil && m.downloads.Configured()
}

// isCompactMode returns true if the view should use compact layout.
func (m *Model) isCompactMode() bool {
	return m.Width() < CompactWidthThreshold
}

// reapplyFilters re-filters the raw responses with current filter settings.
func (m *Model) reapplyFilters() {
	if len(m.slskdRawResponse) == 0 {
		return
	}
	// Extract release year for folder name matching
	var releaseYear string
	if m.selectedRelease != nil && len(m.selectedRelease.Date) >= 4 {
		releaseYear = m.selectedRelease.Date[:4]
	}
	opts := core.FilterOptions{
		Format:           m.formatFilter,
		FilterNoSlot:     m.filterNoSlot,
		FilterTrackCount: m.filterTrackCount,
		ExpectedTracks:   m.expectedTracks,
		ReleaseYear:      releaseYear,
	}
	m.slskdResults, m.filterStats = core.FilterAndScoreResults(m.slskdRawResponse, opts)
	// Clamp cursor if it's out of bounds
	m.slskdCursor.ClampToBounds(len(m.slskdResults))
}

// loadLibraryAlbums loads normalized album titles for the given artist from
// the library, and returns the error of a read that failed.
func (m *Model) loadLibraryAlbums(artistName string) error {
	m.libraryAlbums = nil
	if m.lib == nil {
		return nil
	}
	albums, err := m.lib.AlbumsForArtistNormalized(artistName)
	if err != nil {
		return err
	}
	m.libraryAlbums = albums
	return nil
}

// IsInLibrary checks if a release group's album is already in the library.
func (m *Model) IsInLibrary(rg core.MBReleaseGroup) bool {
	if m.libraryAlbums == nil {
		return false
	}
	normalized := core.NormalizeTitle(rg.Title)
	_, exists := m.libraryAlbums[normalized]
	return exists
}
