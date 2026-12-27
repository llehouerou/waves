package player

import (
	"testing"

	"github.com/gopxl/beep/v2"
	"github.com/gopxl/beep/v2/effects"
)

func TestLevelToVolume_ZeroIsSilence(t *testing.T) {
	one := beep.StreamerFunc(func(samples [][2]float64) (int, bool) {
		for i := range samples {
			samples[i] = [2]float64{1, 1}
		}
		return len(samples), true
	})
	for level, want := range map[float64]float64{1: 1, 0.5: 0.5, 0: 0} {
		volume := &effects.Volume{Streamer: one, Base: 2, Volume: (&Player{}).levelToVolume(level)}
		var got [1][2]float64
		volume.Stream(got[:])
		if got[0][0] != want {
			t.Errorf("gain at %v = %v, want %v", level, got[0][0], want)
		}
	}
}
