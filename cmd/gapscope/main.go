// Command gapscope analyzes host-side CUDA launch gaps per benchmark stage.
package main

import (
	"bufio"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/mercadoalex/GapScope/internal/analyze"
	"github.com/mercadoalex/GapScope/internal/events"
	"github.com/mercadoalex/GapScope/internal/mock"
)

func main() {
	if len(os.Args) < 2 {
		usage()
	}
	var err error
	switch os.Args[1] {
	case "analyze":
		err = runAnalyze(os.Args[2:])
	case "mock":
		err = runMock(os.Args[2:])
	default:
		usage()
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "gapscope:", err)
		os.Exit(1)
	}
}

func usage() {
	fmt.Fprintln(os.Stderr, "usage: gapscope <analyze|mock> [flags]")
	os.Exit(2)
}

func runAnalyze(args []string) error {
	fs := flag.NewFlagSet("analyze", flag.ExitOnError)
	evPath := fs.String("events", "", "JSONL events file")
	stPath := fs.String("stages", "", "JSON stages file")
	minGap := fs.Duration("min-gap", time.Millisecond, "minimum launch gap to count")
	_ = fs.Parse(args)
	if *evPath == "" || *stPath == "" {
		return fmt.Errorf("--events and --stages are required")
	}

	ef, err := os.Open(*evPath)
	if err != nil {
		return err
	}
	defer ef.Close()
	evs, err := events.Read(ef)
	if err != nil {
		return err
	}

	sf, err := os.Open(*stPath)
	if err != nil {
		return err
	}
	defer sf.Close()
	stages, err := analyze.ReadStages(sf)
	if err != nil {
		return err
	}

	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	return enc.Encode(analyze.Analyze(evs, stages, minGap.Nanoseconds()))
}

func runMock(args []string) error {
	fs := flag.NewFlagSet("mock", flag.ExitOnError)
	dir := fs.String("out-dir", "out", "directory for events.jsonl and stages.json")
	_ = fs.Parse(args)
	if err := os.MkdirAll(*dir, 0o755); err != nil {
		return err
	}
	evs, stages := mock.Generate(time.Unix(1_700_000_000, 0))

	ef, err := os.Create(filepath.Join(*dir, "events.jsonl"))
	if err != nil {
		return err
	}
	w := bufio.NewWriter(ef)
	enc := json.NewEncoder(w)
	for _, e := range evs {
		if err := enc.Encode(e); err != nil {
			ef.Close()
			return err
		}
	}
	if err := w.Flush(); err != nil {
		ef.Close()
		return err
	}
	if err := ef.Close(); err != nil {
		return err
	}

	sb, err := json.MarshalIndent(stages, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(*dir, "stages.json"), sb, 0o644)
}
