package retag

import (
	"regexp"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/llehouerou/waves/internal/ui/testutil"
)

// === The tag preview in a short terminal (issue #316) ===

// The popup manager sizes the retag popup of an 80x24 terminal 64x16, and
// lets it grow to 24 rows; that of a 120x40 terminal 96x28, up to 40 rows.
func sizeFor(m *Model, terminalWidth, terminalHeight int) {
	m.SetSize(terminalWidth*80/100, terminalHeight*70/100)
	m.SetMaxHeight(terminalHeight)
}

var tagRange = regexp.MustCompile(`\((\d+)-(\d+) of 19\)`)

// tagsShown is the range of tags the tag preview says it shows, "" when it
// says none.
func tagsShown(h *testutil.PopupHarness) string {
	return tagRange.FindString(testutil.StripANSI(h.View()))
}

// showsTag reports whether the tag preview lists the tag named field.
func showsTag(h *testutil.PopupHarness, field string) bool {
	for line := range strings.SplitSeq(testutil.StripANSI(h.View()), "\n") {
		if strings.HasPrefix(line, field+"  ") {
			return true
		}
	}
	return false
}

func TestRetag_TagPreviewScrollsItsTagsInAShortTerminal(t *testing.T) {
	h, m, _ := previewingPopup(t)
	sizeFor(m, 80, 24)

	assertView(t, h, "[Enter] Retag")
	if rows := testutil.BoxRows(h.View(), m.Width(), m.Height()); rows > 24 {
		t.Errorf("box of %d rows, want at most 24", rows)
	}
	r := tagsShown(h)
	line := testutil.FindLine(testutil.StripANSI(h.View()), r)
	if !strings.HasPrefix(r, "(1-") || !strings.Contains(line, "[j/k ctrl+d/u g/G] Scroll") {
		t.Fatalf("range line %q, want the first tags and the scroll keys", line)
	}
	if !showsTag(h, "Artist") || showsTag(h, "MB Group ID") {
		t.Error("the first page does not show Artist alone")
	}

	h.SendKey("j")
	if got := tagsShown(h); !strings.HasPrefix(got, "(2-") {
		t.Errorf("j: %q, want from tag 2", got)
	}
	h.SendKey("up")
	if got := tagsShown(h); got != r {
		t.Errorf("up: %q, want %q", got, r)
	}
	h.SendKey("ctrl+d")
	if got := tagsShown(h); got == r {
		t.Error("ctrl+d did not scroll")
	}
	h.SendKey("ctrl+u")
	h.SendKey("G")
	if !showsTag(h, "MB Group ID") || !strings.HasSuffix(tagsShown(h), "-19 of 19)") {
		t.Errorf("G: %q, want the last tag", tagsShown(h))
	}
	assertView(t, h, "[Enter] Retag")
	h.SendKey("home")
	if !showsTag(h, "Artist") {
		t.Error("home: the first tag is not shown")
	}
	h.SendKey("end")
	h.SendKey("g")
	if !showsTag(h, "Artist") {
		t.Error("g: the first tag is not shown")
	}
	if len(h.Commands()) != 0 || m.state != StateTagPreview {
		t.Errorf("scrolling: state %d, %d commands", m.state, len(h.Commands()))
	}
}

func TestRetag_TagPreviewWaitingForItsCoverKeepsItsHelpLine(t *testing.T) {
	h, m, _, _ := previewingReleaseOn(t, fakeMB{covers: trustCovers()})
	sizeFor(m, 80, 24)
	assertView(t, h, "Waiting for cover art...")
	if tagsShown(h) == "" {
		t.Error("no range")
	}
}

func TestRetag_TagPreviewInATallTerminalShowsEveryTag(t *testing.T) {
	h, m, _ := previewingPopup(t)
	sizeFor(m, 120, 40)
	if r := tagsShown(h); r != "" {
		t.Errorf("range %q, want every tag", r)
	}
	for _, field := range []string{"Artist", "Genre", "MB Group ID"} {
		if !showsTag(h, field) {
			t.Errorf("%s is not shown", field)
		}
	}
	assertView(t, h, "[Enter] Retag")
}

