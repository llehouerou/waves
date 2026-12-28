package playback

import (
	"errors"
	"slices"
	"testing"
	"testing/synctest"

	"github.com/llehouerou/waves/internal/player"
	"github.com/llehouerou/waves/internal/playlist"
)

// skipService returns a service playing A, the first of A, B, C.
func skipService(t *testing.T) (Service, *player.Mock) {
	t.Helper()
	return playingService(t, playlist.RepeatOff, 0, testSvcPathA, testSvcPathB, testSvcPathC)
}

// expectPlayCalls fails the test unless the player was told to play want.
func expectPlayCalls(t *testing.T, p *player.Mock, want ...string) {
	t.Helper()
	if got := p.PlayCalls(); !slices.Equal(got, want) {
		t.Errorf("PlayCalls = %v, want %v", got, want)
	}
}

func TestSkip_StartsTheEntryMovedTo(t *testing.T) {
	for name, pause := range map[string]bool{"playing": false, "paused": true} {
		t.Run(name, func(t *testing.T) {
			svc, p := skipService(t)
			if pause {
				must(t, svc.Pause())
			}
			sub := svc.Subscribe()

			v := svc.SkipNext()
			if v == 0 {
				t.Fatal("SkipNext while active returned no version")
			}
			must(t, svc.StartSkipped(v))
			must(t, svc.StartSkipped(v)) // consumed once

			expectPlayCalls(t, p, testSvcPathA, testSvcPathB)
			expectTrackChange(t, sub, 0, 1)
			if p.State() != player.Playing {
				t.Errorf("state = %v, want Playing", p.State())
			}
		})
	}
}

func TestSkip_OnlyTheLatestStarts(t *testing.T) {
	svc, p := skipService(t)

	first := svc.SkipNext()
	latest := svc.SkipTo(2)
	must(t, svc.StartSkipped(first))
	expectPlayCalls(t, p, testSvcPathA)

	must(t, svc.StartSkipped(latest))
	expectPlayCalls(t, p, testSvcPathA, testSvcPathC)
}

func TestSkip_FailedMoveKeepsThePendingStart(t *testing.T) {
	svc, p := skipService(t)

	v := svc.SkipTo(1)
	if got := svc.SkipTo(9); got != 0 {
		t.Errorf("SkipTo out of range = %d, want 0", got)
	}
	must(t, svc.StartSkipped(v))
	expectPlayCalls(t, p, testSvcPathA, testSvcPathB)
}

func TestSkip_FailedAdvanceKeepsThePendingStart(t *testing.T) {
	svc, p := skipService(t)

	v := svc.SkipTo(2)
	if got := svc.SkipNext(); got != 0 { // C is last, repeat off
		t.Errorf("SkipNext at the end = %d, want 0", got)
	}
	must(t, svc.StartSkipped(v))
	expectPlayCalls(t, p, testSvcPathA, testSvcPathC)
}

func TestSkip_WhileStoppedStartsNothing(t *testing.T) {
	svc, _ := abcService(t)
	if v := svc.SkipNext(); v != 0 {
		t.Errorf("SkipNext while stopped = %d, want 0", v)
	}
	if svc.QueueCurrentIndex() != 1 {
		t.Errorf("index = %d, want 1", svc.QueueCurrentIndex())
	}
}

