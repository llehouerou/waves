package download

import (
	"fmt"
	"strings"

	"charm.land/lipgloss/v2"

	"github.com/llehouerou/waves/internal/core"
	"github.com/llehouerou/waves/internal/ui/fit"
	"github.com/llehouerou/waves/internal/ui/render"
	"github.com/llehouerou/waves/internal/ui/styles"
)

// lowScore is the MusicBrainz relevance under which an artist found is shown
// dimmed: a loose match, rarely the one searched for.
const lowScore = 60

// searchLabel is the label of the search field.
const searchLabel = "Search  "

// searchView is the artist step on one screen: the search field, then the
// artists the last search found, as its list. The field stays on screen while
// the list is browsed, so what was searched is always in view.
func (m *Model) searchView() fit.View {
	width := m.textWidth()
	above := []fit.Line{
		fit.Keep(m.searchLine(width)),
		{Text: render.Separator(width)},
		{},
	}
	switch {
	case m.state == StateArtistSearching:
		return fit.View{Above: above}
	case m.artistResults == nil:
		hint := "Type an artist name, then press Enter."
		if m.searchInput.Value() != "" {
			hint = "Press Enter to search MusicBrainz."
		}
		return fit.View{Above: append(above, fit.Line{Text: dimStyle().Render(hint)})}
	case len(m.artistResults) == 0:
		msg := fmt.Sprintf("No artist matches %q: check the spelling, or try fewer words.", m.searchQuery)
		return fit.View{Above: append(above, fit.Keep(dimStyle().Render(render.Cut(msg, width))))}
	}
	header, items := m.artistTable(width)
	return fit.View{
		Above: append(above, fit.Keep(header)),
		Items: items,
		Below: fit.Lines(""),
	}
}

// searchLine is the search field, the artists found for the last search on
// its right.
func (m *Model) searchLine(width int) string {
	count := ""
	if len(m.artistResults) > 0 && m.state != StateArtistSearching {
		noun := "artists"
		if len(m.artistResults) == 1 {
			noun = "artist"
		}
		count = dimStyle().Render(fmt.Sprintf("%d %s for %q", len(m.artistResults), noun, m.searchQuery))
	}
	countW := lipgloss.Width(count)
	if countW > 0 {
		countW += 2
	}

	in := m.searchInput // a copy: the view sizes it for this line only
	in.SetWidth(max(width-lipgloss.Width(searchLabel)-countW-1, 1))
	label := styles.T().S().Title.Render(searchLabel)
	if m.state != StateSearch {
		label = dimStyle().Render(searchLabel)
	}
	return render.Row(label+in.View(), count, width)
}

// artistRow is an artist found, in the columns of the table.
type artistRow struct {
	name, typ, from, active, about string
	loose                          bool
}

// artistColumn is a column of the artist table: its header, and the cell of
// each row.
type artistColumn struct {
	header string
	cell   func(*artistRow) string
	width  int
}

// artistColGap is the blank between two columns of the artist table.
const artistColGap = 2

// artistTable is the header line and the rows of the artists found, in width
// columns. The name column is as wide as the longest name, or as the other
// columns leave; type, origin and years are never cut, and the description
// takes what is left, cut first. A column no artist fills is left out.
func (m *Model) artistTable(width int) (header string, items [][]string) {
	rows := make([]artistRow, len(m.artistResults))
	for i := range m.artistResults {
		rows[i] = newArtistRow(&m.artistResults[i])
	}

	name := artistColumn{header: "NAME", cell: func(r *artistRow) string { return r.name }}
	fixed := []artistColumn{
		{header: "TYPE", cell: func(r *artistRow) string { return r.typ }},
		{header: "FROM", cell: func(r *artistRow) string { return r.from }},
		{header: "ACTIVE", cell: func(r *artistRow) string { return r.active }},
	}
	name.width = columnWidth(name, rows)
	var shown []artistColumn
	used := listMarkerWidth
	for _, c := range fixed {
		if c.width = columnWidth(c, rows); c.width > 0 {
			shown = append(shown, c)
			used += c.width + artistColGap
		}
	}
	name.width = min(name.width, max(width-used-artistColGap, minNameWidth))
	used += name.width + artistColGap
	aboutW := width - used
	if aboutW < minNameWidth {
		aboutW = 0
	}

	var h strings.Builder
	h.WriteString(render.EmptyLine(listMarkerWidth) + render.Pad(name.header, name.width+artistColGap))
	for _, c := range shown {
		h.WriteString(render.Pad(c.header, c.width+artistColGap))
	}
	header = dimStyle().Render(render.Cut(strings.TrimRight(h.String(), " "), width))

	cursor := -1
	if m.state == StateArtistResults {
		cursor = m.artistCursor.Pos()
	}
	items = make([][]string, len(rows))
	for i := range rows {
		r := &rows[i]
		cells := make([]string, 0, 1+len(shown))
		cells = append(cells, render.Pad(render.Cut(r.name, name.width), name.width)+render.EmptyLine(artistColGap))
		for _, c := range shown {
			cells = append(cells, render.Pad(c.cell(r), c.width+artistColGap))
		}
		about := render.Cut(r.about, aboutW)
		plain := strings.TrimRight(strings.Join(cells, "")+about, " ")

		// A loose match is dimmed whole; a close one shows its name first.
		styled := dimStyle().Render(strings.Join(cells, "") + about)
		if !r.loose {
			var b strings.Builder
			b.WriteString(styles.T().S().Base.Render(cells[0]))
			for j, c := range shown {
				st := dimStyle()
				if c.header == "TYPE" {
					st = typeStyle()
				}
				b.WriteString(st.Render(cells[j+1]))
			}
			b.WriteString(dimStyle().Render(about))
			styled = b.String()
		}
		items[i] = []string{listRow(plain, styled, i == cursor, width)}
	}
	return header, items
}

// listMarkerWidth is the width of the mark listRow puts before a row.
const listMarkerWidth = 2

// columnWidth is the width of column c over rows: its widest cell, or its
// header when wider; 0 when no row fills it.
func columnWidth(c artistColumn, rows []artistRow) int {
	w := 0
	for i := range rows {
		w = max(w, lipgloss.Width(c.cell(&rows[i])))
	}
	if w == 0 {
		return 0
	}
	return max(w, lipgloss.Width(c.header))
}

// newArtistRow is the row of artist a.
func newArtistRow(a *core.MBArtist) artistRow {
	r := artistRow{
		name:  a.Name,
		typ:   a.Type,
		from:  a.Country,
		about: a.Disambiguation,
		loose: a.Score < lowScore,
	}
	if a.BeginYear != "" {
		r.active = a.BeginYear + "–" + a.EndYear
	}
	return r
}
