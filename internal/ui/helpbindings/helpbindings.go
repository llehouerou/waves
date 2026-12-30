// Package helpbindings provides a scrollable popup for displaying keybindings.
package helpbindings

import (
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/llehouerou/waves/internal/keymap"
	"github.com/llehouerou/waves/internal/ui"
	"github.com/llehouerou/waves/internal/ui/popup"
	"github.com/llehouerou/waves/internal/ui/render"
	"github.com/llehouerou/waves/internal/ui/styles"
)

// Compile-time check that Model implements popup.Popup.
var _ popup.Popup = (*Model)(nil)

// categoryOrder defines the display order of binding categories.
var categoryOrder = []string{
	"global",
	"playback",
	"navigator",
	"filebrowser",
	"library",
	"albumview",
	"downloads",
	"queue",
	"playlist",
	"playlist-track",
}

// categoryLabels maps context names to display labels.
var categoryLabels = map[string]string{
	"global":         "Global",
	"playback":       "Playback",
	"navigator":      "Navigator",
	"filebrowser":    "File Browser",
	"library":        "Library",
	"albumview":      "Album View",
	"downloads":      "Downloads",
	"queue":          "Queue Panel",
	"playlist":       "Playlist",
	"playlist-track": "Playlist Tracks",
}

// Model holds the state for the help bindings popup.
type Model struct {
	ui.Base
	bindings     []keymap.Binding
	contexts     []string
	filter       filter
	matched      []keymap.Binding
	scrollOffset int
}

// New creates a new help bindings model.
func New() Model {
	return Model{}
}

// SetContexts sets which binding contexts to display. The bindings of the
// inactive actions, which do nothing where the help is opened, are left out.
func (m *Model) SetContexts(contexts []string, inactive []keymap.Action) {
	m.contexts = contexts
	m.bindings = nil
	for _, ctx := range categoryOrder {
		if !slices.Contains(contexts, ctx) {
			continue
		}
		for _, b := range keymap.ByContext(ctx) {
			if !slices.Contains(inactive, b.Action) {
				m.bindings = append(m.bindings, b)
			}
		}
	}
	m.filter = newFilter(m.bindings)
	m.refresh()
	m.scrollOffset = 0
}

// Init implements popup.Popup.
func (m *Model) Init() tea.Cmd {
	return nil
}

// Update implements popup.Popup. Anything typed narrows the list to the
// bindings that match it, and backspace erases the last character typed. Once
// something is typed every key types: j and k no longer turn the list, and q no
// longer closes it. Escape and ? close always.
func (m *Model) Update(msg tea.Msg) (popup.Popup, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.PasteMsg:
		m.typeText(msg.Content)
		return m, nil

	case tea.KeyPressMsg:
		key := keymap.Canonical(msg)
		if key == "?" || key == "esc" || (key == "q" && !m.searching()) {
			return m, func() tea.Msg { return ActionMsg(Close{}) }
		}
		if key == "backspace" {
			m.erase()
			return m, nil
		}
		if m.searching() {
			m.typeText(msg.Text)
			return m, nil
		}
		switch key {
		case "j", "down":
			maxScroll := m.maxScroll()
			if m.scrollOffset < maxScroll {
				m.scrollOffset++
			}
		case "k", "up":
			if m.scrollOffset > 0 {
				m.scrollOffset--
			}
		default:
			m.typeText(msg.Text)
		}
	}
	return m, nil
}

// searching reports whether something is typed: every key types then, and the
// list is turned only while nothing is.
func (m Model) searching() bool {
	return m.filter.query != ""
}

// typeText narrows the list by what is typed, from the top of the list.
func (m *Model) typeText(s string) {
	if m.filter.add(s) {
		m.resetScroll()
		m.refresh()
	}
}

// erase removes the last character typed, and puts the list back at its top.
func (m *Model) erase() {
	if m.filter.backspace() {
		m.resetScroll()
		m.refresh()
	}
}

// refresh recomputes what the query keeps, so the view only renders it and no
// key press searches the list twice.
func (m *Model) refresh() {
	m.matched = m.filter.matches(m.bindings)
}

// resetScroll puts the list back at its top, where a new query starts.
func (m *Model) resetScroll() {
	m.scrollOffset = 0
}

