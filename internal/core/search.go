package core

import (
	"context"

	"github.com/llehouerou/waves/internal/downloads"
	"github.com/llehouerou/waves/internal/slskd"
)

// The phases of a slskd search, as SearchProgressed.Phase gives them.
const (
	SearchSearching  = slskd.PhaseSearching  // slskd searches, or users still answer
	SearchCollecting = slskd.PhaseCollecting // no new user: waiting for the count to settle
	SearchFetching   = slskd.PhaseFetching   // reading responses slskd does not return yet
)

// Search starts a search of the Soulseek network and returns its ID at once:
// SearchProgressed follows it and SearchFinished ends it, with its responses
// or its failure, both carrying the ID. One search runs at a time: a new one
// replaces the one running, which is no longer reported, though an event of
// it already sent may still arrive. IDs start at 1; a refused search has 0.
func (d *Downloads) Search(query string) (id int64, err error) {
	if d.client == nil {
		return 0, downloads.ErrNoSlskd
	}

	ctx, cancel := context.WithCancel(context.Background())
	d.searchMu.Lock()
	if d.cancelSearch != nil {
		d.cancelSearch()
	}
	d.cancelSearch = cancel
	d.lastSearch++
	id = d.lastSearch
	d.searchMu.Unlock()

	go func() {
		// slskd is polled twice per tick: every half second.
		responses, err := d.client.RunSearch(ctx, query, d.core.tick/2, func(p slskd.SearchProgress) {
			if ctx.Err() != nil {
				return
			}
			d.core.emit(SearchProgressed{
				ID:        id,
				Phase:     p.Phase,
				State:     p.State,
				Responses: p.Responses,
				Elapsed:   p.Elapsed,
			})
		})
		if ctx.Err() != nil || d.core.stopping() {
			return // replaced by another search, or cut short by Close
		}
		d.core.emit(SearchFinished{ID: id, Responses: responses, Err: err})
	}()
	return id, nil
}
