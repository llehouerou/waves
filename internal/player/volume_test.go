package player

import (
	"math"
	"testing"

	"github.com/gopxl/beep/v2"
	"github.com/gopxl/beep/v2/effects"
)

// The gain is the cube of the level, full at 1 and none at 0.
func TestLevelToVolume_GainIsTheCubeOfTheLevel(t *testing.T) {
	one := beep.StreamerFunc(func(samples [][2]float64) (int, bool) {
		for i := range samples {
			samples[i] = [2]float64{1, 1}
		}
		return len(samples), true
	})
	for level, want := range map[float64]float64{1: 1, 0.5: 0.125, 0.1: 0.001, 0: 0} {
		volume := &effects.Volume{Streamer: one, Base: 2, Volume: levelToVolume(level)}
		var got [1][2]float64
		volume.Stream(got[:])
		if math.Abs(got[0][0]-want) > 1e-12 {
			t.Errorf("gain at %v = %v, want %v", level, got[0][0], want)
		}
	}
}
