// Package albumart loads the cover of the track playing, sized for the box the
// player bar shows it in. Bubble Tea draws it, with the best image protocol
// the terminal supports (tea.Image).
package albumart

import (
	"bytes"
	"image"
	_ "image/jpeg" // JPEG decoder for album art
	"image/png"
	"os"
	"sync"

	tea "charm.land/bubbletea/v2"
	"github.com/nfnt/resize"

	"github.com/llehouerou/waves/internal/tags"
)

// The cell size in pixels Bubble Tea assumes until the terminal reports it.
const (
	defaultCellWidth  = 10
	defaultCellHeight = 20
)

// Protocol returns how WAVES_IMAGE_PROTOCOL asks for covers to be drawn:
// "kitty", "sixel", "iterm2" or "blocks" (unicode half blocks). Unset, or set
// to anything else, Bubble Tea detects what the terminal supports.
func Protocol() tea.ImageProtocol {
	switch os.Getenv("WAVES_IMAGE_PROTOCOL") {
	case "kitty":
		return tea.ImageProtocolKitty
	case "sixel":
		return tea.ImageProtocolSixel
	case "iterm2":
		return tea.ImageProtocolITerm2
	case "blocks":
		return tea.ImageProtocolHalfBlocks
	default:
		return tea.ImageProtocolAuto
	}
}

// Disabled reports whether WAVES_IMAGE_PROTOCOL=none turns covers off.
func Disabled() bool {
	return os.Getenv("WAVES_IMAGE_PROTOCOL") == "none"
}

// Renderer holds the cover of the track playing.
type Renderer struct {
	mu sync.RWMutex

	currentPath string
	cover       image.Image // nil when the track has no cover
	loaded      bool        // the cover of currentPath is loaded at the current size

	// The box in cells, and the size of a cell in pixels: the cover is
	// resized to fill the box at the terminal's resolution.
	width, height int
	cellW, cellH  int

	// Disk cache for resized images
	cache *Cache
}

// New creates a renderer with its disk cache.
func New() *Renderer {
	cache, _ := NewCache("") // Ignore error, cache is optional
	return &Renderer{cellW: defaultCellWidth, cellH: defaultCellHeight, cache: cache}
}

// SetSize sets the size of the box in terminal cells.
func (r *Renderer) SetSize(width, height int) {
	r.mu.Lock()
	defer r.mu.Unlock()

	if r.width != width || r.height != height {
		r.width = width
		r.height = height
		r.loaded = false // Need to load again at the new size
	}
}

// SetCellSize sets the size of a terminal cell in pixels, as the terminal
// reports it (tea.ImageSupportMsg).
func (r *Renderer) SetCellSize(width, height int) {
	if width <= 0 || height <= 0 {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()

	if r.cellW != width || r.cellH != height {
		r.cellW = width
		r.cellH = height
		r.loaded = false // Need to load again at the new size
	}
}

// NeedsLoad reports whether art still has to be loaded for a track. Cheap, so
// the UI can ask before starting a load.
func (r *Renderer) NeedsLoad(trackPath string) bool {
	if trackPath == "" {
		return false
	}
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.currentPath != trackPath || !r.loaded
}

// LoadTrack reads the cover out of a track and resizes it to the box, for
// Commit. It reads the audio file — hundreds of KB, over the network for a
// remote library — and resizes it, so it must run off the UI goroutine: it holds
// no lock while working, only snapshotting the target size (issue #49).
//
// Bubble Tea scales a picture to its box too, but samples it coarsely: resizing
// here first keeps a large cover sharp.
//
// Returns nil when the track has no usable cover, which Commit still needs to
// know about so it can drop the previous image.
func (r *Renderer) LoadTrack(trackPath string) image.Image {
	if trackPath == "" {
		return nil
	}

	r.mu.RLock()
	cache := r.cache
	pw, ph := r.width*r.cellW, r.height*r.cellH
	r.mu.RUnlock()

	if cached := cache.Get(trackPath, pw, ph); cached != nil {
		if img, err := png.Decode(bytes.NewReader(cached)); err == nil {
			return img
		}
	}

	data, _, err := tags.ExtractCoverArt(trackPath)
	if err != nil || data == nil {
		return nil
	}

	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil
	}

	//nolint:gosec // dimensions are small, no overflow risk
	resized := resize.Thumbnail(uint(max(pw, 1)), uint(max(ph, 1)), img, resize.Lanczos3)

	var buf bytes.Buffer
	if err := png.Encode(&buf, resized); err == nil {
		_ = cache.Put(trackPath, pw, ph, buf.Bytes()) //nolint:errcheck // cache is optional
	}
	return resized
}

// Commit installs a cover loaded by LoadTrack. cover may be nil, meaning the
// track has no cover: the previous one is then dropped. Cheap, so it belongs
// in Update.
func (r *Renderer) Commit(trackPath string, cover image.Image) {
	if trackPath == "" {
		return
	}

	r.mu.Lock()
	defer r.mu.Unlock()

	r.currentPath = trackPath
	r.cover = cover
	r.loaded = true
}

// Cover returns the cover to show, nil when there is none. It is the same
// value until the next Commit, so Bubble Tea sends it to the terminal once.
func (r *Renderer) Cover() image.Image {
	r.mu.RLock()
	defer r.mu.RUnlock()

	return r.cover
}

// HasImage returns true if there's a cover for the current track.
func (r *Renderer) HasImage() bool {
	return r.Cover() != nil
}

// Clear drops the current cover.
func (r *Renderer) Clear() {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.currentPath = ""
	r.cover = nil
	r.loaded = false
}

// CurrentPath returns the path of the currently prepared track.
func (r *Renderer) CurrentPath() string {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.currentPath
}

// InvalidateCache clears the cached path so the next load re-extracts the
// cover, even for the same path. The cover shown stays until then.
func (r *Renderer) InvalidateCache() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.currentPath = ""
	r.loaded = false
}
