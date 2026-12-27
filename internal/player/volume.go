package player

import (
	"math"

	"github.com/gopxl/beep/v2/speaker"
)

// SetVolume sets the volume level (0.0 to 1.0).
// If muted, only stores the level without applying it.
func (p *Player) SetVolume(level float64) {
	// Clamp to valid range
	if level < 0 {
		level = 0
	}
	if level > 1 {
		level = 1
	}

	p.volMu.Lock()
	p.volumeLevel = level
	muted := p.muted
	p.volMu.Unlock()

	// Apply if not muted and volume effect exists
	if !muted && p.volume != nil {
		speaker.Lock()
		p.volume.Volume = levelToVolume(level)
		speaker.Unlock()
	}
}

// Volume returns the current volume level (0.0 to 1.0).
func (p *Player) Volume() float64 {
	p.volMu.RLock()
	defer p.volMu.RUnlock()
	return p.volumeLevel
}

// SetMuted sets the muted state.
// When unmuted, restores the previous volume level.
func (p *Player) SetMuted(muted bool) {
	p.volMu.Lock()
	p.muted = muted
	p.volMu.Unlock()

	if p.volume != nil {
		speaker.Lock()
		p.volume.Silent = muted
		speaker.Unlock()
	}
}

// Muted returns true if audio is muted.
func (p *Player) Muted() bool {
	p.volMu.RLock()
	defer p.volMu.RUnlock()
	return p.muted
}

// levelToVolume converts a level, 0 to 1, to the Volume of beep's effect, whose
// gain is 2^Volume. The gain is the cube of the level, closer to how loud a
// sound is heard than the level itself, which left nothing to hear between a
// loud 10% and silence. 0 gives -Inf, silence.
func levelToVolume(level float64) float64 {
	return 3 * math.Log2(level)
}
