package albumart

import (
	"os"
	"testing"
)

// The renderer splits loading (slow, off the UI goroutine) from committing
// (cheap, in Update). These cover the contract between the two, including the
// no-cover case, which still has to drop the previous image.
func newTestRenderer(t *testing.T) *Renderer {
	t.Helper()
	r := &Renderer{cellW: defaultCellWidth, cellH: defaultCellHeight}
	r.SetSize(8, 4)
	return r
}

// Fixtures live in dedicated directories: ExtractCoverArt falls back to folder
// images, so a stray cover.png next to a fixture would make these pass for the
// wrong reason.
func trackWithCover(t *testing.T) string {
	t.Helper()
	const path = "testdata/with/track.mp3"
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("fixture missing: %v", err)
	}
	return path
}

// The cover is resized to fill the box at the terminal's resolution, keeping
// its aspect ratio: Bubble Tea then draws it at about one pixel per pixel.
func TestLoadTrack_ResizesTheCoverToTheBox(t *testing.T) {
	r := newTestRenderer(t)
	r.SetCellSize(4, 8) // a 32x32 box, smaller than the fixture's cover

	img := r.LoadTrack(trackWithCover(t))
	if img == nil {
		t.Fatal("LoadTrack returned no cover for a track with one")
	}
	b := img.Bounds()
	if b.Dx() > 32 || b.Dy() > 32 || (b.Dx() != 32 && b.Dy() != 32) {
		t.Errorf("cover is %dx%d, want it to fit 32x32 on one side", b.Dx(), b.Dy())
	}
}

// A second load of the same track at the same size comes from the disk cache.
func TestLoadTrack_ReadsTheDiskCache(t *testing.T) {
	r := newTestRenderer(t)
	cache, err := NewCache(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	r.cache = cache
	path := trackWithCover(t)
	first := r.LoadTrack(path)

	if cache.Get(path, 8*defaultCellWidth, 4*defaultCellHeight) == nil {
		t.Fatal("the resized cover was not cached")
	}
	if again := r.LoadTrack(path); again == nil || again.Bounds() != first.Bounds() {
		t.Errorf("cached cover = %v, want one of %v", again, first.Bounds())
	}
}

func TestLoadTrack_NilWithoutCover(t *testing.T) {
	r := newTestRenderer(t)

	if img := r.LoadTrack("testdata/without/track.mp3"); img != nil {
		t.Errorf("expected nil for a track without a cover, got %v", img.Bounds())
	}
	if img := r.LoadTrack("testdata/nonexistent.mp3"); img != nil {
		t.Errorf("expected nil for a missing file, got %v", img.Bounds())
	}
}

func TestCommit_InstallsImageAndClearsNeedsLoad(t *testing.T) {
	r := newTestRenderer(t)
	path := trackWithCover(t)

	if !r.NeedsLoad(path) {
		t.Fatal("NeedsLoad should be true before anything is loaded")
	}

	r.Commit(path, r.LoadTrack(path))

	if !r.HasImage() {
		t.Error("HasImage should be true after committing a cover")
	}
	if r.CurrentPath() != path {
		t.Errorf("CurrentPath = %q, want %q", r.CurrentPath(), path)
	}
	if r.NeedsLoad(path) {
		t.Error("NeedsLoad should be false once the art is committed")
	}
}

// A track without a cover must still count as handled, otherwise the UI reloads
// it on every tick, and the previous image must be dropped.
func TestCommit_NoCoverDropsPreviousImage(t *testing.T) {
	r := newTestRenderer(t)
	withCover := trackWithCover(t)

	r.Commit(withCover, r.LoadTrack(withCover))
	if !r.HasImage() {
		t.Fatal("setup: expected an image")
	}

	r.Commit("testdata/without/track.mp3", nil)

	if r.HasImage() {
		t.Error("HasImage should be false after committing a track with no cover")
	}
	if r.NeedsLoad("testdata/without/track.mp3") {
		t.Error("a coverless track must not be reloaded forever")
	}
}

// The terminal reports its cell size once the program runs: a cover loaded at
// the size assumed until then is loaded again at the real one.
func TestSetCellSize_ReloadsWhenTheCellSizeChanges(t *testing.T) {
	r := newTestRenderer(t)
	path := trackWithCover(t)
	r.Commit(path, r.LoadTrack(path))

	r.SetCellSize(defaultCellWidth, defaultCellHeight)
	if r.NeedsLoad(path) {
		t.Error("the same cell size must not reload the cover")
	}
	r.SetCellSize(0, 0)
	if r.NeedsLoad(path) {
		t.Error("an unknown cell size must not reload the cover")
	}
	r.SetCellSize(8, 16)
	if !r.NeedsLoad(path) {
		t.Error("a new cell size must reload the cover")
	}
	if !r.HasImage() {
		t.Error("the cover shown stays until the new one is committed")
	}
}

func TestProtocol_FollowsTheEnvironment(t *testing.T) {
	for value, want := range map[string]string{
		"kitty": "Kitty", "sixel": "Sixel", "iterm2": "ITerm2", "blocks": "HalfBlocks",
		"": "Auto", "bogus": "Auto", "none": "Auto",
	} {
		t.Setenv("WAVES_IMAGE_PROTOCOL", value)
		if got := Protocol().String(); got != want {
			t.Errorf("WAVES_IMAGE_PROTOCOL=%q: Protocol() = %s, want %s", value, got, want)
		}
		if got := Disabled(); got != (value == "none") {
			t.Errorf("WAVES_IMAGE_PROTOCOL=%q: Disabled() = %v", value, got)
		}
	}
}
