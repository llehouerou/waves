package app

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"syscall"
	"testing"
	"time"

	"github.com/llehouerou/waves/internal/tags"
	"github.com/llehouerou/waves/internal/tags/tagstest"
)

// musicFolderOf writes a tagged MP3 at each of count files of dir, named in
// order, and as many in its folder sub; it returns dir.
func musicFolderOf(t *testing.T, dir string, count int) string {
	t.Helper()
	for i := range count {
		writeTrack(t, filepath.Join(dir, fmt.Sprintf("t%03d.mp3", i)), i)
	}
	for i := range count {
		writeTrack(t, filepath.Join(dir, "sub", fmt.Sprintf("s%03d.mp3", i)), count+i)
	}
	return dir
}

// writeTrack writes a tagged MP3 at path, titled by its number.
func writeTrack(t *testing.T, path string, n int) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	tagstest.WriteMP3(t, path, tags.Tag{Artist: "Low", Album: "Trust", Title: fmt.Sprintf("Track %d", n)})
}

// holdFile makes the file at path a FIFO: reading it lasts until the test feeds
// it, so a queue being read stays in flight as long as the test wants.
func holdFile(t *testing.T, path string) {
	t.Helper()
	if err := syscall.Mkfifo(path, 0o600); err != nil {
		t.Fatalf("mkfifo %s: %v", path, err)
	}
}

// feedHeld writes to the FIFO at path and closes it until landed reports the
// read of it is through: a read that cannot parse what it got opens the file
// again. The file then gives a track titled by its name, as any file whose tags
// cannot be read does.
func feedHeld(t *testing.T, path string, landed func() bool) {
	t.Helper()
	for range 6 {
		opened := make(chan *os.File, 1)
		go func() {
			w, _ := os.OpenFile(path, os.O_WRONLY, 0) //nolint:errcheck // a nil file fails below
			opened <- w
		}()
		select {
		case w := <-opened:
			if w == nil {
				t.Fatalf("cannot open the held file %s", path)
			}
			if _, err := w.WriteString("not audio"); err != nil {
				t.Fatalf("write %s: %v", path, err)
			}
			w.Close()
		case <-time.After(300 * time.Millisecond):
			t.Fatalf("nothing reads the held file %s", path)
		}
		if landed() {
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatalf("the read of the held file %s is not through", path)
}

// Enter on a track of the Files view queues the folder of its file without
// holding the update: the core reads the files in the background, and the queue
// lands as a queue edit once it has them.
func TestFiles_EnterOnATrackQueuesTheFolderOfManyFilesInTheBackground(t *testing.T) {
	dir := musicFolderOf(t, t.TempDir(), 40)
	held := filepath.Join(dir, "held.mp3")
	holdFile(t, held)
	selected := filepath.Join(dir, "t010.mp3")
	m := newFilesModel(t, dir, "t010.mp3")

	m = feed(t, m, keyMsg(keyEnter))

	if got := m.Core.Playback().QueueLen(); got != 0 {
		t.Errorf("queue right after enter holds %d tracks, want none: the core reads the files in the background", got)
	}

	fed := func() bool { return m.Core.Playback().QueueLen() > 0 }
	feedHeld(t, held, fed)
	m = pumpUntil[ServiceQueueChangedMsg](t, m)

	tracks := m.Core.Playback().QueueTracks()
	if len(tracks) != 41 {
		t.Fatalf("queue holds %d tracks, want the 41 of the folder", len(tracks))
	}
	if track := m.Core.Playback().CurrentTrack(); track == nil || track.Title != "Track 10" {
		t.Errorf("current track = %v, want the one entered", track)
	}
	if got := testPlayer(m.Core).PlayCalls(); !slices.Equal(got, []string{selected}) {
		t.Errorf("tracks opened = %v, want [%s] alone", got, selected)
	}
}

// `a` on a folder of the Files view adds every music file under it in the
// background, and starts nothing.
func TestFiles_AddOnAFolderAddsItsTracksInTheBackground(t *testing.T) {
	dir := musicFolderOf(t, t.TempDir(), 40)
	held := filepath.Join(dir, "sub", "held.mp3")
	holdFile(t, held)
	m := newFilesModel(t, dir, "sub")

	m = feed(t, m, keyMsg("a"))

	if got := m.Core.Playback().QueueLen(); got != 0 {
		t.Errorf("queue right after `a` holds %d tracks, want none: the core reads the files in the background", got)
	}

	fed := func() bool { return m.Core.Playback().QueueLen() > 0 }
	feedHeld(t, held, fed)
	m = pumpUntil[ServiceQueueChangedMsg](t, m)

	if got := len(m.Core.Playback().QueueTracks()); got != 41 {
		t.Errorf("queue holds %d tracks, want the 41 of the folder", got)
	}
	if calls := testPlayer(m.Core).PlayCalls(); len(calls) != 0 {
		t.Errorf("tracks opened = %v, want none: an add starts nothing", calls)
	}
}
