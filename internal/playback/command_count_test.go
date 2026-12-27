package playback

import "testing"

// The commands that cancel a replace still being read are counted; what only
// edits the queue around them, moves within the track or changes a mode is not.
func TestCommandCount(t *testing.T) {
	cases := []struct {
		name    string
		do      func(s Service)
		counted bool
	}{
		{"play", func(s Service) { _ = s.Play() }, true},
		{"pause", func(s Service) { _ = s.Pause() }, true},
		{"resume", func(s Service) { _ = s.Resume() }, true}, // MPRIS Play on a paused player
		{"toggle", func(s Service) { _ = s.Toggle() }, true},
		{"stop", func(s Service) { _ = s.Stop() }, true},
		{"next", func(s Service) { _ = s.Next() }, true},
		{"previous at the start", func(s Service) { _ = s.Previous() }, true},
		{"jump", func(s Service) { _ = s.JumpTo(1) }, true},
		{"skip to", func(s Service) { s.SkipTo(1) }, true},
		{"skip next", func(s Service) { s.SkipNext() }, true},
		{"queue move", func(s Service) { s.QueueMoveTo(1) }, true},
		{"replace", func(s Service) { s.ReplaceTracks(Track{Path: testSvcPathC}) }, true},
		{"clear", func(s Service) { s.ClearQueue() }, true},
		{"undo", func(s Service) { s.Undo() }, true},
		{"redo with nothing to redo", func(s Service) { s.Redo() }, true},

		{"start skipped", func(s Service) { _ = s.StartSkipped(1) }, false},
		{"add", func(s Service) { s.AddTracks(Track{Path: testSvcPathC}) }, false},
		{"remove", func(s Service) { s.RemoveTracks([]int{1}) }, false},
		{"move", func(s Service) { s.MoveTracks([]int{1}, -1) }, false},
		{"seek", func(s Service) { _ = s.Seek(1) }, false},
		{"seek to", func(s Service) { _ = s.SeekTo(1) }, false},
		{"repeat mode", func(s Service) { s.CycleRepeatMode() }, false},
		{"shuffle", func(s Service) { s.ToggleShuffle() }, false},
		{"radio resume", func(s Service) { _ = s.ResumeAfterRunOut() }, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			svc := newEditTestService(t, 0, testSvcPathA, testSvcPathB)
			before := svc.CommandCount()

			c.do(svc)

			if got := svc.CommandCount() != before; got != c.counted {
				t.Errorf("counted = %v, want %v", got, c.counted)
			}
		})
	}
}
