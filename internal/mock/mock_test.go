package mock

import (
	"testing"
	"time"

	"github.com/mercadoalex/GapScope/internal/analyze"
)

func TestStageWithStallShowsLargerGapFraction(t *testing.T) {
	evs, stages := Generate(time.Unix(1_700_000_000, 0))
	res := analyze.Analyze(evs, stages, int64(5*time.Millisecond))
	frac := map[string]float64{}
	for _, r := range res {
		frac[r.Name] = r.Groups[0].GapFraction
	}
	if frac["stage_0"] != 0 || frac["stage_2"] != 0 {
		t.Errorf("clean stages should have no gaps: %v", frac)
	}
	if frac["stage_1"] <= 0.05 {
		t.Errorf("stage_1 gap fraction = %v, want > 0.05", frac["stage_1"])
	}
}
