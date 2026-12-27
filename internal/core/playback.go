package core

import (
	"database/sql"
	"errors"
	"fmt"
	"math"
	"time"

	"github.com/llehouerou/waves/internal/errmsg"
	"github.com/llehouerou/waves/internal/library"
	"github.com/llehouerou/waves/internal/playback"
	"github.com/llehouerou/waves/internal/playlist"
	"github.com/llehouerou/waves/internal/tags"
)

// The playback data a client handles, so that it imports the core only.
type (
	Track      = playback.Track
	QueueEntry = playback.QueueEntry
	EntryID    = playback.EntryID
	State      = playback.State
	RepeatMode = playback.RepeatMode
)

const (
	StateStopped = playback.StateStopped
	StatePlaying = playback.StatePlaying
	StatePaused  = playback.StatePaused

	RepeatOff   = playback.RepeatOff
	RepeatAll   = playback.RepeatAll
	RepeatOne   = playback.RepeatOne
	RepeatRadio = playback.RepeatRadio
)

// TracksFromLibrary converts library tracks to the tracks the queue takes.
func TracksFromLibrary(tracks []LibraryTrack) []Track {
	return playback.TracksFromPlaylist(playlist.FromLibraryTracks(tracks))
}

// TracksUnder reads the tracks at a path of the file system, in or out of the
// library: the file itself when it is a music file, every music file under
// it, sorted by path, when it is a directory. As the Files view, it leaves out
// the hidden files and folders under the directory (a name that starts with a
// dot), whatever the name of the directory itself.
func TracksUnder(path string) ([]Track, error) {
	tracks, err := playlist.CollectFromPath(path)
	return playback.TracksFromPlaylist(tracks), err
}

// FolderTracks reads the music files of the folder holding a file, sorted by
// path, and returns the index of that file among them. The hidden files of the
// folder (a name that starts with a dot) are left out, but for that file,
// whatever the name of the folder. For a directory it
// returns what TracksUnder does, and 0.
func FolderTracks(path string) (tracks []Track, index int, err error) {
	found, index, err := playlist.CollectFolderFromPath(path)
	return playback.TracksFromPlaylist(found), index, err
}

// playbackAPI is the part of playback.Service a client calls as it is. What
// is left out is the core's: it listens to the service (a client listens to
// Core.Events), restores the saved queue, resumes a queue that ran out when a
// radio fill lands, and closes playback; and SetRepeatMode, which Playback
// guards.
type playbackAPI interface {
	Play() error
	Pause() error
	Stop() error
	Toggle() error
	Next() error
	Previous() error
	Seek(delta time.Duration) error
	SeekTo(position time.Duration) error
	JumpTo(index int) error

	QueueAdvance() *Track
	QueueMoveTo(index int) *Track
	AddTracks(tracks ...Track)
	ReplaceTracks(tracks ...Track) *Track
	RemoveTracks(indices []int)
	MoveTracks(indices []int, delta int)
	ClearQueue()
	Undo() bool
	Redo() bool

	State() State
	IsPlaying() bool
	IsStopped() bool
	IsPaused() bool
	Position() time.Duration
	Duration() time.Duration
	CurrentTrack() *Track
	TrackInfo() *tags.FileInfo

	QueueTracks() []Track
	QueueEntries() []QueueEntry
	QueueCurrentIndex() int
	QueueLen() int
	QueueIsEmpty() bool
	QueueHasNext() bool
	QueuePeekNext() *Track

	RepeatMode() RepeatMode
	Shuffle() bool
	SetShuffle(enabled bool)
	ToggleShuffle() bool
}

// Playback is the playback domain of the core: transport, queue edits, modes,
// undo and redo, volume. The core adds what the playback service alone cannot
// know: the volume, and the radio among the repeat modes.
type Playback struct {
	playbackAPI
	svc  playback.Service
	core *Core
}

// Volume returns the volume, from 0 to 1.
func (p *Playback) Volume() float64 {
	return p.core.player.Volume()
}

