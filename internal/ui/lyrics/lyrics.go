// Package lyrics provides a synchronized lyrics popup display.
package lyrics

import (
	"errors"
	"fmt"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/llehouerou/waves/internal/core"
	"github.com/llehouerou/waves/internal/keymap"
	"github.com/llehouerou/waves/internal/ui"
	"github.com/llehouerou/waves/internal/ui/action"
	"github.com/llehouerou/waves/internal/ui/popup"
	"github.com/llehouerou/waves/internal/ui/render"
	"github.com/llehouerou/waves/internal/ui/request"
	"github.com/llehouerou/waves/internal/ui/styles"
)

// Compile-time check that Model implements popup.Popup.
var _ popup.Popup = (*Model)(nil)

// State represents the current state of the lyrics popup.
type State int

const (
	StateLoading State = iota
	StateLoaded
	StateNotFound
	StateError
)

// Lyrics is what the popup asks of the core: the lyrics of a track.
type Lyrics interface {
	Fetch(track core.LyricsTrack) (*core.TrackLyrics, error)
}

// Model holds the state for the lyrics popup.
type Model struct {
	ui.Base
	source       Lyrics
	fetch        request.Pending // the lyrics of the track, asked by SetTrack
	lyrics       *core.TrackLyrics
	state        State
	errorMsg     string
	currentLine  int
	scrollOffset int
	autoScroll   bool

	// Track info
	trackPath   string
	trackArtist string
	trackTitle  string
	trackAlbum  string
	duration    time.Duration
	position    time.Duration

	// Previous dimensions for stable loading display
	prevLineCount int
	prevMaxWidth  int
}

// New creates a new lyrics popup model.
func New(source Lyrics) *Model {
	return &Model{
		source:     source,
		state:      StateLoading,
		autoScroll: true,
	}
}

// SetTrack sets the track to display lyrics for and triggers fetch.
func (m *Model) SetTrack(path, artist, title, album string, duration time.Duration) tea.Cmd {
	// Save previous dimensions for stable loading display
	if m.lyrics != nil && len(m.lyrics.Lines) > 0 {
		// Use actual displayed line count, not max visible height
		m.prevLineCount = min(len(m.lyrics.Lines), m.visibleHeight())
		m.prevMaxWidth = m.calculateMaxWidth()
	}

	m.trackPath = path
	m.trackArtist = artist
	m.trackTitle = title
	m.trackAlbum = album
	m.duration = duration
	m.lyrics = nil
	m.currentLine = -1
	m.scrollOffset = 0
	m.state = StateLoading
	m.autoScroll = true

	return m.fetch.Ask(m.fetchLyrics())
}

// SetPosition updates the current playback position.
func (m *Model) SetPosition(pos time.Duration) {
	m.position = pos
	if m.lyrics != nil {
		newLine := m.lyrics.LineAt(pos)
		if newLine != m.currentLine {
			m.currentLine = newLine
			if m.autoScroll {
				m.centerCurrentLine()
			}
		}
	}
}

// scrollBy turns the lyrics down for a positive count of lines and up for a
// negative one, off the auto-scroll that follows playback, and stops at the
// ends of the lyrics.
func (m *Model) scrollBy(lines int) {
	m.autoScroll = false
	m.scrollOffset = min(max(m.scrollOffset+lines, 0), m.maxScroll())
}

// centerCurrentLine adjusts scroll to center the current line.
func (m *Model) centerCurrentLine() {
	if m.currentLine < 0 || m.lyrics == nil {
		return
	}
	visibleHeight := m.visibleHeight()
	// Center the current line in the visible area
	m.scrollOffset = m.currentLine - visibleHeight/2
	m.scrollOffset = max(0, min(m.scrollOffset, m.maxScroll()))
}

// Init implements popup.Popup.
func (m *Model) Init() tea.Cmd {
	return nil
}

// Update implements popup.Popup.
func (m *Model) Update(msg tea.Msg) (popup.Popup, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.KeyPressMsg:
		return m.handleKey(msg)
	case tea.MouseMsg:
		// The wheel turns the lyrics one line at a time, as j and k do.
		switch popup.WheelStep(msg) {
		case popup.WheelDown:
			m.scrollBy(1)
		case popup.WheelUp:
			m.scrollBy(-1)
		}
		return m, nil
	case FetchedMsg:
		return m.handleFetched(msg)
	}
	return m, nil
}

