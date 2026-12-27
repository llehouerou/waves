package playback

import (
	"time"

	"github.com/llehouerou/waves/internal/tags"
)

// Service defines the playback service contract.
type Service interface {
	// Playback control

	// Play starts the current track of the queue or, when the queue has tracks
	// and no current one, its first track, whatever the shuffle and repeat
	// modes: the queue moves there. ErrEmptyQueue on an empty queue.
	Play() error
	Pause() error
	// Resume resumes playback if paused. In any other state it does nothing.
	Resume() error
	Stop() error
	// Toggle pauses a playing track and resumes a paused one. From stopped, it
	// does what Play does.
	Toggle() error
	Next() error
	Previous() error
	Seek(delta time.Duration) error
	SeekTo(position time.Duration) error

	// Queue navigation (starts playback if active)
	JumpTo(index int) error

	// ResumeAfterRunOut starts the track that follows the one the queue ran out
	// on (a track finishing or a Next with nothing after it while the player
	// was active, not because the current track was removed), or the first
	// track of a queue cleared since, if the queue is in radio mode and nothing
	// started, stopped or moved playback since. Otherwise it does nothing.
	ResumeAfterRunOut() error

	// Queue position control (without playback); each emits QueueChange
	QueueMoveTo(index int) *Track // Move queue position to index, returns track
	// SkipTo and SkipNext move the queue position as QueueMoveTo does, to index
	// or to the next track (as Next does: repeat one does not hold it). With
	// the player playing or paused, they return the version of the skip, the
	// entry moved to left for StartSkipped; otherwise 0, no start pending.
	SkipTo(index int) int
	SkipNext() int
	// StartSkipped starts the entry the skip of that version left, as Play
	// does, if it is the latest skip and no track start, Stop, transition,
	// QueueMoveTo or edit that leaves another entry current came since.
	// Otherwise it does nothing. A track that finishes before then starts that
	// entry at once.
	StartSkipped(version int) error

	// Queue edits: each is one undo step and emits QueueChange
	AddTracks(tracks ...Track)
	ReplaceTracks(tracks ...Track) *Track // Returns track at index 0 or nil
	RemoveTracks(indices []int)
	MoveTracks(indices []int, delta int) // No-op if any track would leave the queue
	ClearQueue()

	// RestoreQueue puts back a saved queue at startup. Not a queue edit: no
	// undo step, no event, and nothing counts as played yet.
	RestoreQueue(saved SavedQueue)

	// LibraryTrackIDs returns the IDs of the library tracks (ID above 0) the
	// queue holds, in its list or in a list its history recorded, each once:
	// those RefreshLibraryTracks may give new data to.
	LibraryTrackIDs() []int64
	// RefreshLibraryTracks gives each queue entry holding a library track
	// (ID above 0) that tracks has under its ID the track found there: in the
	// queue and in the lists its history recorded. Not a queue edit: no undo
	// step, every entry keeps its ID and its place, the position, Last-played
	// and a queue that ran out stay as they are, and the player is left alone.
	// Emits QueueChange only when an entry of the queue changed.
	RefreshLibraryTracks(tracks map[int64]Track)

	// CommandCount grows with each command that moves playback or replaces the
	// queue (see the implementation for the list).
	CommandCount() uint64

	// State queries
	State() State
	IsPlaying() bool
	IsStopped() bool
	IsPaused() bool
	Position() time.Duration
	Duration() time.Duration
	CurrentTrack() *Track
	TrackInfo() *tags.FileInfo

	// Queue queries
	QueueTracks() []Track
	QueueEntries() []QueueEntry // The tracks of QueueTracks, each with its entry
	QueueCurrentIndex() int
	QueueLen() int
	QueueIsEmpty() bool
	QueueHasNext() bool
	QueuePeekNext() *Track

	// Queue history
	Undo() bool
	Redo() bool

	// Mode control
	RepeatMode() RepeatMode
	SetRepeatMode(mode RepeatMode)
	CycleRepeatMode() RepeatMode
	Shuffle() bool
	SetShuffle(enabled bool)
	ToggleShuffle() bool

	// Event subscription
	Subscribe() *Subscription

	// Lifecycle
	Close() error
}

// SavedQueue is a queue as persisted between runs.
type SavedQueue struct {
	Tracks     []Track
	Index      int // -1 if no track was current
	RepeatMode RepeatMode
	Shuffle    bool
}