func TestSkip_CancelledStartsNothing(t *testing.T) {
	tests := map[string]struct {
		cancel func(*testing.T, Service)
		want   []string
	}{
		"stop":                {func(t *testing.T, s Service) { must(t, s.Stop()) }, []string{testSvcPathA}},
		"stop then play":      {func(t *testing.T, s Service) { must(t, s.Stop()); must(t, s.Play()) }, []string{testSvcPathA, testSvcPathB}},
		"play":                {func(t *testing.T, s Service) { must(t, s.Play()) }, []string{testSvcPathA, testSvcPathB}},
		"jump to":             {func(t *testing.T, s Service) { must(t, s.JumpTo(2)) }, []string{testSvcPathA, testSvcPathC}},
		"next":                {func(t *testing.T, s Service) { must(t, s.Next()) }, []string{testSvcPathA, testSvcPathC}},
		"queue move to":       {func(_ *testing.T, s Service) { s.QueueMoveTo(1) }, []string{testSvcPathA}},
		"remove it":           {func(_ *testing.T, s Service) { s.RemoveTracks([]int{1}) }, []string{testSvcPathA}},
		"remove it then undo": {func(_ *testing.T, s Service) { s.RemoveTracks([]int{1}); s.Undo() }, []string{testSvcPathA}},
		"clear":               {func(_ *testing.T, s Service) { s.ClearQueue() }, []string{testSvcPathA}},
		"replace by the same paths": {func(_ *testing.T, s Service) {
			s.ReplaceTracks(Track{Path: testSvcPathA}, Track{Path: testSvcPathB}, Track{Path: testSvcPathC})
		}, []string{testSvcPathA}},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			svc, p := skipService(t)

			v := svc.SkipNext()
			tc.cancel(t, svc)
			must(t, svc.StartSkipped(v))

			expectPlayCalls(t, p, tc.want...)
		})
	}
}

func TestSkip_FollowsItsEntryAcrossEdits(t *testing.T) {
	tests := map[string]func(Service){
		"remove above": func(s Service) { s.RemoveTracks([]int{0}) },
		"move it":      func(s Service) { s.MoveTracks([]int{1}, 1) },
	}
	for name, edit := range tests {
		t.Run(name, func(t *testing.T) {
			svc, p := skipService(t)

			v := svc.SkipNext()
			edit(svc)
			must(t, svc.StartSkipped(v))

			expectPlayCalls(t, p, testSvcPathA, testSvcPathB)
		})
	}
}

func TestSkip_AFinishStartsTheEntrySkippedTo(t *testing.T) {
	modes := map[string]playlist.RepeatMode{
		"repeat off": playlist.RepeatOff,
		"repeat all": playlist.RepeatAll,
		"radio":      playlist.RepeatRadio,
	}
	paths := []string{testSvcPathA, testSvcPathB, testSvcPathC}
	for name, mode := range modes {
		for _, index := range []int{1, 2} { // to B, and to C, the last
			t.Run(name+" to "+paths[index], func(t *testing.T) {
				synctest.Test(t, func(t *testing.T) {
					svc, p := playingService(t, mode, 0, paths...)
					sub := svc.Subscribe()

					v := svc.SkipTo(index)
					finish(p) // A ends before the delay is over
					expectPlayCalls(t, p, testSvcPathA, paths[index])
					expectTrackChange(t, sub, 0, index)
					must(t, svc.StartSkipped(v))

					expectPlayCalls(t, p, testSvcPathA, paths[index])
					if p.State() != player.Playing {
						t.Errorf("state = %v, want Playing", p.State())
					}
				})
			})
		}
	}
}

// The skip cleared the preload, but the player preloads again before the delay
// is over: what follows the entry skipped to.
func TestSkip_WinsOverAGaplessSelfStart(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		svc, p := skipService(t)
		sub := svc.Subscribe()

		v := svc.SkipNext() // to B
		preload := p.PreloadFunc()()
		if preload != testSvcPathC {
			t.Fatalf("preload = %q, want %q", preload, testSvcPathC)
		}
		p.SimulateGaplessSwitch(preload)
		synctest.Wait()
		must(t, svc.StartSkipped(v))

		expectPlayCalls(t, p, testSvcPathA, testSvcPathB)
		if len(sub.TrackStarted) != 1 {
			t.Fatalf("TrackStarts = %d, want 1", len(sub.TrackStarted))
		}
		if got := (<-sub.TrackStarted).Track.Path; got != testSvcPathB {
			t.Errorf("TrackStart = %q, want %q", got, testSvcPathB)
		}
	})
}

// The player started the entry skipped to by itself, a duplicate of the track
// that follows it: the delay must not start it again.
func TestSkip_AGaplessSelfStartOnItsPathIsItsStart(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		svc, p := playingService(t, playlist.RepeatOff, 0, testSvcPathA, testSvcPathB, testSvcPathB)

		v := svc.SkipTo(1)
		p.SimulateGaplessSwitch(testSvcPathB)
		synctest.Wait()
		must(t, svc.StartSkipped(v))

		expectPlayCalls(t, p, testSvcPathA)
	})
}