func (m *Model) handleKey(msg tea.KeyPressMsg) (popup.Popup, tea.Cmd) {
	key := keymap.Canonical(msg)
	switch key {
	case "esc", "q":
		return m, func() tea.Msg { return ActionMsg(Close{}) }
	case "j", "down":
		m.scrollBy(1)
		return m, nil
	case "k", "up":
		m.scrollBy(-1)
		return m, nil
	case "g":
		m.autoScroll = false
		m.scrollOffset = 0
		return m, nil
	case "G":
		m.autoScroll = false
		m.scrollOffset = m.maxScroll()
		return m, nil
	case "c":
		// Re-enable auto-scroll and center on current line
		m.autoScroll = true
		m.centerCurrentLine()
		return m, nil
	default:
		// Pass unhandled keys to main handler for playback controls
		return m, func() tea.Msg { return ActionMsg(Passthrough{Key: msg}) }
	}
}

// handleFetched takes the lyrics of the track shown, once: those of a track
// shown before, or fetched for a popup closed since, are dropped.
func (m *Model) handleFetched(msg FetchedMsg) (popup.Popup, tea.Cmd) {
	if !m.fetch.Take(msg.Request) {
		return m, nil
	}
	if errors.Is(msg.Err, core.ErrNoLyrics) {
		m.state = StateNotFound
		// Clear prev dimensions so not-found shows at natural size
		m.prevLineCount = 0
		m.prevMaxWidth = 0
		return m, nil
	}
	if msg.Err != nil {
		m.state = StateError
		m.errorMsg = msg.Err.Error()
		// Clear prev dimensions so error shows at natural size
		m.prevLineCount = 0
		m.prevMaxWidth = 0
		return m, nil
	}
	m.lyrics = msg.Lyrics
	m.state = StateLoaded
	// Clear prev dimensions - new lyrics determine size
	m.prevLineCount = 0
	m.prevMaxWidth = 0
	// Update current line based on position
	m.currentLine = m.lyrics.LineAt(m.position)
	m.centerCurrentLine()
	return m, nil
}

// View implements popup.Popup.
func (m *Model) View() string {
	if m.Width() == 0 || m.Height() == 0 {
		return ""
	}
	return m.render()
}

func (m *Model) render() string {
	t := styles.T()
	titleStyle := t.S().Title

	var content string
	switch m.state {
	case StateLoading:
		content = m.renderLoading()
	case StateNotFound:
		content = m.renderNotFound()
	case StateError:
		content = m.renderError()
	case StateLoaded:
		content = m.renderLyrics()
	}

	var result strings.Builder
	result.WriteString(titleStyle.Render("Lyrics"))
	result.WriteString("\n" + render.EmptyLine(1) + "\n")
	result.WriteString(content)
	result.WriteString("\n" + render.EmptyLine(1) + "\n")
	result.WriteString(m.buildFooter())

	return result.String()
}

func (m *Model) renderLoading() string {
	t := styles.T()
	subtle := t.S().Subtle

	// Build loading message
	loadingMsg := "Loading lyrics..."
	trackInfo := m.trackTitle
	if m.trackArtist != "" {
		trackInfo += " - " + m.trackArtist
	}

	// If we have previous dimensions, pad to maintain popup size
	if m.prevLineCount > 0 && m.prevMaxWidth > 0 {
		lines := make([]string, m.prevLineCount)

		// Center the loading message vertically
		centerLine := m.prevLineCount / 2
		trackInfoLine := centerLine + 1

		for i := range lines {
			switch i {
			case centerLine:
				lines[i] = m.centerToWidth(subtle.Render(loadingMsg), m.prevMaxWidth)
			case trackInfoLine:
				lines[i] = m.centerToWidth(subtle.Render(trackInfo), m.prevMaxWidth)
			default:
				lines[i] = render.EmptyLine(m.prevMaxWidth)
			}
		}
		return strings.Join(lines, "\n")
	}

	// No previous dimensions - use simple format
	var sb strings.Builder
	sb.WriteString(subtle.Render(loadingMsg))
	sb.WriteString("\n\n")
	sb.WriteString(subtle.Render(trackInfo))
	return sb.String()
}

func (m *Model) renderNotFound() string {
	t := styles.T()
	subtle := t.S().Subtle

	notFoundMsg := "No lyrics found"
	trackInfo := m.trackTitle
	if m.trackArtist != "" {
		trackInfo += " - " + m.trackArtist
	}

	var sb strings.Builder
	sb.WriteString(subtle.Render(notFoundMsg))
	sb.WriteString("\n" + render.EmptyLine(1) + "\n")
	sb.WriteString(subtle.Render(trackInfo))
	return sb.String()
}

func (m *Model) renderError() string {
	t := styles.T()
	subtle := t.S().Subtle
	errorStyle := t.BaseStyle().Foreground(t.Error)

	var sb strings.Builder
	sb.WriteString(errorStyle.Render("Error loading lyrics"))
	sb.WriteString("\n" + render.EmptyLine(1) + "\n")
	sb.WriteString(subtle.Render(m.errorMsg))
	return sb.String()
}