// View implements popup.Popup.
func (m *Model) View() string {
	return m.render()
}

// render renders the help popup content (without border - popup manager adds that).
func (m *Model) render() string {
	if m.Width() == 0 || m.Height() == 0 {
		return ""
	}

	content := m.buildContent()
	lines := strings.Split(content, "\n")

	// Calculate max width from ALL lines (not just visible) for consistent popup width
	maxWidth := 0
	for _, line := range lines {
		if w := lipgloss.Width(line); w > maxWidth {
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

	// Pad visible lines to max width for consistent popup sizing
	for i, line := range visibleLines {
		if w := lipgloss.Width(line); w < maxWidth {
			visibleLines[i] = line + render.EmptyLine(maxWidth-w)
		}
	}

	// Build content with title and footer
	footerStyle := styles.T().S().Subtle

	var result strings.Builder
	result.WriteString(m.buildTitle(maxWidth))
	result.WriteString("\n\n")
	result.WriteString(strings.Join(visibleLines, "\n"))
	result.WriteString("\n\n")
	result.WriteString(footerStyle.Render(m.buildFooter()))

	return result.String()
}

// buildTitle is the title line: "Help" on the left and, on the same line at
// the right of the content, what has been typed to narrow the list.
func (m Model) buildTitle(width int) string {
	title := styles.T().S().Title.Render("Help")
	query := m.filter.shown()
	if query == "" {
		return title
	}
	shown := styles.T().S().Subtle.Render("> " + query)
	gap := max(width-lipgloss.Width(title)-lipgloss.Width(shown), 1)
	return title + render.EmptyLine(gap) + shown
}

func (m Model) buildContent() string {
	bindings := m.matched
	if len(bindings) == 0 {
		return styles.T().S().Subtle.Render("No matches")
	}

	var sb strings.Builder

	t := styles.T()
	keyStyle := t.BaseStyle().Foreground(t.Primary).Bold(true)
	descStyle := t.S().Base
	headerStyle := t.BaseStyle().Foreground(t.Secondary).Bold(true)

	// Find max key width for alignment
	maxKeyWidth := 0
	for _, b := range bindings {
		keyStr := formatKeys(b.Keys)
		if len(keyStr) > maxKeyWidth {
			maxKeyWidth = len(keyStr)
		}
	}

	currentContext := ""
	for _, b := range bindings {
		// Add category header when context changes
		if b.Context != currentContext {
			if currentContext != "" {
				sb.WriteString("\n")
			}
			label := categoryLabels[b.Context]
			if label == "" {
				label = b.Context
			}
			sb.WriteString(headerStyle.Render(label))
			sb.WriteString("\n")
			sb.WriteString(render.Separator(maxKeyWidth + 15))
			sb.WriteString("\n")
			currentContext = b.Context
		}

		// Render key binding
		keyStr := formatKeys(b.Keys)
		sb.WriteString(keyStyle.Render(keyStr))
		sb.WriteString(render.EmptyLine(maxKeyWidth - len(keyStr) + 2))
		sb.WriteString(descStyle.Render(b.Description))
		sb.WriteString("\n")
	}

	return strings.TrimSuffix(sb.String(), "\n")
}

func (m Model) buildFooter() string {
	hints := []string{"type filters", "?/esc close"}
	switch {
	case m.searching():
		hints = []string{"backspace erases", "?/esc close"}
	case m.totalLines() > m.visibleHeight():
		hints = append([]string{"j/k scroll"}, hints...)
	}
	return strings.Join(hints, " · ")
}

func (m Model) visibleHeight() int {
	// Leave room for popup chrome (title, footer, borders, margins)
	return max(m.Height()-10, 5)
}

func (m Model) totalLines() int {
	content := m.buildContent()
	return strings.Count(content, "\n") + 1
}

func (m Model) maxScroll() int {
	total := m.totalLines()
	visible := m.visibleHeight()
	if total <= visible {
		return 0
	}
	return total - visible
}

// formatKeys formats key bindings for display, replacing "space" with "[space]".
func formatKeys(keys []string) string {
	formatted := make([]string, len(keys))
	for i, k := range keys {
		if k == "space" {
			formatted[i] = "[space]"
		} else {
			formatted[i] = k
		}
	}
	return strings.Join(formatted, ", ")
}
