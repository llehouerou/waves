package download

import (
	"strings"
	"testing"

	"charm.land/lipgloss/v2"

	"github.com/llehouerou/waves/internal/core"
	"github.com/llehouerou/waves/internal/ui/mbworkflow"
	"github.com/llehouerou/waves/internal/ui/testutil"
)

// artistsMB finds the same artists for any query.
type artistsMB struct {
	mbworkflow.Client
	artists []core.MBArtist
}

func (f artistsMB) SearchArtists(string) ([]core.MBArtist, error) {
	return f.artists, nil
}

// lows are the artists a search for "low" finds: two homonyms, the
// disambiguation telling them apart, and loose matches.
var lows = []core.MBArtist{
	{ID: "1", Name: "Low", Type: "Group", Country: "US", BeginYear: "1993", EndYear: "2022", Disambiguation: "US slowcore band from Duluth", Score: 100},
	{ID: "2", Name: "Low", Type: "Person", Country: "GB", Disambiguation: "UK grime MC", Score: 100},
	{ID: "3", Name: "Low Roar", Type: "Group", Country: "IS", BeginYear: "2010", Score: 85},
	{ID: "4", Name: "Low Cut Connie", Type: "Group", Country: "US", BeginYear: "2010", Score: 40},
}

// searchLow is a popup that searched "low" and lists lows.
func searchLow(t *testing.T) (*testutil.PopupHarness, *Model) {
	t.Helper()
	m := New(&fakeDownloads{}, artistsMB{artists: lows}, FilterConfig{}, nil)
	m.SetSize(100, 40)
	h := testutil.NewPopupHarness(m)
	h.SendKey("low")
	stepTo(t, h, m, h.SendEnter(), StateArtistResults)
	return h, m
}

// The search field stays above the artists it found, which it counts, under
// a header naming the columns.
func TestArtistSearch_KeepsTheQueryAboveTheArtistsFound(t *testing.T) {
	h, _ := searchLow(t)
	v := view(h)

	search := testutil.FindLine(v, "Search")
	if !strings.Contains(search, "low") || !strings.Contains(search, `4 artists for "low"`) {
		t.Errorf("search line = %q, want the query and the count", search)
	}
	if header := testutil.FindLine(v, "NAME"); !strings.Contains(header, "TYPE") || !strings.Contains(header, "FROM") || !strings.Contains(header, "ACTIVE") {
		t.Errorf("header = %q", header)
	}
	if line := testutil.FindLine(v, "Duluth"); !strings.Contains(line, "1993–2022") {
		t.Errorf("the US band row = %q, want its years", line)
	}
}

// Every column starts at the same place on every row, under its header, and
// the description comes last: a long one never pushes the others.
func TestArtistSearch_AlignsTheColumnsUnderTheirHeader(t *testing.T) {
	h, _ := searchLow(t)
	v := view(h)
	header := testutil.FindLine(v, "NAME")
	for _, col := range []string{"TYPE", "FROM"} {
		before, _, found := strings.Cut(header, col)
		if !found {
			t.Fatalf("no %s in header %q", col, header)
		}
		at := lipgloss.Width(before)
		for _, row := range []string{"Duluth", "grime", "Low Roar", "Low Cut Connie"} {
			line := testutil.FindLine(v, row)
			cells := []rune(line)
			if at >= len(cells) || cells[at] == ' ' || cells[at-1] != ' ' {
				t.Errorf("%s: no %s cell at column %d of %q", row, col, at, line)
			}
		}
	}
	if line := testutil.FindLine(v, "grime"); !strings.HasSuffix(line, "UK grime MC") {
		t.Errorf("the description is not last on %q", line)
	}
}

// In a narrow popup the description is cut; the type and origin are kept.
func TestArtistSearch_CutsTheDescriptionFirst(t *testing.T) {
	h, m := searchLow(t)
	m.SetSize(60, 40)
	line := testutil.FindLine(view(h), "Low  ")
	if !strings.Contains(line, "Group") || !strings.Contains(line, "US") || !strings.Contains(line, "...") {
		t.Errorf("narrow row = %q, want type and origin whole and the description cut", line)
	}
	if w := lipgloss.Width(line); w > m.textWidth() {
		t.Errorf("row of %d columns, wider than %d", w, m.textWidth())
	}
}

// A loose match is dimmed whole; a close one shows its name as text.
func TestArtistSearch_DimsTheLooseMatches(t *testing.T) {
	h, m := searchLow(t)
	h.SendKey("j") // the cursor off the rows compared
	prefix := func(s lipgloss.Style) string { before, _, _ := strings.Cut(s.Render("x"), "x"); return before }
	raw := strings.Split(m.View(), "\n")
	find := func(text string) string {
		for _, line := range raw {
			if strings.Contains(testutil.StripANSI(line), text) {
				return line
			}
		}
		t.Fatalf("%q is not on screen", text)
		return ""
	}
	if line := find("Low Cut Connie"); !strings.Contains(line, prefix(dimStyle())+"Low Cut Connie") {
		t.Errorf("a score of 40 is not dimmed: %q", line)
	}
	if line := find("Low Roar"); strings.Contains(line, prefix(dimStyle())+"Low Roar") {
		t.Errorf("a score of 85 is dimmed: %q", line)
	}
}

// ↓ goes from the field to the artists, ↑ on the first one back to it, and
// so does /; the artists stay listed while the query is edited, and
// backspace in the list erases in the field.
func TestArtistSearch_MovesBetweenTheFieldAndTheList(t *testing.T) {
	h, m := searchLow(t)
	h.SendUp()
	if m.state != StateSearch || len(m.artistResults) != 4 {
		t.Fatalf("↑ on the first artist: state %d, %d artists", m.state, len(m.artistResults))
	}
	if !strings.Contains(view(h), "Low Roar") {
		t.Error("the artists are not listed while the query is edited")
	}
	h.SendDown()
	if m.state != StateArtistResults {
		t.Fatalf("↓ in the field: state %d", m.state)
	}
	h.SendKey("j")
	h.SendKey("/")
	if m.state != StateSearch {
		t.Fatalf("/ in the list: state %d", m.state)
	}
	h.SendDown()
	h.SendKey("backspace")
	if m.state != StateSearch || m.searchInput.Value() != "lo" {
		t.Errorf("backspace in the list: state %d, query %q", m.state, m.searchInput.Value())
	}
}

// A search that finds nothing says so and leaves the field to type in.
func TestArtistSearch_FindingNothingKeepsTheField(t *testing.T) {
	m := New(&fakeDownloads{}, artistsMB{}, FilterConfig{}, nil)
	m.SetSize(100, 40)
	h := testutil.NewPopupHarness(m)
	h.SendKey("zzz")
	stepTo(t, h, m, h.SendEnter(), StateSearch)
	if err := h.AssertViewContains(`No artist matches "zzz"`); err != "" {
		t.Error(err)
	}
	h.SendKey("x")
	if got := m.searchInput.Value(); got != "zzzx" {
		t.Errorf("query = %q, want the field to take the key", got)
	}
}
