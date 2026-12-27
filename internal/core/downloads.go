package core

import (
	"context"
	"fmt"
	"reflect"
	"sync"
	"time"

	"github.com/llehouerou/waves/internal/downloads"
	"github.com/llehouerou/waves/internal/errmsg"
	"github.com/llehouerou/waves/internal/rename"
	"github.com/llehouerou/waves/internal/slskd"
)

// downloadsSyncTicks is how many ticks of the core's clock separate two Syncs.
const downloadsSyncTicks = 3

// The downloads data a client handles, so that it imports the core only.
type (
	Download     = downloads.Download
	DownloadFile = downloads.DownloadFile
)

// The status of a download, and of each of its files.
const (
	DownloadPending     = downloads.StatusPending
	DownloadDownloading = downloads.StatusDownloading
	DownloadCompleted   = downloads.StatusCompleted
	DownloadFailed      = downloads.StatusFailed
)

// ExpectedDiskPath returns where slskd writes, under its completed folder,
// the finished file of slskd path filename.
func ExpectedDiskPath(completedPath, filename string) string {
	return downloads.ExpectedDiskPath(completedPath, filename)
}

// What a slskd search returns, and what its responses are filtered into.
type (
	SlskdResponse = slskd.SearchResponse
	SlskdFile     = slskd.File
	SlskdResult   = downloads.SlskdResult
	FilterOptions = downloads.FilterOptions
	FilterStats   = downloads.FilterStats
	FormatFilter  = downloads.FormatFilter
)

// The audio formats a search can be narrowed to.
const (
	FormatBoth     = downloads.FormatBoth
	FormatLossless = downloads.FormatLossless
	FormatLossy    = downloads.FormatLossy
)

// FilterAndScoreResults turns the responses of a slskd search into results,
// one per folder that could be downloaded, best first, and counts what the
// filters of opts left out. A client calls it again on the same responses
// when the user changes a filter.
func FilterAndScoreResults(responses []SlskdResponse, opts FilterOptions) (results []SlskdResult, stats FilterStats) {
	return downloads.FilterAndScoreResults(responses, opts)
}

// downloadsAPI is the part of downloads.Manager a client calls as it is. The
// core answers Delete and ClearCompleted itself: they must leave alone the
// download it imports.
type downloadsAPI interface {
	List() ([]Download, error)
	Retry(id int64) error
}

// Downloads is the downloads domain of the core: the downloads and what is
// asked of slskd about them. The core adds the Sync, which it runs on its own
// clock and reports through DownloadsChanged, the slskd search, and the
// import of a completed download into the library.
type Downloads struct {
	downloadsAPI
	mgr           *downloads.Manager
	client        *slskd.Client // nil when slskd isn't configured
	core          *Core
	completedPath string        // where slskd writes finished files
	rename        rename.Config // how an import names the files it moves
	asked         chan struct{} // a Sync is asked for now
	done          chan struct{} // closed once the Sync loop has ended

	searchMu     sync.Mutex
	cancelSearch context.CancelFunc // ends the search running; nil before the first
	lastSearch   int64              // the ID of the last search started; IDs start at 1

	// What the commands of the core are doing to which download, so that
	// none acts on a download another is working on. Held for the
	// bookkeeping only, never across slskd or the disk.
	busyMu    sync.Mutex
	importing int64         // the download being imported; 0 when none (IDs start at 1)
	deleting  map[int64]int // the downloads Delete is working on, and how many times
	clearing  int           // how many ClearCompleted run
}

// Configured reports whether there is a slskd to download from. Without one
// the downloads already recorded are kept, and can only be deleted.
func (d *Downloads) Configured() bool {
	return d.client != nil
}

// Delete cancels a download's slskd transfers, removes its folders with
// everything in them, and drops it. The download being imported is refused
// with ErrDownloadImporting, and nothing is touched.
func (d *Downloads) Delete(id int64) error {
	d.busyMu.Lock()
	if d.importing != 0 && d.importing == id {
		d.busyMu.Unlock()
		return ErrDownloadImporting
	}
	d.deleting[id]++
	d.busyMu.Unlock()
	defer func() {
		d.busyMu.Lock()
		defer d.busyMu.Unlock()
		d.deleting[id]--
		if d.deleting[id] == 0 {
			delete(d.deleting, id)
		}
	}()
	return d.mgr.Delete(id)
}

// ClearCompleted drops every completed download and its slskd transfer
// records, keeping its files. The download being imported is held back, and
// when it is completed the error says so with ErrDownloadImporting: Finish
// import drops it once its import succeeds.
func (d *Downloads) ClearCompleted() error {
	d.busyMu.Lock()
	keep := d.importing
	d.clearing++
	d.busyMu.Unlock()
	defer func() {
		d.busyMu.Lock()
		defer d.busyMu.Unlock()
		d.clearing--
	}()
	kept, err := d.mgr.ClearCompleted(keep)
	if err != nil {
		return err
	}
	if kept {
		return fmt.Errorf("a completed download is kept: %w", ErrDownloadImporting)
	}
	return nil
}

// Queue queues a download on slskd, records it, and asks for a Sync.
func (d *Downloads) Queue(dl Download) (id int64, err error) {
	id, err = d.mgr.Queue(dl)
	if err == nil {
		d.Sync()
	}
	return id, err
}

// Sync asks for a Sync now rather than on the core's next tick, without
// waiting for it: DownloadsChanged follows if it changed anything.
func (d *Downloads) Sync() {
	mark(d.asked)
}

// start runs the Sync loop, when there is a slskd to sync with.
func (d *Downloads) start() {
	if d.client == nil {
		close(d.done)
		return
	}
	go d.run()
}

// close ends what is being asked of slskd and waits for the Sync loop, which
// the core has already told to stop: it must not find the database closed.
func (d *Downloads) close() {
	if d.client != nil {
		d.client.Close()
	}
	<-d.done
}

// run syncs the downloads with slskd for as long as the core lives. One
// goroutine runs every pass: a Sync never overlaps another, however slow
// slskd is.
func (d *Downloads) run() {
	defer close(d.done)
	clock := time.NewTicker(downloadsSyncTicks * d.core.tick)
	defer clock.Stop()

	reported := []Download{} // what the client was last told
	failing := false         // the last pass failed: said once per outage
	for {
		select {
		case <-d.core.stop:
			return
		case <-clock.C:
		case <-d.asked:
		}
		current, err := d.pass()
		if d.core.stopping() {
			return // Close cut the pass short: its error is not an outage
		}
		if err != nil {
			// A pass every few seconds: reporting each failure of an slskd
			// that is down would fill the event stream.
			if !failing {
				d.core.emit(Failed{Op: errmsg.OpDownloadRefresh, Err: err})
			}
			failing = true
			continue
		}
		failing = false
		if !reflect.DeepEqual(current, reported) {
			reported = current
			d.core.emit(DownloadsChanged{Downloads: current})
		}
	}
}

// pass is one Sync, and the downloads as it leaves them.
func (d *Downloads) pass() ([]Download, error) {
	if err := d.mgr.Sync(); err != nil {
		return nil, err
	}
	return d.mgr.List()
}