// A new release previewed shows its tags from the first.
func TestRetag_ReleasePickedBackShowsItsTagsFromTheFirst(t *testing.T) {
	h, m, _, cover := previewingReleaseOn(t, fakeMB{covers: trustCovers()})
	h.ExecuteAndSend(cover)
	sizeFor(m, 80, 24)
	h.SendKey("G")
	listReleases(t, h, m)
	h.ExecuteAndSend(pickOther(t, h, m))
	if !showsTag(h, "Artist") {
		t.Errorf("the preview of other starts at %q", tagsShown(h))
	}
}

// The scroll keys belong to the tag preview: in the lists, j/k move the
// cursor as before, and the others do nothing.
func TestRetag_ScrollKeysDoNothingInTheLists(t *testing.T) {
	h, m := listingPopup(t, mixedGroups()...)
	sizeFor(m, 80, 24)
	before := m.releaseGroupCursor.Pos()
	h.SendKey("j")
	if m.releaseGroupCursor.Pos() != before+1 {
		t.Errorf("j: cursor at %d, want %d", m.releaseGroupCursor.Pos(), before+1)
	}
	h.SendKey("k")
	view := h.View()
	for _, key := range []string{"ctrl+d", "ctrl+u", "home", "end"} {
		h.SendKey(key)
	}
	h.SendKey("g")
	h.SendKey("G")
	if h.View() != view || m.releaseGroupCursor.Pos() != before || m.state != StateReleaseGroupResults {
		t.Errorf("the scroll keys changed the list: cursor %d, state %d", m.releaseGroupCursor.Pos(), m.state)
	}
	if len(h.Commands()) != 0 {
		t.Errorf("the scroll keys started %d commands", len(h.Commands()))
	}
}

// The wheel turns what the popup shows one row at a time, as up and down do:
// the tags of the tag preview, the cursor of a list. A click turns nothing.
func TestRetag_WheelTurnsTheTagPreviewAndTheLists(t *testing.T) {
	h, m, _ := previewingPopup(t)
	sizeFor(m, 80, 24)
	first := tagsShown(h)

	h.SendMsg(tea.MouseWheelMsg{Button: tea.MouseWheelDown})
	if got := tagsShown(h); !strings.HasPrefix(got, "(2-") {
		t.Errorf("wheel down: %q, want from tag 2", got)
	}
	h.SendMsg(tea.MouseWheelMsg{Button: tea.MouseWheelUp})
	if got := tagsShown(h); got != first {
		t.Errorf("wheel up: %q, want %q", got, first)
	}
	h.AssertDrops(t, tea.MouseClickMsg{Button: tea.MouseLeft})
	if len(h.Commands()) != 0 || m.state != StateTagPreview {
		t.Errorf("the wheel: state %d, %d commands", m.state, len(h.Commands()))
	}

	hl, hm := listingPopup(t, mixedGroups()...)
	sizeFor(hm, 80, 24)
	before := hm.releaseGroupCursor.Pos()

	hl.SendMsg(tea.MouseWheelMsg{Button: tea.MouseWheelDown})
	if hm.releaseGroupCursor.Pos() != before+1 {
		t.Errorf("wheel down in the list: cursor at %d, want %d", hm.releaseGroupCursor.Pos(), before+1)
	}
	hl.SendMsg(tea.MouseWheelMsg{Button: tea.MouseWheelUp})
	if hm.releaseGroupCursor.Pos() != before {
		t.Errorf("wheel up in the list: cursor at %d, want %d", hm.releaseGroupCursor.Pos(), before)
	}
}

// A query being typed takes the wheel: the cursor of the list stays where it
// was, as it does for j and k.
func TestRetag_WheelWhileAQueryIsTypedTakesNothing(t *testing.T) {
	h, m := listingPopup(t, mixedGroups()...)
	sizeFor(m, 80, 24)

	h.SendKey("/")
	h.ClearCommands()
	before := m.releaseGroupCursor.Pos()

	h.SendMsg(tea.MouseWheelMsg{Button: tea.MouseWheelDown})

	if !m.searchMode {
		t.Error("the wheel leaves the query being typed")
	}
	if m.releaseGroupCursor.Pos() != before {
		t.Errorf("cursor at %d after a notch down while a query is typed, want %d",
			m.releaseGroupCursor.Pos(), before)
	}
	if len(h.Commands()) != 0 {
		t.Errorf("the wheel started %d commands while a query is typed", len(h.Commands()))
	}
}
