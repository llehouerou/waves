package helpbindings

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/llehouerou/waves/internal/ui/action"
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

// Typing narrows the list to the bindings whose description matches, and the
// bindings that do not match leave the view.
func TestHelpBindings_TypingNarrowsTheList(t *testing.T) {
	h := newTestHelpPopup([]string{"global"})

	h.SendKey("quit")

	view := testutil.StripANSI(h.View())
	if !testutil.ContainsLine(view, "Quit application") {
		t.Errorf("view after typing quit has no Quit application:\n%s", view)
	}
	if testutil.ContainsLine(view, "Toggle queue panel") {
		t.Errorf("view after typing quit keeps Toggle queue panel:\n%s", view)
	}
}

// The keys of a binding are matched too, not only its description.
func TestHelpBindings_TypingMatchesTheKeysOfABinding(t *testing.T) {
	h := newTestHelpPopup([]string{"global"})

	h.SendKey("ctrl")

	view := testutil.StripANSI(h.View())
	if !testutil.ContainsLine(view, "Undo") {
		t.Errorf("view after typing ctrl has no Undo:\n%s", view)
	}
	if testutil.ContainsLine(view, "Toggle queue panel") {
		t.Errorf("view after typing ctrl keeps Toggle queue panel:\n%s", view)
	}
}

// Backspace erases the last character typed, and an empty query shows the whole
// list again.
func TestHelpBindings_BackspaceWidensTheListBack(t *testing.T) {
	h := newTestHelpPopup([]string{"global"})

	h.SendKey("quit")
	if testutil.ContainsLine(testutil.StripANSI(h.View()), "Toggle queue panel") {
		t.Error("the list is narrowed while quit is typed")
	}

	for range len("quit") {
		h.SendKey("backspace")
	}
	view := testutil.StripANSI(h.View())
	if !testutil.ContainsLine(view, "Toggle queue panel") {
		t.Errorf("view after erasing quit has no Toggle queue panel:\n%s", view)
	}
}

// One character is matched against the keys alone: no key of the global context
// has a v, so nothing is left although descriptions do.
func TestHelpBindings_SingleCharacterMatchesKeysOnly(t *testing.T) {
	h := newTestHelpPopup([]string{"global"})

	h.SendKey("v")

	view := testutil.StripANSI(h.View())
	if !testutil.ContainsLine(view, "No matches") {
		t.Errorf("view after typing v:\n%s\nwant no match on the keys alone", view)
	}
}

// One character finds the key it is on, whatever its description says.
func TestHelpBindings_SingleCharacterFindsTheKeyItIsOn(t *testing.T) {
	h := newTestHelpPopup([]string{"global"})

	h.SendKey("y")

	view := testutil.StripANSI(h.View())
	for _, want := range []string{"Redo", "Show lyrics"} {
		if !testutil.ContainsLine(view, want) {
			t.Errorf("view after typing y has no %s:\n%s", want, view)
		}
	}
	if testutil.ContainsLine(view, "Quit application") {
		t.Errorf("view after typing y keeps Quit application:\n%s", view)
	}
}

// Nothing matching leaves the list empty, and the popup says so.
func TestHelpBindings_TypingThatMatchesNothingSaysSo(t *testing.T) {
	h := newTestHelpPopup([]string{"global"})

	h.SendKey("zzzzqq")

	if err := h.AssertViewContains("No matches"); err != "" {
		t.Error(err)
	}
}

// A paste narrows the list as typed text does.
func TestHelpBindings_PasteNarrowsTheList(t *testing.T) {
	h := newTestHelpPopup([]string{"global"})

	h.SendMsg(tea.PasteMsg{Content: "quit"})

	view := testutil.StripANSI(h.View())
	if !testutil.ContainsLine(view, "Quit application") {
		t.Errorf("view after pasting quit has no Quit application:\n%s", view)
	}
}

// Typing starts the list at its top again.
func TestHelpBindings_TypingStartsTheListAtItsTop(t *testing.T) {
	h := newTestHelpPopup([]string{"global", "playback", "navigator"})
	m, ok := h.Popup().(*Model)
	if !ok {
		t.Fatal("expected *Model")
	}

	for range 3 {
		h.SendDown()
	}
	if m.scrollOffset == 0 {
		t.Fatal("the list did not turn down, so the reset cannot be seen")
	}

	h.SendKey("quit")

	if m.scrollOffset != 0 {
		t.Errorf("scroll offset = %d after typing, want 0", m.scrollOffset)
	}
}

