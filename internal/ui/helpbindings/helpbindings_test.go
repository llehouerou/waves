package helpbindings

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/llehouerou/waves/internal/ui/action"
	"github.com/llehouerou/waves/internal/ui/popup"
	"github.com/llehouerou/waves/internal/ui/testutil"
)

func newTestHelpPopup(contexts []string) *testutil.PopupHarness {
	m := New()
	m.SetContexts(contexts, nil)
	m.SetSize(80, 24)
	return testutil.NewPopupHarness(&m)
}

func assertClosed(t *testing.T, h *testutil.PopupHarness) {
	t.Helper()
	cmd := h.LastCommand()
	if cmd == nil {
		t.Fatal("expected command, got nil")
	}
	msg := testutil.ExecuteCmd(cmd)
	actionMsg, ok := msg.(action.Msg)
	if !ok {
		t.Fatalf("expected action.Msg, got %T", msg)
	}
	if _, ok := actionMsg.Action.(Close); !ok {
		t.Fatalf("expected Close, got %T", actionMsg.Action)
	}
}

// Close tests

func TestHelpBindings_CloseWithEscape(t *testing.T) {
	h := newTestHelpPopup([]string{"global"})

	h.SendEscape()

	assertClosed(t, h)
}

func TestHelpBindings_CloseWithQ(t *testing.T) {
	h := newTestHelpPopup([]string{"global"})

	h.SendKey("q")

	assertClosed(t, h)
}

// "й" is on the key of "q" on a Russian keyboard.
func TestHelpBindings_CloseWithRussianQ(t *testing.T) {
	h := newTestHelpPopup([]string{"global"})

	h.SendKey("й")

	assertClosed(t, h)
}

func TestHelpBindings_CloseWithQuestionMark(t *testing.T) {
	h := newTestHelpPopup([]string{"global"})

	h.SendKey("?")

	assertClosed(t, h)
}

// Scroll tests

func TestHelpBindings_ScrollDown(t *testing.T) {
	// Use multiple contexts to ensure enough content to scroll
	h := newTestHelpPopup([]string{"global", "playback", "navigator"})

	// Get the popup to check scroll offset
	m, ok := h.Popup().(*Model)
	if !ok {
		t.Fatal("expected *Model")
	}
	initialOffset := m.scrollOffset

	h.SendDown()
	h.SendDown()

	if m.scrollOffset <= initialOffset {
		t.Error("scroll offset should increase after scrolling down")
	}
}

func TestHelpBindings_ScrollDownWithJ(t *testing.T) {
	h := newTestHelpPopup([]string{"global", "playback", "navigator"})

	m, ok := h.Popup().(*Model)
	if !ok {
		t.Fatal("expected *Model")
	}
	initialOffset := m.scrollOffset

	h.SendKey("j")
	h.SendKey("j")

	if m.scrollOffset <= initialOffset {
		t.Error("scroll offset should increase after pressing j")
	}
}

func TestHelpBindings_ScrollUp(t *testing.T) {
	h := newTestHelpPopup([]string{"global", "playback", "navigator"})

	m, ok := h.Popup().(*Model)
	if !ok {
		t.Fatal("expected *Model")
	}

	// First scroll down
	h.SendDown()
	h.SendDown()
	h.SendDown()
	afterDown := m.scrollOffset

	// Then scroll up
	h.SendUp()

	if m.scrollOffset >= afterDown {
		t.Error("scroll offset should decrease after scrolling up")
	}
}

func TestHelpBindings_ScrollUpWithK(t *testing.T) {
	h := newTestHelpPopup([]string{"global", "playback", "navigator"})

	m, ok := h.Popup().(*Model)
	if !ok {
		t.Fatal("expected *Model")
	}

	// First scroll down
	h.SendKey("j")
	h.SendKey("j")
	h.SendKey("j")
	afterDown := m.scrollOffset

	// Then scroll up with k
	h.SendKey("k")

	if m.scrollOffset >= afterDown {
		t.Error("scroll offset should decrease after pressing k")
	}
}