// Muted reports whether the sound is muted.
func (p *Playback) Muted() bool {
	return p.core.player.Muted()
}

// The volume steps are a share of the level, not a share of the range: a press
// costs a tenth of the range at the top, as it does today, and shrinks as the
// level falls, down to one percent near silence. A tenth of the range at the
// bottom was a jump in what is heard; one percent is the smallest change the
// player bar shows.
const (
	// volumeStepShare is the share of the level a step leaves behind: 0.9 keeps a
	// tenth of the range at the top and shrinks the step as the level falls.
	volumeStepShare = 0.9
	// volumeStepFloor is the smallest step, one percent: below it the steps would
	// shrink to nothing and silence would take many presses.
	volumeStepFloor = 0.01
)

// VolumeUp raises the volume one step, and unmutes.
func (p *Playback) VolumeUp() { p.stepVolume(+1) }

// VolumeDown lowers the volume one step, and unmutes.
func (p *Playback) VolumeDown() { p.stepVolume(-1) }

// stepVolume moves the volume one step in the direction given, by a share of the
// level it is at, and unmutes the sound: a press near silence is one percent and
// a press at the top is a tenth of the range. The level is kept as the step
// leaves it, to the last bit: nothing in the core rounds it, the player bar
// rounds the percent it draws.
func (p *Playback) stepVolume(direction int) {
	pl := p.core.player
	if pl.Muted() {
		pl.SetMuted(false)
	}

	level := pl.Volume()
	step := math.Max(volumeStepFloor, (1-volumeStepShare)*level)
	// SetVolume clamps the level to 0 and 1: the floor step at the bottom runs
	// past silence.
	pl.SetVolume(level + float64(direction)*step)
	mark(p.core.volumeDirty)
	p.core.volumeChanged()
}

// ToggleMute mutes or unmutes the sound, keeping the volume.
func (p *Playback) ToggleMute() {
	pl := p.core.player
	pl.SetMuted(!pl.Muted())
	mark(p.core.volumeDirty)
	p.core.volumeChanged()
}

// followLibrary gives the queue entries of library tracks what the library
// now has for them, as the restore of the saved queue does: it runs once the
// core has read files again into the library, at the end of a scan and of a
// retag, before the client is told. The tracks of the lists undo and redo
// walk are read too: no undo brings back what the library no longer says. A
// track the library no longer has stays as it is; so does one whose row
// cannot be read, and that failure is told.
func (p *Playback) followLibrary(lib *library.Library) {
	read, err := readLibraryTracks(lib, p.svc.LibraryTrackIDs())
	// By ID: the user may edit the queue while the library is read.
	p.svc.RefreshLibraryTracks(read)
	if err != nil {
		p.core.emit(Failed{Op: errmsg.OpQueueRefresh, Err: err})
	}
}

// readLibraryTracks reads the library tracks of ids (those above 0), as the
// queue holds them, by ID. A track the library no longer has (sql.ErrNoRows)
// is left out, and that is no failure; one whose row cannot be read is left
// out too, and the error says how many were and why the first one was.
func readLibraryTracks(lib *library.Library, ids []int64) (map[int64]Track, error) {
	tracks := make(map[int64]Track, len(ids))
	seen := make(map[int64]bool, len(ids))
	var unread int
	var firstErr error
	for _, id := range ids {
		if seen[id] || id <= 0 {
			continue
		}
		seen[id] = true
		lt, err := lib.TrackByID(id)
		switch {
		case err == nil:
			tracks[id] = playback.TrackFromPlaylist(playlist.FromLibraryTrack(*lt))
		case !errors.Is(err, sql.ErrNoRows):
			if unread == 0 {
				firstErr = err
			}
			unread++
		}
	}
	if unread == 0 {
		return tracks, nil
	}
	noun := "tracks"
	if unread == 1 {
		noun = "track"
	}
	return tracks, fmt.Errorf("%d %s could not be read from the library: %w", unread, noun, firstErr)
}
