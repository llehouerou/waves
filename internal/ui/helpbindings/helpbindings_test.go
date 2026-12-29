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

// The wheel turns the list one row at a time, as j and k do.

func TestHelpBindings_WheelScrollsDown(t *testing.T) {
	h := newTestHelpPopup([]string{"global", "playback", "navigator"})

	m, ok := h.Popup().(*Model)
	if !ok {
		t.Fatal("expected *Model")
	}
	before := m.scrollOffset

	h.SendMsg(tea.MouseWheelMsg{Button: tea.MouseWheelDown})
	h.SendMsg(tea.MouseWheelMsg{Button: tea.MouseWheelDown})

	if m.scrollOffset <= before {
		t.Errorf("scroll offset = %d after two notches down, want more than %d", m.scrollOffset, before)
	}
}

func TestHelpBindings_WheelScrollsUp(t *testing.T) {
	h := newTestHelpPopup([]string{"global", "playback", "navigator"})

	m, ok := h.Popup().(*Model)
	if !ok {
		t.Fatal("expected *Model")
	}
	for range 3 {
		h.SendMsg(tea.MouseWheelMsg{Button: tea.MouseWheelDown})
	}
	afterDown := m.scrollOffset

	h.SendMsg(tea.MouseWheelMsg{Button: tea.MouseWheelUp})

	if m.scrollOffset >= afterDown {
		t.Errorf("scroll offset = %d after a notch up, want less than %d", m.scrollOffset, afterDown)
	}
}

// At the top of the list the wheel up turns nothing, and at the bottom the
// wheel down turns nothing.
func TestHelpBindings_WheelStopsAtTheEndsOfTheList(t *testing.T) {
	h := newTestHelpPopup([]string{"global"})

	m, ok := h.Popup().(*Model)
	if !ok {
		t.Fatal("expected *Model")
	}
	for range 5 {
		h.SendMsg(tea.MouseWheelMsg{Button: tea.MouseWheelUp})
	}
	if m.scrollOffset != 0 {
		t.Errorf("scroll offset = %d, want 0 at the top", m.scrollOffset)
	}

	for range 200 {
		h.SendMsg(tea.MouseWheelMsg{Button: tea.MouseWheelDown})
	}
	if got := m.scrollOffset; got != m.maxScroll() {
		t.Errorf("scroll offset = %d, want %d at the bottom", got, m.maxScroll())
	}
}

// A click and a motion turn nothing.
func TestHelpBindings_MouseThatIsNotTheWheelDoesNothing(t *testing.T) {
	h := newTestHelpPopup([]string{"global", "playback", "navigator"})

	m, ok := h.Popup().(*Model)
	if !ok {
		t.Fatal("expected *Model")
	}
	for range 3 {
		h.SendMsg(tea.MouseWheelMsg{Button: tea.MouseWheelDown})
	}
	scrolled := m.scrollOffset

	h.AssertDrops(t, tea.MouseClickMsg{Button: tea.MouseLeft})
	h.AssertDrops(t, tea.MouseMotionMsg{})

	if m.scrollOffset != scrolled {
		t.Errorf("scroll offset = %d, want %d: a mouse that is not the wheel turns nothing", m.scrollOffset, scrolled)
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