func TestHelpBindings_ScrollUpAtTopDoesNothing(t *testing.T) {
	h := newTestHelpPopup([]string{"global"})

	m, ok := h.Popup().(*Model)
	if !ok {
		t.Fatal("expected *Model")
	}

	// Try to scroll up at top
	h.SendUp()
	h.SendUp()

	if m.scrollOffset != 0 {
		t.Errorf("scroll offset = %d, want 0 when at top", m.scrollOffset)
	}
}

// View tests

func TestHelpBindings_ViewShowsTitle(t *testing.T) {
	h := newTestHelpPopup([]string{"global"})

	if err := h.AssertViewContains("Help"); err != "" {
		t.Error(err)
	}
}

func TestHelpBindings_ViewShowsCloseHint(t *testing.T) {
	h := newTestHelpPopup([]string{"global"})

	if err := h.AssertViewContains("close"); err != "" {
		t.Error(err)
	}
}

func TestHelpBindings_ViewShowsCategoryHeader(t *testing.T) {
	h := newTestHelpPopup([]string{"playback"})

	if err := h.AssertViewContains("Playback"); err != "" {
		t.Error(err)
	}
}

func TestHelpBindings_ViewShowsMultipleCategories(t *testing.T) {
	// Use a larger size to fit both categories
	m := New()
	m.SetContexts([]string{"global", "playback"}, nil)
	m.SetSize(80, 100) // Large enough to show all content
	h := testutil.NewPopupHarness(&m)

	if err := h.AssertViewContains("Global"); err != "" {
		t.Error(err)
	}
	if err := h.AssertViewContains("Playback"); err != "" {
		t.Error(err)
	}
}

func TestHelpBindings_EmptyViewWhenNoSize(t *testing.T) {
	m := New()
	m.SetContexts([]string{"global"}, nil)
	// Don't set size
	h := testutil.NewPopupHarness(&m)

	if h.View() != "" {
		t.Errorf("view = %q, want empty when no size", h.View())
	}
}

// SetContexts tests

func TestHelpBindings_SetContextsResetsScroll(t *testing.T) {
	m := New()
	m.SetContexts([]string{"global", "playback", "navigator"}, nil)
	m.SetSize(80, 24)
	h := testutil.NewPopupHarness(&m)

	// Scroll down
	h.SendDown()
	h.SendDown()

	if m.scrollOffset == 0 {
		t.Skip("could not scroll down, skipping reset test")
	}

	// Set new contexts - should reset scroll
	m.SetContexts([]string{"global"}, nil)

	if m.scrollOffset != 0 {
		t.Errorf("scroll offset = %d after SetContexts, want 0", m.scrollOffset)
	}
}

func TestHelpBindings_SetContextsRespectsCategoryOrder(t *testing.T) {
	m := New()
	// Set contexts in non-standard order
	m.SetContexts([]string{"playback", "global"}, nil)
	m.SetSize(80, 100) // Large enough to show all content
	h := testutil.NewPopupHarness(&m)

	view := h.View()

	// Global should appear before Playback (categoryOrder defines the order)
	globalIdx := findSubstringIndex(view, "Global")
	playbackIdx := findSubstringIndex(view, "Playback")

	if globalIdx == -1 || playbackIdx == -1 {
		t.Skip("could not find categories in view")
	}

	if globalIdx > playbackIdx {
		t.Error("Global should appear before Playback regardless of SetContexts order")
	}
}

// Helper to find substring index
func findSubstringIndex(s, substr string) int {
	for i := 0; i <= len(s)-len(substr); i++ {
		if s[i:i+len(substr)] == substr {
			return i
		}
	}
	return -1
}

func TestHelpBindings_GlobalSectionShowsCtrlYForRedo(t *testing.T) {
	m := New()
	m.SetContexts([]string{"global"}, nil)
	m.SetSize(80, 100)
	h := testutil.NewPopupHarness(&m)

	line := testutil.FindLine(testutil.StripANSI(h.View()), "Redo")
	if line == "" {
		t.Fatal("no Redo line in the global section")
	}
	if !strings.Contains(line, "ctrl+y") {
		t.Errorf("Redo line = %q, want it to show ctrl+y", line)
	}
}

