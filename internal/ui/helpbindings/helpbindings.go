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
	filtering    bool // from / to esc: whatever types goes to the query
	query        string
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
	m.filtering, m.query, m.scrollOffset = false, "", 0
}

// Init implements popup.Popup.
func (m *Model) Init() tea.Cmd {
	return nil
}

// Update implements popup.Popup.
func (m *Model) Update(msg tea.Msg) (popup.Popup, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.PasteMsg:
		if m.filtering {
			m.setQuery(m.query + ui.Printable(msg.Content))
		}

	case tea.KeyPressMsg:
		if m.filtering && msg.Text != "" {
			m.setQuery(m.query + ui.Printable(msg.Text))
			return m, nil
		}
		switch keymap.Canonical(msg) {
		case "up", "k":
			m.scroll(-1)
		case "down", "j":
			m.scroll(1)
		case "pgup":
			m.scroll(-m.visibleHeight())
		case "pgdown":
			m.scroll(m.visibleHeight())
		case "/":
			m.filtering = true
		case "backspace":
			if q := []rune(m.query); len(q) > 0 {
				m.setQuery(string(q[:len(q)-1]))
			}
		case "esc":
			if m.filtering {
				m.filtering = false
				m.setQuery("")
				return m, nil
			}
			fallthrough
		case "q", "?":
			return m, func() tea.Msg { return ActionMsg(Close{}) }
		}
	}
	return m, nil
}

// setQuery changes the query, which puts the list back at its top.
func (m *Model) setQuery(query string) {
	if query != m.query {
		m.query, m.scrollOffset = query, 0
	}
}

func (m *Model) scroll(rows int) {
	m.scrollOffset = min(max(m.scrollOffset+rows, 0), m.maxScroll())
}

// matching returns the bindings that hold every word of the query, whatever the
// case, in their description or their keys as shown.
func (m Model) matching() []keymap.Binding {
	words := strings.Fields(strings.ToLower(m.query))
	return slices.DeleteFunc(slices.Clone(m.bindings), func(b keymap.Binding) bool {
		text := strings.ToLower(formatKeys(b.Keys) + " " + b.Description)
		return slices.ContainsFunc(words, func(word string) bool { return !strings.Contains(text, word) })
	})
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

	// The box is sized by the full list, so that filtering does not move it.
	full := m.buildContent(m.bindings)
	rows := min(lipgloss.Height(full), m.visibleHeight())
	footer := "/ filter · ?/esc close"
	if lipgloss.Height(full) > rows {
		footer = "j/k scroll · " + footer
	}
	width := min(max(lipgloss.Width(full), lipgloss.Width(footer)), m.maxWidth())

	lines := strings.Split(m.buildContent(m.matching()), "\n")
	query := "" // the blank line under the title, while there is no filter
	if m.filtering {
		query = styles.T().S().Base.Render("> " + render.CutLeft(m.query, width-3) + "█")
		footer = "esc clear"
		if len(lines) > rows {
			footer = "↑/↓ scroll · " + footer
		}
	}

	visible := make([]string, rows)
	for i := range visible {
		if j := m.scrollOffset + i; j < len(lines) {
			visible[i] = lines[j]
		}
		visible[i] += render.EmptyLine(width - lipgloss.Width(visible[i]))
	}

	return strings.Join([]string{
		styles.T().S().Title.Render("Help"),
		query,
		strings.Join(visible, "\n"),
		"",
		styles.T().S().Subtle.Render(render.CutLeft(footer, width)),
	}, "\n")
}

// maxWidth is how wide a line can be on this screen.
func (m Model) maxWidth() int { return popup.TextWidth(m.Width() - 4) }

// buildContent lists bindings, its long lines wrapped on a narrow screen.
func (m Model) buildContent(bindings []keymap.Binding) string {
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
	for _, b := range m.bindings {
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
			sb.WriteString(render.Separator(min(maxKeyWidth+15, m.maxWidth())))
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

	return lipgloss.Wrap(strings.TrimSuffix(sb.String(), "\n"), m.maxWidth(), "")
}

func (m Model) visibleHeight() int {
	// Leave room for popup chrome (title, footer, borders, margins)
	return max(m.Height()-10, 5)
}

func (m Model) maxScroll() int {
	return max(lipgloss.Height(m.buildContent(m.matching()))-m.visibleHeight(), 0)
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
