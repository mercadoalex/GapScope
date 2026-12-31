package events

import (
	"strings"
	"testing"
)

func TestRead(t *testing.T) {
	in := `{"ts_unix_ns":1,"dur_ns":2,"kind":"launch","pod":"p","gpu":"g"}

{"ts_unix_ns":3,"dur_ns":4,"kind":"sync","pod":"p","gpu":"g"}
`
	evs, err := Read(strings.NewReader(in))
	if err != nil {
		t.Fatal(err)
	}
	if len(evs) != 2 || evs[0].Kind != KindLaunch || evs[1].DurNs != 4 {
		t.Fatalf("unexpected events: %+v", evs)
	}
}

func TestReadReportsLineNumber(t *testing.T) {
	_, err := Read(strings.NewReader("{}\nnot json\n"))
	if err == nil || !strings.Contains(err.Error(), "line 2") {
		t.Fatalf("err = %v, want mention of line 2", err)
	}
}