// With the queue focused, the help lists the key that keeps only the selection.
func TestHelpBindings_QueueShowsKeepOnlySelected(t *testing.T) {
	m := New()
	m.SetContexts([]string{"queue"}, nil)
	m.SetSize(80, 100)
	h := testutil.NewPopupHarness(&m)

	line := testutil.FindLine(testutil.StripANSI(h.View()), "Keep only selected")
	if line == "" {
		t.Fatal("queue help has no line for keeping only the selection")
	}
	if fields := strings.Fields(line); fields[0] != "D" {
		t.Errorf("keep only selected line = %q, want key D", line)
	}
}

// Filter tests

var filterContexts = []string{"global", "playback", "navigator", "library", "queue"}

// typeKeys sends one key press per character of text, as a keyboard does, and
// fails if one of them asks for anything: a close would hand the rest to the app.
func typeKeys(t *testing.T, h *testutil.PopupHarness, text string) {
	t.Helper()
	for _, r := range text {
		key := string(r)
		if r == ' ' {
			key = "space"
		}
		if cmd := h.SendKey(key); cmd != nil {
			t.Fatalf("typing %q: %q emitted %#v", text, key, cmd())
		}
	}
}

// filterHelp is a popup tall enough for every binding, filtered by query.
func filterHelp(t *testing.T, query string) *testutil.PopupHarness {
	t.Helper()
	h := newTestHelpPopup(filterContexts)
	h.SetSize(80, 200)
	typeKeys(t, h, "/"+query)
	return h
}

// queryLine is the line under the title.
func queryLine(h *testutil.PopupHarness) string {
	return strings.TrimSpace(strings.Split(testutil.StripANSI(h.View()), "\n")[1])
}

// footerLine is the last line of the view.
func footerLine(h *testutil.PopupHarness) string {
	lines := strings.Split(testutil.StripANSI(h.View()), "\n")
	return strings.TrimSpace(lines[len(lines)-1])
}

func assertLists(t *testing.T, h *testutil.PopupHarness, listed, left []string) {
	t.Helper()
	view := testutil.StripANSI(h.View())
	for _, s := range listed {
		if !testutil.ContainsLine(view, s) {
			t.Errorf("view has no %q:\n%s", s, view)
		}
	}
	for _, s := range left {
		if testutil.ContainsLine(view, s) {
			t.Errorf("view keeps %q:\n%s", s, view)
		}
	}
}

func TestHelpBindings_SlashStartsTheFilter(t *testing.T) {
	h := filterHelp(t, "")

	if got := queryLine(h); got != "> █" {
		t.Errorf("line under the title = %q, want an empty query", got)
	}
	assertLists(t, h, []string{"Quit application", "Toggle queue panel"}, nil)
}

func TestHelpBindings_EveryPrintableKeyTypes(t *testing.T) {
	// q, j, k, ?, / and space are commands outside the filter; the Cyrillic
	// letters are those of q, j and k on a Russian keyboard.
	for _, text := range []string{"queue", "jump", "kq?/ j", "йол"} {
		h := filterHelp(t, text)

		if got, want := queryLine(h), "> "+text+"█"; got != want {
			t.Errorf("typing %q: query line = %q, want %q", text, got, want)
		}
	}
	assertLists(t, filterHelp(t, "queue"), []string{"Toggle queue panel"}, []string{"Quit application"})
}

func TestHelpBindings_EscClearsTheFilterThenCloses(t *testing.T) {
	for _, query := range []string{"", "quit"} {
		h := filterHelp(t, query)

		if cmd := h.SendEscape(); cmd != nil {
			t.Fatalf("first esc with query %q emitted %#v", query, cmd())
		}
		if got := queryLine(h); got != "" {
			t.Errorf("query line after esc = %q, want none", got)
		}
		assertLists(t, h, []string{"Quit application", "Toggle queue panel"}, nil)
		h.SendEscape()
		assertClosed(t, h)
	}
}

func TestHelpBindings_KeysThatTypeNothingChangeNothingWhileFiltering(t *testing.T) {
	h := filterHelp(t, "quit")

	for _, key := range []string{"enter", "tab", "ctrl+c", "f1"} {
		h.AssertDrops(t, testutil.Key(key))
	}
}

