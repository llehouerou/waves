package core

import (
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/llehouerou/waves/internal/downloads"
	"github.com/llehouerou/waves/internal/slskd"
)

// bobsAlbum is the response of bob holding one file of his "Album" folder.
func bobsAlbum() slskd.SearchResponse {
	return slskd.SearchResponse{Username: "bob", HasFreeSlot: true, Files: []slskd.File{{Filename: remote("01.flac"), Size: 3}}}
}

func TestSearch_RunsToItsEndWithNoClientPollingIt(t *testing.T) {
	c, fake, _ := newDownloadsCore(t, Options{})
	fake.SetSearch("Completed", 1, bobsAlbum())

	id, err := c.Downloads().Search("low trust")
	if err != nil {
		t.Fatalf("search: %v", err)
	}
	if id == 0 {
		t.Fatal("Search returned no ID")
	}

	if e := nextEvent[SearchProgressed](t, c); e.ID != id || e.Responses != 1 || e.State != "Completed" {
		t.Errorf("first SearchProgressed = %+v, want search %d, completed with one response", e, id)
	}
	finished := nextEvent[SearchFinished](t, c)
	if finished.Err != nil || finished.ID != id {
		t.Fatalf("SearchFinished = %+v, want the end of search %d", finished, id)
	}
	if len(finished.Responses) != 1 || finished.Responses[0].Username != "bob" {
		t.Errorf("responses = %+v, want bob's", finished.Responses)
	}

	// What the client makes of the responses: one result, bob's folder.
	results, stats := FilterAndScoreResults(finished.Responses, FilterOptions{FilterNoSlot: true})
	if len(results) != 1 || results[0].Directory != `@@bob\Music\Album` || stats.TotalResponses != 1 {
		t.Errorf("results = %+v (stats %+v), want bob's Album folder", results, stats)
	}
}

func TestSearch_ANewSearchReplacesTheOneRunning(t *testing.T) {
	c, fake, _ := newDownloadsCore(t, Options{})
	dl := c.Downloads()

	// slskd leaves the first search in progress.
	first, err := dl.Search("low trust")
	if err != nil {
		t.Fatalf("search: %v", err)
	}
	nextEvent[SearchProgressed](t, c)

	// The same text again: another search, told apart by its ID.
	second, err := dl.Search("low trust")
	if err != nil {
		t.Fatalf("search: %v", err)
	}
	if second == first {
		t.Fatalf("both searches have ID %d", first)
	}
	fake.SetSearch("Completed", 0)

	// slskd has now finished both, but only the second is still followed.
	var finished []int64
	deadline := time.After(5 * time.Second)
	for waiting := true; waiting; {
		select {
		case e := <-c.Events():
			if end, ok := e.(SearchFinished); ok {
				finished = append(finished, end.ID)
				deadline = time.After(quiet) // time for the other one to end too
			}
		case <-deadline:
			waiting = false
		}
	}
	if !slices.Equal(finished, []int64{second}) {
		t.Errorf("searches finished = %v, want %d only", finished, second)
	}
}

func TestSearch_AFailureIsTheEndOfTheSearch(t *testing.T) {
	c, fake, _ := newDownloadsCore(t, Options{})
	fake.Down(true)

	id, err := c.Downloads().Search("low trust")
	if err != nil {
		t.Fatalf("search: %v", err)
	}

	if e := nextEvent[SearchFinished](t, c); e.Err == nil || e.ID != id || e.Responses != nil {
		t.Errorf("SearchFinished = %+v, want the failure of search %d", e, id)
	}
}

func TestSearch_WithoutSlskdIsRefused(t *testing.T) {
	c, _ := newTestCore(t, Options{})

	if id, err := c.Downloads().Search("low trust"); !errors.Is(err, downloads.ErrNoSlskd) || id != 0 {
		t.Errorf("Search = %d, %v, want 0, ErrNoSlskd", id, err)
	}
}
