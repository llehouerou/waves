package app

import (
	"image"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/llehouerou/waves/internal/tags"
	"github.com/llehouerou/waves/internal/ui/albumart"
	"github.com/llehouerou/waves/internal/ui/playerbar"
	"github.com/llehouerou/waves/internal/ui/testutil"
)

// coverTestModel is a model playing a track, its player bar in mode, with a
// cover loaded for the track.
func coverTestModel(t *testing.T, mode playerbar.DisplayMode) (Model, image.Image) {
	t.Helper()
	t.Setenv("XDG_CACHE_HOME", t.TempDir()) // albumart.New opens its disk cache there
	m := newIntegrationTestModel(t)
	m.loadingState = loadingDone
	m.AlbumArt = albumart.New()
	m = playing(t, m, mode)
	testPlayer(m.Core).SetTrackInfo(&tags.FileInfo{
		Tag:       tags.Tag{Path: "/music/00.mp3", Title: "Track 0", Artist: "Artist", Album: "Album"},
		AudioInfo: tags.AudioInfo{Duration: 3 * time.Minute},
	})
	cover := image.NewRGBA(image.Rect(0, 0, 80, 80))
	m, _ = updateModel(t, m, AlbumArtLoadedMsg{Path: "/music/00.mp3", Cover: cover})
	return m, cover
}

// The expanded player bar leaves blank cells for the cover, just inside its
// border and padding, and the view draws the cover over them.
func TestView_DrawsTheCoverInTheBoxOfTheExpandedPlayerBar(t *testing.T) {
	m, cover := coverTestModel(t, playerbar.ModeExpanded)

	v := m.View()
	if len(v.Images) != 1 {
		t.Fatalf("the view draws %d images, want the cover", len(v.Images))
	}
	img := v.Images[0]
	if img.Image != cover {
		t.Error("the view does not draw the loaded cover")
	}
	if img.Width != playerbar.AlbumArtWidth || img.Height != playerbar.AlbumArtHeight {
		t.Errorf("box is %dx%d, want %dx%d", img.Width, img.Height, playerbar.AlbumArtWidth, playerbar.AlbumArtHeight)
	}

	lines := strings.Split(testutil.StripANSI(v.Content), "\n")
	if img.Y < 1 || img.Y+img.Height > len(lines) {
		t.Fatalf("box at row %d is off the %d-line screen", img.Y, len(lines))
	}
	if !strings.Contains(lines[img.Y-1], "╭") {
		t.Errorf("the row above the box is not the top border of the player bar: %q", lines[img.Y-1])
	}
	for y := img.Y; y < img.Y+img.Height; y++ {
		row := []rune(lines[y])
		if got := string(row[img.X : img.X+img.Width]); strings.TrimSpace(got) != "" {
			t.Errorf("row %d of the box holds %q, want blank cells", y, got)
		}
		if got := string(row[:img.X]); got != "│  " {
			t.Errorf("row %d starts with %q, want the border and padding", y, got)
		}
	}
}

// Bubble Tea removes an image once it leaves the view: a track without a
// cover, the compact player bar, and an expanded one too narrow to be
// anything but compact, leave the view without one.
func TestView_DrawsNoCoverWhenThereIsNoneToShow(t *testing.T) {
	m, _ := coverTestModel(t, playerbar.ModeExpanded)
	m, _ = updateModel(t, m, AlbumArtLoadedMsg{Path: "/music/01.mp3"})
	if images := m.View().Images; len(images) != 0 {
		t.Errorf("a track without a cover draws %d images", len(images))
	}

	m, _ = coverTestModel(t, playerbar.ModeCompact)
	if images := m.View().Images; len(images) != 0 {
		t.Errorf("the compact player bar draws %d images", len(images))
	}

	m, _ = coverTestModel(t, playerbar.ModeExpanded)
	m, _ = updateModel(t, m, tea.WindowSizeMsg{Width: 40, Height: 40})
	if images := m.View().Images; len(images) != 0 {
		t.Errorf("a player bar too narrow to expand draws %d images", len(images))
	}
}

// The terminal tells the size of its cells: a cover loaded at another size is
// loaded again, one loaded at that size is kept.
func TestImageSupport_LoadsTheCoverAgainForNewCells(t *testing.T) {
	m, _ := coverTestModel(t, playerbar.ModeExpanded)
	// Loaded at the size of the box, with the cells assumed until now.
	m.AlbumArt.SetSize(playerbar.AlbumArtWidth, playerbar.AlbumArtHeight)
	m.AlbumArt.Commit("/music/00.mp3", image.NewRGBA(image.Rect(0, 0, 80, 80)))

	if _, cmd := updateModel(t, m, tea.ImageSupportMsg{Protocol: tea.ImageProtocolKitty, CellWidth: 10, CellHeight: 20}); cmd != nil {
		t.Error("the cells assumed load the cover again")
	}

	_, cmd := updateModel(t, m, tea.ImageSupportMsg{Protocol: tea.ImageProtocolKitty, CellWidth: 7, CellHeight: 15})
	if cmd == nil {
		t.Fatal("new cells load nothing")
	}
	if _, ok := cmd().(AlbumArtLoadedMsg); !ok {
		t.Error("new cells do not load the cover")
	}
}
