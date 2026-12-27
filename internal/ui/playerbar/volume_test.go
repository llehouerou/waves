package playerbar

import (
	"strings"
	"testing"

	"github.com/llehouerou/waves/internal/ui/testutil"
)

// The level is kept as a step leaves it, so the percent shown is the only rounding:
// it rounds to the nearest percent, and nowhere else in waves does.
func TestRenderVolumeCompact_RoundsThePercent(t *testing.T) {
	for _, c := range []struct {
		level float64
		want  string
	}{{0.729, "73%"}, {0.7249, "72%"}, {0.99, "99%"}, {1, "100%"}} {
		if got := testutil.StripANSI(RenderVolumeCompact(c.level, false)); !strings.Contains(got, c.want) {
			t.Errorf("level %v shown as %q, want %s", c.level, got, c.want)
		}
	}
}
