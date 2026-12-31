// Package mock generates deterministic synthetic events so the analysis
// pipeline can be exercised without a GPU or Linux.
package mock

import (
	"time"

	"github.com/mercadoalex/GapScope/internal/analyze"
	"github.com/mercadoalex/GapScope/internal/events"
)

// Generate returns three 2-second stages for one pod/GPU. Kernels launch every
// 1 ms (20 us call time). Stage "stage_1" additionally has a 15 ms host stall
// every 100 launches, which GapScope should surface as launch gaps.
func Generate(start time.Time) ([]events.Event, []analyze.Stage) {
	const (
		stageNs  = int64(2 * time.Second)
		periodNs = int64(time.Millisecond)
		callNs   = int64(20 * time.Microsecond)
		stallNs  = int64(15 * time.Millisecond)
	)
	t0 := start.UnixNano()
	var evs []events.Event
	var stages []analyze.Stage
	names := []string{"stage_0", "stage_1", "stage_2"}
	for i, name := range names {
		begin := t0 + int64(i)*stageNs
		end := begin + stageNs
		stages = append(stages, analyze.Stage{Name: name, StartUnixNs: begin, EndUnixNs: end})
		ts := begin
		for n := 1; ts < end-periodNs; n++ {
			evs = append(evs, events.Event{
				TsUnixNs: ts, DurNs: callNs, Kind: events.KindLaunch,
				Namespace: "inference", Pod: "vllm-0", GPU: "GPU-0",
			})
			if n%50 == 0 {
				evs = append(evs, events.Event{
					TsUnixNs: ts + callNs, DurNs: 200 * int64(time.Microsecond), Kind: events.KindSync,
					Namespace: "inference", Pod: "vllm-0", GPU: "GPU-0",
				})
			}
			ts += periodNs
			if name == "stage_1" && n%100 == 0 {
				ts += stallNs
			}
		}
	}
	return evs, stages
}