func TestSkip_FailedStartOnAFinishStops(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		svc, p := skipService(t)
		sub := svc.Subscribe()
		errUnreadable := errors.New("unreadable")
		p.SetPlayError(errUnreadable)

		v := svc.SkipNext()
		finish(p)
		must(t, svc.StartSkipped(v))

		expectPlayCalls(t, p, testSvcPathA, testSvcPathB)
		expectStateChanges(t, sub, StateChange{Previous: StatePlaying, Current: StateStopped})
		expectTrackChange(t, sub, 0, 1)
		if len(sub.Error) != 1 {
			t.Fatalf("ErrorEvents = %d, want 1", len(sub.Error))
		}
		want := ErrorEvent{Operation: "play_next", Path: testSvcPathB, Err: errUnreadable}
		if got := <-sub.Error; got != want {
			t.Errorf("ErrorEvent = %+v, want %+v", got, want)
		}
	})
}

func TestSkip_FailedStartIsReturned(t *testing.T) {
	svc, p := skipService(t)
	errUnreadable := errors.New("unreadable")
	p.SetPlayError(errUnreadable)

	v := svc.SkipNext()
	if err := svc.StartSkipped(v); !errors.Is(err, errUnreadable) {
		t.Errorf("StartSkipped = %v, want %v", err, errUnreadable)
	}
}

// Repeat one only replays a track that ends by itself: asked for, the next
// track is the one that follows, the first one after the last, and the mode
// stays.
func TestRepeatOne_AskedForTheNextTrackMovesOn(t *testing.T) {
	asks := map[string]func(*testing.T, Service){
		"next":      func(t *testing.T, s Service) { must(t, s.Next()) },
		"skip next": func(t *testing.T, s Service) { must(t, s.StartSkipped(s.SkipNext())) },
	}
	queues := map[string]struct {
		paths      []string
		from, want int
	}{
		"middle":    {[]string{testSvcPathA, testSvcPathB, testSvcPathC}, 0, 1},
		"last":      {[]string{testSvcPathA, testSvcPathB, testSvcPathC}, 2, 0},
		"one track": {[]string{testSvcPathA}, 0, 0},
	}
	for askName, ask := range asks {
		for queueName, tc := range queues {
			t.Run(askName+", "+queueName, func(t *testing.T) {
				synctest.Test(t, func(t *testing.T) {
					svc, p := playingService(t, playlist.RepeatOne, tc.from, tc.paths...)
					played, asked := tc.paths[tc.from], tc.paths[tc.want]

					ask(t, svc)

					expectPlayCalls(t, p, played, asked)
					if got := svc.QueueCurrentIndex(); got != tc.want {
						t.Errorf("index = %d, want %d", got, tc.want)
					}
					if got := svc.RepeatMode(); got != RepeatOne {
						t.Errorf("mode = %v, want RepeatOne", got)
					}
					// The track asked for repeats once it ends by itself.
					finish(p)
					expectPlayCalls(t, p, played, asked, asked)
				})
			})
		}
	}
}

// The player preloads the entry skipped to, which repeats: starting it by
// itself before the delay is over is that entry's start.
func TestRepeatOne_GaplessSelfStartDuringASkipStartsTheEntrySkippedTo(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		svc, p := playingService(t, playlist.RepeatOne, 0, testSvcPathA, testSvcPathB)

		v := svc.SkipNext()
		preload := p.PreloadFunc()()
		if preload != testSvcPathB {
			t.Fatalf("preload = %q, want %q", preload, testSvcPathB)
		}
		p.SimulateGaplessSwitch(preload)
		synctest.Wait()
		must(t, svc.StartSkipped(v))

		expectPlayCalls(t, p, testSvcPathA)
		if got := svc.QueueCurrentIndex(); got != 1 {
			t.Errorf("index = %d, want 1", got)
		}
	})
}
