package analyze

import (
	"testing"
	"time"

	"github.com/mercadoalex/GapScope/internal/events"
)

func launch(ts, dur int64) events.Event {
	return events.Event{TsUnixNs: ts, DurNs: dur, Kind: events.KindLaunch, Pod: "p", GPU: "g"}
}

func TestGapsAndStageWindow(t *testing.T) {
	ms := int64(time.Millisecond)
	evs := []events.Event{
		launch(0, 0),
		launch(1*ms, 0),  // gap 1ms
		launch(11*ms, 0), // gap 10ms
		launch(50*ms, 0), // outside the stage below
		{TsUnixNs: 12 * ms, DurNs: 5 * ms, Kind: events.KindSync, Pod: "p", GPU: "g"},
	}
	stages := []Stage{{Name: "s", StartUnixNs: 0, EndUnixNs: 20 * ms}}

	res := Analyze(evs, stages, 5*ms)
	if len(res) != 1 || len(res[0].Groups) != 1 {
		t.Fatalf("unexpected result shape: %+v", res)
	}
	g := res[0].Groups[0]
	if g.Launches != 3 {
		t.Errorf("launches = %d, want 3", g.Launches)
	}
	if g.Gaps != 1 || g.GapTotalNs != 10*ms || g.GapP99Ns != 10*ms {
		t.Errorf("gaps = %d total=%d p99=%d, want 1/10ms/10ms", g.Gaps, g.GapTotalNs, g.GapP99Ns)
	}
	if want := 0.5; g.GapFraction != want {
		t.Errorf("gap fraction = %v, want %v", g.GapFraction, want)
	}
	if g.Syncs != 1 || g.SyncTotalNs != 5*ms || g.SyncP99Ns != 5*ms {
		t.Errorf("sync = %d total=%d p99=%d", g.Syncs, g.SyncTotalNs, g.SyncP99Ns)
	}
}

func TestOverlappingLaunchesAreNotGaps(t *testing.T) {
	evs := []events.Event{launch(0, 100), launch(50, 0)}
	res := Analyze(evs, []Stage{{Name: "s", StartUnixNs: 0, EndUnixNs: 1000}}, 0)
	if g := res[0].Groups[0]; g.Gaps != 0 {
		t.Errorf("gaps = %d, want 0", g.Gaps)
	}
}