func (m *Model) renderLyrics() string {
	if m.lyrics == nil || len(m.lyrics.Lines) == 0 {
		return m.renderNotFound()
	}

	t := styles.T()
	currentStyle := t.BaseStyle().Foreground(t.Primary).Bold(true)
	normalStyle := t.S().Subtle

	lines := make([]string, len(m.lyrics.Lines))
	maxWidth := 0
	for i, line := range m.lyrics.Lines {
		if i == m.currentLine {
			lines[i] = currentStyle.Render("▶ " + line.Text)
		} else {
			lines[i] = normalStyle.Render("  " + line.Text)
		}
		if w := lipgloss.Width(lines[i]); w > maxWidth {
			maxWidth = w
		}
	}

	// Calculate visible area
	visibleHeight := m.visibleHeight()
	if visibleHeight <= 0 {
		visibleHeight = len(lines)
	}

	// Apply scroll offset
	startLine := m.scrollOffset
	endLine := min(startLine+visibleHeight, len(lines))
	startLine = min(startLine, len(lines))

	visibleLines := lines[startLine:endLine]

	// Pad lines to max width for consistent popup sizing
	for i, line := range visibleLines {
		if w := lipgloss.Width(line); w < maxWidth {
			visibleLines[i] = line + render.EmptyLine(maxWidth-w)
		}
	}

	return strings.Join(visibleLines, "\n")
}

func (m *Model) buildFooter() string {
	t := styles.T()
	footerStyle := t.S().Subtle
	sep := footerStyle.Render(" · ")

	var parts []string

	// Loading indicator when fetching new lyrics
	if m.state == StateLoading {
		parts = append(parts, footerStyle.Render("loading..."))
	}

	// Position/duration
	if m.duration > 0 {
		parts = append(parts, footerStyle.Render(fmt.Sprintf("%s / %s",
			formatDuration(m.position),
			formatDuration(m.duration))))
	}

	// Sync indicator (only when loaded, not during loading)
	if m.state == StateLoaded && m.lyrics != nil {
		parts = append(parts, m.renderSyncIndicator())
	}

	// Scroll info
	if m.state == StateLoaded && m.maxScroll() > 0 {
		parts = append(parts, footerStyle.Render("j/k scroll"))
	}

	parts = append(parts, footerStyle.Render("esc close"))

	return strings.Join(parts, sep)
}

func (m *Model) visibleHeight() int {
	// Leave room for popup chrome (title, footer, borders, margins)
	return max(m.Height()-10, 5)
}

func (m *Model) maxScroll() int {
	if m.lyrics == nil {
		return 0
	}
	total := len(m.lyrics.Lines)
	visible := m.visibleHeight()
	if total <= visible {
		return 0
	}
	return total - visible
}

// fetchLyrics asks the core for the lyrics of the track shown.
func (m *Model) fetchLyrics() func(request.ID) tea.Cmd {
	// Captured: the popup may be on another track when the fetch returns.
	track := core.LyricsTrack{
		FilePath: m.trackPath,
		Artist:   m.trackArtist,
		Title:    m.trackTitle,
		Album:    m.trackAlbum,
		Duration: m.duration,
	}
	source := m.source
	return func(id request.ID) tea.Cmd {
		return func() tea.Msg {
			lyrics, err := source.Fetch(track)
			return FetchedMsg{Request: id, Lyrics: lyrics, Err: err}
		}
	}
}

// formatDuration formats a duration as mm:ss.
func formatDuration(d time.Duration) string {
	d = d.Round(time.Second)
	m := d / time.Minute
	s := (d % time.Minute) / time.Second
	return fmt.Sprintf("%d:%02d", m, s)
}

// renderSyncIndicator returns the styled sync/unsync indicator.
func (m *Model) renderSyncIndicator() string {
	t := styles.T()
	if !m.lyrics.IsSynced() {
		return t.BaseStyle().Foreground(t.Error).Render("unsynced")
	}
	syncStyle := t.BaseStyle().Foreground(t.Primary)
	if m.autoScroll {
		return syncStyle.Render("synced")
	}
	return syncStyle.Render("c sync")
}

// calculateMaxWidth returns the maximum width of the lyrics lines.
func (m *Model) calculateMaxWidth() int {
	if m.lyrics == nil {
		return 0
	}
	maxW := 0
	for _, line := range m.lyrics.Lines {
		// Account for the prefix ("▶ " or "  ")
		w := lipgloss.Width(line.Text) + 2
		if w > maxW {
			maxW = w
		}
	}
	return maxW
}

// centerToWidth centers a string within the specified width.
func (m *Model) centerToWidth(s string, width int) string {
	w := lipgloss.Width(s)
	if w >= width {
		return s
	}
	pad := (width - w) / 2
	return render.EmptyLine(pad) + s + render.EmptyLine(width-w-pad)
}

// ActionMsg creates an action.Msg for a lyrics action.
func ActionMsg(a action.Action) action.Msg {
	return action.Msg{Source: "lyrics", Action: a}
}
