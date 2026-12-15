package playerbar

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"charm.land/lipgloss/v2"

	"github.com/llehouerou/waves/internal/icons"
	"github.com/llehouerou/waves/internal/ui"
	"github.com/llehouerou/waves/internal/ui/render"
	"github.com/llehouerou/waves/internal/ui/styles"
)

// AlbumArtWidth is the width of album art in the expanded view (in terminal cells).
// Terminal cells are roughly 2:1 aspect ratio, so 8 wide x 4 tall is square-ish.
const AlbumArtWidth = 8

// AlbumArtHeight is the height of album art in the expanded view (in terminal lines).
const AlbumArtHeight = 4

// ShowsAlbumArt reports whether the bar Render draws for s at width leaves the
// box for the cover: AlbumArtWidth×AlbumArtHeight blank cells just inside its
// top-left border and padding.
func ShowsAlbumArt(s State, width int) bool {
	return (s.Playing || s.Paused) && s.DisplayMode == ModeExpanded && s.HasAlbumArt && !tooNarrowForExpanded(width)
}

// tooNarrowForExpanded reports whether width leaves too little room inside the
// border (2) and padding (4) for the expanded bar, which then falls back to
// the compact one.
func tooNarrowForExpanded(width int) bool {
	return max(width-6, 0) < ui.MinExpandedWidth
}

// RenderExpanded renders the expanded player view with detailed metadata.
func RenderExpanded(s State, width int) string {
	innerWidth := max(width-6, 0)
	if tooNarrowForExpanded(width) {
		// Too narrow, fall back to compact
		return renderCompact(s, width)
	}

	// Calculate width available for text content
	textWidth := innerWidth
	if s.HasAlbumArt {
		textWidth = innerWidth - AlbumArtWidth - 2
	}

	lines := make([]string, 0, 4)

	// Line 1: Title (left) | Genre · Format (right)
	title := s.Title
	if title == "" {
		title = "Unknown Track"
	}

	// Build right side: Genre · Format
	// Audio format is always shown; genre is truncated if needed
	// Use 45% for metadata to show more genre info
	metaMaxWidth := textWidth * 45 / 100
	formatInfo := ""
	if s.Format != "" {
		formatInfo = formatAudioInfo(s.Format, s.SampleRate, s.BitDepth)
	}

	var metaLine string
	if s.Genre != "" {
		genre := formatGenre(s.Genre)
		separator := " · "
		// Calculate space available for genre
		formatWidth := lipgloss.Width(formatInfo)
		sepWidth := lipgloss.Width(separator)
		genreMaxWidth := metaMaxWidth - formatWidth - sepWidth

		switch {
		case genreMaxWidth > 3 && formatInfo != "":
			// Truncate genre to fit, keep format visible
			metaLine = truncate(genre, genreMaxWidth) + separator + formatInfo
		case formatInfo != "":
			// No room for genre, just show format
			metaLine = formatInfo
		default:
			// No format, show truncated genre
			metaLine = truncate(genre, metaMaxWidth)
		}
	} else {
		metaLine = formatInfo
	}

	lines = append(lines, renderRow(
		titleStyle().Render(truncate(title, textWidth*55/100)),
		metaStyle().Render(metaLine),
		textWidth,
	))

	// Line 2: Artist · Album · Year (left) | Track X/Y (right)
	infoParts := []string{}
	artist := s.Artist
	if artist == "" {
		artist = "Unknown Artist"
	}
	infoParts = append(infoParts, artist)
	if s.Album != "" {
		infoParts = append(infoParts, s.Album)
	}
	if s.Year > 0 {
		infoParts = append(infoParts, strconv.Itoa(s.Year))
	}
	infoLine := strings.Join(infoParts, " · ")

	// Track number display (e.g., "Disc 1/2 · 3/12" or just "3/12")
	var trackParts []string
	if s.TotalDiscs > 1 {
		trackParts = append(trackParts, fmt.Sprintf("Disc %d/%d", s.Disc, s.TotalDiscs))
	}
	if s.Track > 0 {
		if s.TotalTracks > 0 {
			trackParts = append(trackParts, fmt.Sprintf("%d/%d", s.Track, s.TotalTracks))
		} else {
			trackParts = append(trackParts, strconv.Itoa(s.Track))
		}
	}
	trackInfo := strings.Join(trackParts, " · ")

	// Line 3: Radio indicator (right-aligned) or empty spacer
	radioLine := ""
	if s.RadioEnabled {
		radioLabel := radioStyle().Render(icons.Radio() + " Radio on")
		radioLabelWidth := lipgloss.Width(radioLabel)
		padding := max(textWidth-radioLabelWidth, 0)
		radioLine = render.EmptyLine(padding) + radioLabel
	}

	lines = append(lines,
		renderRow(
			artistStyle().Render(truncate(infoLine, textWidth*2/3)),
			metaStyle().Render(trackInfo),
			textWidth,
		),
		radioLine,
	)

	// Line 4: Progress bar + volume indicator
	volumeStr := RenderVolumeCompact(s.Volume, s.Muted)
	volumeWidth := lipgloss.Width(volumeStr)
	progressBar := renderStyledProgressBar(s.Position, s.Duration, textWidth-volumeWidth-2, s.Playing)
	lines = append(lines, progressBar+render.EmptyLine(2)+volumeStr)

	textContent := strings.Join(lines, "\n")

	// Combine album art and text content
	var content string
	if s.HasAlbumArt {
		// Blank cells the cover is drawn over
		placeholder := strings.Repeat(render.EmptyLine(AlbumArtWidth)+"\n", AlbumArtHeight-1) + render.EmptyLine(AlbumArtWidth)
		content = lipgloss.JoinHorizontal(lipgloss.Top, placeholder, render.EmptyLine(2), textContent)
	} else {
		content = textContent
	}

	return expandedBarStyle().Width(width).Render(content)
}