func TestHelpBindings_PasteAddsToTheFilter(t *testing.T) {
	h := newTestHelpPopup(filterContexts)
	h.AssertDrops(t, tea.PasteMsg{Content: "quit"})

	h = filterHelp(t, "next")
	h.SendMsg(tea.PasteMsg{Content: "\n track\n"})

	if got := queryLine(h); got != "> next track█" {
		t.Errorf("query line = %q, want > next track█", got)
	}
	assertLists(t, h, []string{"Next track"}, []string{"Quit application"})
}

func TestHelpBindings_BackspaceErasesOneCharacter(t *testing.T) {
	h := filterHelp(t, "quité")
	assertLists(t, h, []string{"No matches"}, nil)

	h.SendKey("backspace")
	if got := queryLine(h); got != "> quit█" {
		t.Errorf("query line = %q, want > quit█", got)
	}
	assertLists(t, h, []string{"Quit application"}, []string{"Toggle queue panel"})

	for range len("quit") + 1 {
		h.SendKey("backspace")
	}
	if got := queryLine(h); got != "> █" {
		t.Errorf("query line = %q, want an empty query, still filtering", got)
	}
	assertLists(t, h, []string{"Toggle queue panel"}, nil)
}

func TestHelpBindings_FilterMatchesEveryWord(t *testing.T) {
	for query, want := range map[string]struct{ listed, left []string }{
		"track next": {[]string{"Next track"}, []string{"Previous track"}},
		"QUIT":       {[]string{"Quit application", "Global"}, []string{"Toggle queue panel", "Playback"}},
		"ctrl":       {[]string{"Undo"}, []string{"Toggle queue panel"}},
		"f n":        {[]string{"New releases"}, []string{"Quit application"}},
		"new":        {[]string{"New releases"}, []string{"Next track"}},
		"zzz":        {[]string{"No matches"}, []string{"Global", "Playback"}},
	} {
		t.Run(query, func(t *testing.T) {
			assertLists(t, filterHelp(t, query), want.listed, want.left)
		})
	}
}

func TestHelpBindings_FilterKeepsTheOrderOfTheCategories(t *testing.T) {
	view := testutil.StripANSI(filterHelp(t, "track").View())

	playback, library := strings.Index(view, "Playback"), strings.Index(view, "Library")
	if playback < 0 || library < playback {
		t.Errorf("want Playback above Library:\n%s", view)
	}
}

func TestHelpBindings_FilteredListScrolls(t *testing.T) {
	h := newTestHelpPopup(filterContexts)
	typeKeys(t, h, "/e")
	top := h.View()

	for _, keys := range [][2]string{{"down", "up"}, {"pgdown", "pgup"}} {
		h.SendKey(keys[0])
		if h.View() == top {
			t.Errorf("%s does not scroll the filtered list", keys[0])
		}
		h.SendKey(keys[1])
		if h.View() != top {
			t.Errorf("%s does not scroll back", keys[1])
		}
	}

	// The end stops the list: one press up moves it again.
	for range 20 {
		h.SendKey("pgdown")
	}
	bottom := h.View()
	assertLists(t, h, []string{"Export to a device or a folder"}, nil)
	h.SendUp()
	if h.View() == bottom {
		t.Error("up does nothing at the end of the list")
	}
}

func TestHelpBindings_AChangeOfTheQueryPutsTheListAtItsTop(t *testing.T) {
	for name, change := range map[string]tea.Msg{
		"type":      testutil.Key("space"),
		"backspace": testutil.Key("backspace"),
		"paste":     tea.PasteMsg{Content: " "},
	} {
		t.Run(name, func(t *testing.T) {
			h := newTestHelpPopup(filterContexts)
			typeKeys(t, h, "/e ")
			top := testutil.StripANSI(h.View())
			h.SendKey("pgdown")

			h.SendMsg(change)

			// The list under the query line: a space more or less matches the same.
			got := testutil.StripANSI(h.View())
			if a, b := strings.SplitN(got, "\n", 3)[2], strings.SplitN(top, "\n", 3)[2]; a != b {
				t.Errorf("list is not at its top:\n%s\nwant:\n%s", a, b)
			}
		})
	}
}