// j and k turn the list while nothing is typed, and type once something is.
func TestHelpBindings_JAndKTurnTheListOnlyWhileNothingIsTyped(t *testing.T) {
	h := newTestHelpPopup([]string{"global", "playback", "navigator", "library", "albumview", "queue", "playlist"})
	m, ok := h.Popup().(*Model)
	if !ok {
		t.Fatal("expected *Model")
	}

	before := m.scrollOffset
	h.SendKey("j")
	if m.scrollOffset <= before {
		t.Errorf("scroll offset = %d after j, want more than %d", m.scrollOffset, before)
	}
	turned := m.scrollOffset

	h.SendKey("k")
	if m.scrollOffset >= turned {
		t.Errorf("scroll offset = %d after k, want less than %d", m.scrollOffset, turned)
	}

	h.SendKey("ctrl") // typing starts, and the keys type from then on
	typed := m.scrollOffset
	h.SendKey("j")
	if m.scrollOffset != typed {
		t.Errorf("scroll offset = %d after j while typing, want it to stay %d", m.scrollOffset, typed)
	}
	line := testutil.FindLine(testutil.StripANSI(h.View()), "Help")
	if !strings.Contains(line, "> ctrlj") {
		t.Errorf("title line = %q, want it to show > ctrlj", line)
	}
}

// q types once something is typed, so it no longer closes the popup.
func TestHelpBindings_TypingTakesQFromTheClose(t *testing.T) {
	h := newTestHelpPopup([]string{"global"})

	h.SendKey("u") // typing starts, and q types from then on
	h.SendKey("q")

	if cmd := h.LastCommand(); cmd != nil {
		t.Error("typing q while searching closes the popup, want it to stay open")
	}
	line := testutil.FindLine(testutil.StripANSI(h.View()), "Help")
	if !strings.Contains(line, "> uq") {
		t.Errorf("title line = %q, want it to show > uq", line)
	}
}

// Escape and ? close the popup while a query is typed.
func TestHelpBindings_ExitKeysCloseWhileTyping(t *testing.T) {
	h := newTestHelpPopup([]string{"global"})

	h.SendKey("quit")
	h.SendEscape()

	assertClosed(t, h)

	h2 := newTestHelpPopup([]string{"global"})

	h2.SendKey("quit")
	h2.SendKey("?")

	assertClosed(t, h2)
}

// Setting new contexts clears what was typed and shows the whole list again.
func TestHelpBindings_SetContextsClearsTheQuery(t *testing.T) {
	m := New()
	m.SetContexts([]string{"global", "playback"}, nil)
	m.SetSize(80, 100)
	h := testutil.NewPopupHarness(&m)

	h.SendKey("quit")
	m.SetContexts([]string{"global"}, nil)

	view := testutil.StripANSI(h.View())
	if !testutil.ContainsLine(view, "Toggle queue panel") {
		t.Errorf("view after SetContexts has no Toggle queue panel:\n%s", view)
	}
}

// The query is shown at the right of the title line, on the same line as Help.
func TestHelpBindings_ViewShowsTheQueryBesideTheTitle(t *testing.T) {
	h := newTestHelpPopup([]string{"global"})

	h.SendKey("quit")

	line := testutil.FindLine(testutil.StripANSI(h.View()), "Help")
	if line == "" {
		t.Fatal("no title line in the view")
	}
	if !strings.Contains(line, "> quit") {
		t.Errorf("title line = %q, want it to show > quit", line)
	}
}

// A long query is cut to ten characters, the newest kept and the older ones cut.
func TestHelpBindings_ViewCutsALongQueryToTenCharacters(t *testing.T) {
	h := newTestHelpPopup([]string{"global"})

	h.SendKey("abcdefghijk")

	line := testutil.FindLine(testutil.StripANSI(h.View()), "Help")
	if line == "" {
		t.Fatal("no title line in the view")
	}
	if !strings.Contains(line, "> \u2026cdefghijk") {
		t.Errorf("title line = %q, want it to show > \u2026cdefghijk", line)
	}
	if strings.Contains(line, "abc") {
		t.Errorf("title line = %q, want the older characters cut away", line)
	}
}

// The footer tells that typing narrows the list.
func TestHelpBindings_ViewHintsTheFilter(t *testing.T) {
	h := newTestHelpPopup([]string{"global"})

	if err := h.AssertViewContains("type filters"); err != "" {
		t.Error(err)
	}
}

// While something is typed the footer tells that backspace erases, and drops
// the hints of the keys that no longer work.
func TestHelpBindings_ViewHintsTheErasingWhileTyping(t *testing.T) {
	h := newTestHelpPopup([]string{"global"})

	h.SendKey("quit")

	if err := h.AssertViewContains("backspace erases"); err != "" {
		t.Error(err)
	}
	if err := h.AssertViewNotContains("type filters"); err != "" {
		t.Error(err)
	}
}
