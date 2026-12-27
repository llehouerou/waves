package core

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/llehouerou/waves/internal/errmsg"
)

// A queue built from a path of the file system lands as a queue edit and a
// start; that the reading runs off the caller's goroutine is what
// TestFiles_EnterOnATrackQueuesTheFolderOfManyFilesInTheBackground pins.
func TestPlayback_ReplaceFromPathQueuesTheFolderOfAFileAndPlaysFromIt(t *testing.T) {
	c, mock := newTestCore(t, Options{})
	dir := musicFolder(t)
	selected := filepath.Join(dir, "b.flac")

	c.Playback().ReplaceFromPath(selected)
	nextEvent[StateChanged](t, c)

	if got, want := titles(c.Playback().QueueTracks()), []string{"a.mp3", "b.flac"}; !slices.Equal(got, want) {
		t.Errorf("queue = %v, want the folder of the file, %v", got, want)
	}
	if track := c.Playback().CurrentTrack(); track == nil || track.Path != selected {
		t.Errorf("current track = %v, want %s", track, selected)
	}
	if calls := mock.PlayCalls(); !slices.Equal(calls, []string{selected}) {
		t.Errorf("played = %v, want [%s]", calls, selected)
	}
}

// A folder asked for is queued whole, from its first track.
func TestPlayback_ReplaceFromPathQueuesAFolderFromItsFirstTrack(t *testing.T) {
	c, _ := newTestCore(t, Options{})
	dir := musicFolder(t)

	c.Playback().ReplaceFromPath(dir)
	nextEvent[StateChanged](t, c)

	if got, want := titles(c.Playback().QueueTracks()), []string{"a.mp3", "b.flac", "c.mp3"}; !slices.Equal(got, want) {
		t.Errorf("queue = %v, want every music file under it, %v", got, want)
	}
	if track := c.Playback().CurrentTrack(); track == nil || track.Title != "a.mp3" {
		t.Errorf("current track = %v, want the first of them", track)
	}
}

// An add leaves what is playing alone and starts nothing.
func TestPlayback_AddFromPathAddsTheTracksUnderAPathAndStartsNothing(t *testing.T) {
	c, mock := newTestCore(t, Options{})
	dir := musicFolder(t)
	c.Playback().AddTracks(Track{Title: "before"})
	nextEvent[QueueChanged](t, c)

	c.Playback().AddFromPath(dir)
	nextEvent[QueueChanged](t, c)

	if got, want := titles(c.Playback().QueueTracks()), []string{"before", "a.mp3", "b.flac", "c.mp3"}; !slices.Equal(got, want) {
		t.Errorf("queue = %v, want the tracks added after what was there, %v", got, want)
	}
	if events := eventsDuring(c); count[StateChanged](events) != 0 || len(mock.PlayCalls()) != 0 {
		t.Errorf("an add started playback: %d state changes, played %v", count[StateChanged](events), mock.PlayCalls())
	}
}

// A path with no music file in it leaves the queue as it is.
func TestPlayback_QueueFromAPathWithNoMusicFileLeavesTheQueueAlone(t *testing.T) {
	c, _ := newTestCore(t, Options{})
	dir := musicFolder(t)
	c.Playback().AddTracks(Track{Title: "before"})
	nextEvent[QueueChanged](t, c)

	c.Playback().ReplaceFromPath(filepath.Join(dir, "notes.txt"))

	if events := eventsDuring(c); len(events) != 0 {
		t.Errorf("a path with no music file reported %v, want nothing", events)
	}
	if got := titles(c.Playback().QueueTracks()); !slices.Equal(got, []string{"before"}) {
		t.Errorf("queue = %v, want [before]", got)
	}
}

// A folder that cannot be read is told, and the queue stays.
func TestPlayback_QueueFromAFolderThatCannotBeReadIsTold(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root reads every folder")
	}
	dir := musicFolder(t)
	locked := filepath.Join(dir, "sub")
	if err := os.Chmod(locked, 0o000); err != nil {
		t.Fatalf("chmod: %v", err)
	}
	t.Cleanup(func() { _ = os.Chmod(locked, 0o700) })

	c, _ := newTestCore(t, Options{})
	c.Playback().ReplaceFromPath(filepath.Join(locked, "c.mp3"))

	failed := nextEvent[Failed](t, c)
	if failed.Op != errmsg.OpQueueAdd {
		t.Errorf("failed op = %q, want %q", failed.Op, errmsg.OpQueueAdd)
	}
	if got := titles(c.Playback().QueueTracks()); len(got) != 0 {
		t.Errorf("queue = %v, want none", got)
	}
}

// Two asks in a row leave the queue of the last one: a build still reading when
// the next is asked drops, so no queue lands behind the one asked for after it.
func TestPlayback_TwoAsksLeaveTheQueueOfTheLastOne(t *testing.T) {
	c, _ := newTestCore(t, Options{})
	dir := musicFolder(t)

	c.Playback().ReplaceFromPath(filepath.Join(dir, "a.mp3"))
	c.Playback().ReplaceFromPath(filepath.Join(dir, "sub", "c.mp3"))
	nextEvent[StateChanged](t, c)

	// Whichever build lands, the queue is one whole set, never both.
	got := titles(c.Playback().QueueTracks())
	if !slices.Equal(got, []string{"a.mp3", "b.flac"}) && !slices.Equal(got, []string{"c.mp3"}) {
		t.Errorf("queue = %v, want the tracks of one of the two asks", got)
	}
}