// renderRow creates a row with left and right aligned content.
func renderRow(left, right string, width int) string {
	return render.Row(left, right, width)
}

func truncate(s string, maxWidth int) string {
	return render.TruncateEllipsis(s, maxWidth)
}

// formatGenre formats genre for display, with " / " between its values: they
// are joined by "; " as waves writes them, by ";" in a file it tagged before,
// or by ",".
func formatGenre(genre string) string {
	// Replace semicolons and commas with " / "
	result := strings.ReplaceAll(genre, ";", " / ")
	result = strings.ReplaceAll(result, ",", " / ")
	// Clean up any double spaces that might result
	for strings.Contains(result, "  ") {
		result = strings.ReplaceAll(result, "  ", " ")
	}
	return strings.TrimSpace(result)
}

func formatAudioInfo(format string, sampleRate, bitDepth int) string {
	var parts []string
	parts = append(parts, format)

	if sampleRate > 0 {
		khz := float64(sampleRate) / 1000.0
		if khz == float64(int(khz)) {
			parts = append(parts, fmt.Sprintf("%d kHz", int(khz)))
		} else {
			parts = append(parts, fmt.Sprintf("%.1f kHz", khz))
		}
	}

	if bitDepth > 0 && format != "MP3" {
		parts = append(parts, fmt.Sprintf("%d-bit", bitDepth))
	}

	return strings.Join(parts, " ")
}

func renderStyledProgressBar(position, duration time.Duration, width int, playing bool) string {
	status := playSymbol()
	if !playing {
		status = pauseSymbol()
	}

	posStr := formatDuration(position)
	durStr := formatDuration(duration)
	sp2 := render.EmptyLine(2)

	// Calculate space for the bar itself
	// Format: "▶  1:23  ━━━━━───  4:56"
	fixedWidth := lipgloss.Width(status) + 2 + lipgloss.Width(posStr) + 2 + 2 + lipgloss.Width(durStr)
	barWidth := width - fixedWidth

	if barWidth < 5 {
		// Too narrow for bar, just show times
		return styles.T().Bg(status) + sp2 + progressTimeStyle().Render(posStr+" / "+durStr)
	}

	// Calculate filled portion
	var ratio float64
	if duration > 0 {
		ratio = float64(position) / float64(duration)
	}
	filled := min(int(float64(barWidth)*ratio), barWidth)

	// Use thin bar characters for modern look
	filledBar := progressBarFilled().Render(strings.Repeat("━", filled))
	emptyBar := progressBarEmpty().Render(strings.Repeat("─", barWidth-filled))

	return styles.T().Bg(status) + sp2 + progressTimeStyle().Render(posStr) + sp2 + filledBar + emptyBar + sp2 + progressTimeStyle().Render(durStr)
}
