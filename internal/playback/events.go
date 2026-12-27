package playback

import "time"

// StateChange is emitted when playback state changes.
type StateChange struct {
	Previous State
	Current  State
}

// TrackStart is emitted each time a track begins playing: the service started
// the player on it (Play, Toggle from stopped, a transition; Play and Toggle
// start the first track of a queue with no current track), or the player
// started it by itself (a gapless self-start).
// A track started again (repeat-one, a duplicated queue entry, Play on the
// track playing) is a new start.
//
// NOT emitted by a resume from pause, a move of the queue position that starts
// nothing (Next, Previous, JumpTo while stopped; QueueMoveTo, SkipTo, SkipNext), or
// a track that fails to open.
//
// It is sent before the StateChange or TrackChange of the same command.
type TrackStart struct {
	Track Track
	Index int // its queue index when it started
}

// TrackChange is emitted when the queue position moves to another track.
//
// Emitted by:
//   - Play, StartSkipped: when the track being played differs from the last
//     played track
//   - Play, and Toggle from stopped, on a queue with no current track: when
//     they move it to its first track, even when that track fails to open
//   - Next/Previous/JumpTo: playing or not
//   - handleTrackFinished: when a track ends and advances automatically
//   - ResumeAfterRunOut: when it moves to the track after the one that ran out
//
// A transition emits it once it moved the queue, even when the track it moved
// to fails to open: then after the player stopped.
//
// NOT emitted by:
//   - QueueMoveTo/SkipTo/SkipNext: navigation without playback does not emit
//   - Pause/Stop: state changes do not emit TrackChange
//   - a first play that did not move the queue, or repeat-one starting the
//     same track again
//
// It does not say that a track began playing: TrackStart does.
type TrackChange struct {
	Previous      *Track
	Current       *Track
	PreviousIndex int
	Index         int
}

// QueueChange is emitted when the queue contents change (a queue edit, or
// entries given their library tracks again by RefreshLibraryTracks) or its
// position moves without a track starting (QueueMoveTo, SkipTo, SkipNext).
type QueueChange struct {
	Tracks []Track
	Index  int
}

// ModeChange is emitted when repeat or shuffle mode changes.
type ModeChange struct {
	RepeatMode RepeatMode
	Shuffle    bool
}

// PositionChange is emitted when a seek occurs.
type PositionChange struct {
	Position time.Duration
}

// ErrorEvent is emitted when an error occurs during playback.
type ErrorEvent struct {
	Operation string // e.g., "play", "seek"
	Path      string // track path if applicable
	Err       error
}