// boxSize is the columns and rows of the box the popup manager draws around view.
func boxSize(view string, width, height int) (cols, rows int) {
	box := testutil.StripANSI(popup.RenderBordered(view, width, height, popup.SizeAuto))
	for line := range strings.SplitSeq(box, "\n") {
		if s := strings.TrimSpace(line); s != "" {
			cols = max(cols, lipgloss.Width(s))
			rows++
		}
	}
	return cols, rows
}

func TestHelpBindings_BoxKeepsItsSizeWhileFiltering(t *testing.T) {
	for _, size := range [][2]int{{120, 200}, {80, 24}, {80, 14}, {50, 24}, {30, 10}} {
		width, height := size[0], size[1]
		h := newTestHelpPopup(filterContexts)
		h.SetSize(width, height)
		cols, rows := boxSize(h.View(), width, height)

		for key := range strings.SplitSeq("/volume"+strings.Repeat("z", 100), "") {
			h.SendKey(key)
			if c, r := boxSize(h.View(), width, height); c != cols || r != rows {
				t.Fatalf("%dx%d, query %q: box = %dx%d, want %dx%d", width, height, queryLine(h), c, r, cols, rows)
			}
		}
	}
}

func TestHelpBindings_LongQueryShowsItsEnd(t *testing.T) {
	h := newTestHelpPopup(filterContexts)
	h.SetSize(50, 24)

	typeKeys(t, h, "/start"+strings.Repeat("z", 100)+"end")

	got := queryLine(h)
	if !strings.HasPrefix(got, "> ...z") || !strings.HasSuffix(got, "zend█") {
		t.Errorf("query line = %q, want its start cut and its end shown", got)
	}
	if w := lipgloss.Width(got); w != popup.TextWidth(50-4) {
		t.Errorf("query line is %d columns wide, want the %d of the box", w, popup.TextWidth(50-4))
	}
}

func TestHelpBindings_Footer(t *testing.T) {
	for _, c := range []struct {
		height int
		keys   string
		want   string
	}{
		{24, "", "j/k scroll · / filter · ?/esc close"},
		{200, "", "/ filter · ?/esc close"},
		{24, "/", "↑/↓ scroll · esc clear"},
		{24, "/quit", "esc clear"},
		{200, "/", "esc clear"},
	} {
		h := newTestHelpPopup(filterContexts)
		h.SetSize(80, c.height)
		typeKeys(t, h, c.keys)

		if got := footerLine(h); got != c.want {
			t.Errorf("height %d after %q: footer = %q, want %q", c.height, c.keys, got, c.want)
		}
	}
}

func TestHelpBindings_SetContextsClearsTheFilter(t *testing.T) {
	h := filterHelp(t, "quit")
	m, ok := h.Popup().(*Model)
	if !ok {
		t.Fatal("expected *Model")
	}

	m.SetContexts([]string{"global"}, nil)

	if got := queryLine(h); got != "" {
		t.Errorf("query line = %q, want none", got)
	}
	assertLists(t, h, []string{"Toggle queue panel"}, nil)
	h.SendKey("q")
	assertClosed(t, h)
}

// A narrow screen wraps the long lines, filtered or not: nothing is cut.
func TestHelpBindings_NarrowScreenShowsWholeDescriptions(t *testing.T) {
	m := New()
	m.SetContexts([]string{"playback"}, nil)
	m.SetSize(40, 100)
	h := testutil.NewPopupHarness(&m)

	for _, query := range []string{"", "/repeat"} {
		typeKeys(t, h, query)
		text := strings.Join(strings.Fields(testutil.StripANSI(h.View())), " ")
		if !strings.Contains(text, "Cycle repeat (off/all/one/radio)") {
			t.Errorf("after %q, the description is cut:\n%s", query, testutil.StripANSI(h.View()))
		}
		if query == "" && !strings.Contains(text, "esc close") {
			t.Errorf("the footer does not say how to close:\n%s", text)
		}
	}
}
