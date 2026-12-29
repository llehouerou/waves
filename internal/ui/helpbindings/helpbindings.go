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
	m.scrollOffset = 0
}

// Init implements popup.Popup.
func (m *Model) Init() tea.Cmd {
	return nil
}

// Update implements popup.Popup. The wheel turns the list one row at a time,
// as j and k do.
func (m *Model) Update(msg tea.Msg) (popup.Popup, tea.Cmd) {
	if mouse, ok := msg.(tea.MouseMsg); ok {
		switch popup.WheelStep(mouse) {
		case popup.WheelUp:
			m.scrollBy(popup.WheelUp)
		case popup.WheelDown:
			m.scrollBy(popup.WheelDown)
		}
		return m, nil
	}

	keyMsg, ok := msg.(tea.KeyPressMsg)
	if !ok {
		return m, nil
	}

	key := keymap.Canonical(keyMsg)
	switch key {
	case "?", "esc", "q":
		return m, func() tea.Msg { return ActionMsg(Close{}) }
	case "j", "down":
		m.scrollBy(1)
	case "k", "up":
		m.scrollBy(-1)
	}
	return m, nil
}

// scrollBy turns the list down for a positive count of rows and up for a
// negative one, stopping at the ends of the list.
func (m *Model) scrollBy(rows int) {
	m.scrollOffset = min(max(m.scrollOffset+rows, 0), m.maxScroll())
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
	titleStyle := styles.T().S().Title
	footerStyle := styles.T().S().Subtle

	var result strings.Builder
	result.WriteString(titleStyle.Render("Help"))
	result.WriteString("\n\n")
	result.WriteString(strings.Join(visibleLines, "\n"))
	result.WriteString("\n\n")
	result.WriteString(footerStyle.Render(m.buildFooter()))

	return result.String()
}

func (m Model) buildContent() string {
	var sb strings.Builder

	t := styles.T()
	keyStyle := t.BaseStyle().Foreground(t.Primary).Bold(true)
	descStyle := t.S().Base
	headerStyle := t.BaseStyle().Foreground(t.Secondary).Bold(true)

	// Find max key width for alignment
	maxKeyWidth := 0
	for _, b := range m.bindings {
		keyStr := formatKeys(b.Keys)
		if len(keyStr) > maxKeyWidth {
			maxKeyWidth = len(keyStr)
		}
	}

	currentContext := ""
	for _, b := range m.bindings {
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
	totalLines := m.totalLines()
	visibleHeight := m.visibleHeight()

	if totalLines <= visibleHeight {
		return "?/esc close"
	}

	return "j/k scroll · ?/esc close"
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
