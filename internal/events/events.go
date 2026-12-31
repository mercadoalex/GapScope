// Package events defines the host-side CUDA API events GapScope analyzes.
package events

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
)

// Kind is the type of CUDA runtime call that was observed.
type Kind string

const (
	// KindLaunch is a kernel launch (cudaLaunchKernel).
	KindLaunch Kind = "launch"
	// KindSync is a blocking synchronization (cudaStreamSynchronize).
	KindSync Kind = "sync"
)

// Event is one observed CUDA runtime call.
//
// TsUnixNs is wall-clock time. The eBPF side records monotonic time
// (bpf_ktime_get_ns); the agent converts it before writing events.
type Event struct {
	TsUnixNs  int64  `json:"ts_unix_ns"`
	DurNs     int64  `json:"dur_ns"`
	Kind      Kind   `json:"kind"`
	Namespace string `json:"namespace,omitempty"`
	Pod       string `json:"pod"`
	GPU       string `json:"gpu"`
}

// Read parses newline-delimited JSON events. Blank lines are skipped.
func Read(r io.Reader) ([]Event, error) {
	var out []Event
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	line := 0
	for sc.Scan() {
		line++
		b := sc.Bytes()
		if len(b) == 0 {
			continue
		}
		var e Event
		if err := json.Unmarshal(b, &e); err != nil {
			return nil, fmt.Errorf("events line %d: %w", line, err)
		}
		out = append(out, e)
	}
	return out, sc.Err()
}
