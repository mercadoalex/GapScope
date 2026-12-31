// Package analyze attributes host-side CUDA launch gaps and sync waits to
// benchmark stage windows.
//
// A "gap" is the time between the end of one kernel-launch call and the start
// of the next one, for the same pod and GPU. It measures how long the host
// failed to submit work. It is a host-side signal: it does not prove the
// device was idle (that needs CUPTI/DCGM data).
package analyze

import (
	"encoding/json"
	"io"
	"math"
	"sort"

	"github.com/mercadoalex/GapScope/internal/events"
)

// Stage is a benchmark time window, e.g. one load stage of an inference-perf run.
type Stage struct {
	Name        string `json:"name"`
	StartUnixNs int64  `json:"start_unix_ns"`
	EndUnixNs   int64  `json:"end_unix_ns"`
}

// ReadStages parses a JSON array of stages.
func ReadStages(r io.Reader) ([]Stage, error) {
	var s []Stage
	if err := json.NewDecoder(r).Decode(&s); err != nil {
		return nil, err
	}
	return s, nil
}

// GroupResult is the per pod+GPU summary within one stage.
type GroupResult struct {
	Namespace   string  `json:"namespace,omitempty"`
	Pod         string  `json:"pod"`
	GPU         string  `json:"gpu"`
	Launches    int     `json:"launches"`
	Gaps        int     `json:"gaps"`
	GapTotalNs  int64   `json:"gap_total_ns"`
	GapFraction float64 `json:"gap_fraction"`
	GapP99Ns    int64   `json:"gap_p99_ns"`
	Syncs       int     `json:"syncs"`
	SyncTotalNs int64   `json:"sync_total_ns"`
	SyncP99Ns   int64   `json:"sync_p99_ns"`
}

// StageResult is the analysis of one stage.
type StageResult struct {
	Name     string        `json:"name"`
	WindowNs int64         `json:"window_ns"`
	Groups   []GroupResult `json:"groups"`
}

type key struct{ ns, pod, gpu string }

// Analyze assigns events to stages by start timestamp ([start, end)) and
// computes launch gaps of at least minGapNs plus sync-wait statistics.
func Analyze(evs []events.Event, stages []Stage, minGapNs int64) []StageResult {
	out := make([]StageResult, 0, len(stages))
	for _, st := range stages {
		groups := map[key][]events.Event{}
		for _, e := range evs {
			if e.TsUnixNs >= st.StartUnixNs && e.TsUnixNs < st.EndUnixNs {
				k := key{e.Namespace, e.Pod, e.GPU}
				groups[k] = append(groups[k], e)
			}
		}
		res := StageResult{Name: st.Name, WindowNs: st.EndUnixNs - st.StartUnixNs, Groups: []GroupResult{}}
		for k, ge := range groups {
			res.Groups = append(res.Groups, summarize(k, ge, res.WindowNs, minGapNs))
		}
		sort.Slice(res.Groups, func(i, j int) bool {
			a, b := res.Groups[i], res.Groups[j]
			if a.Namespace != b.Namespace {
				return a.Namespace < b.Namespace
			}
			if a.Pod != b.Pod {
				return a.Pod < b.Pod
			}
			return a.GPU < b.GPU
		})
		out = append(out, res)
	}
	return out
}

func summarize(k key, ge []events.Event, windowNs, minGapNs int64) GroupResult {
	sort.Slice(ge, func(i, j int) bool { return ge[i].TsUnixNs < ge[j].TsUnixNs })
	g := GroupResult{Namespace: k.ns, Pod: k.pod, GPU: k.gpu}
	var gaps, syncs []int64
	var prevEnd int64
	havePrev := false
	for _, e := range ge {
		switch e.Kind {
		case events.KindLaunch:
			g.Launches++
			if havePrev {
				if gap := e.TsUnixNs - prevEnd; gap >= minGapNs && gap > 0 {
					gaps = append(gaps, gap)
					g.GapTotalNs += gap
				}
			}
			prevEnd = e.TsUnixNs + e.DurNs
			havePrev = true
		case events.KindSync:
			g.Syncs++
			g.SyncTotalNs += e.DurNs
			syncs = append(syncs, e.DurNs)
		}
	}
	g.Gaps = len(gaps)
	if windowNs > 0 {
		g.GapFraction = float64(g.GapTotalNs) / float64(windowNs)
	}
	g.GapP99Ns = percentile(gaps, 99)
	g.SyncP99Ns = percentile(syncs, 99)
	return g
}

// percentile returns the nearest-rank percentile of v, or 0 if v is empty.
func percentile(v []int64, p float64) int64 {
	if len(v) == 0 {
		return 0
	}
	s := append([]int64(nil), v...)
	sort.Slice(s, func(i, j int) bool { return s[i] < s[j] })
	idx := int(math.Ceil(p/100*float64(len(s)))) - 1
	if idx < 0 {
		idx = 0
	}
	return s[idx]
}
