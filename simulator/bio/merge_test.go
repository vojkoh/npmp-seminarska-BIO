package bio

import (
	"math"
	"reflect"
	"testing"

	"go.yaml.in/yaml/v3"
)

func TestSparseCountInput(t *testing.T) {
	var counts transitionCounts
	counts[1][0] = 9
	if err := yaml.Unmarshal([]byte("FID01: {FID02: 2, unknown: 1}"), &counts); err != nil {
		t.Fatal(err)
	}
	if counts != (transitionCounts{0: {1: 2, unknownFlat: 1}}) {
		t.Fatalf("incorrect sparse AND-to-OR matrix: %v", counts)
	}
	for _, text := range []string{
		"bad: {FID01: 1}", "FID01: {FID21: 1}", "FID02: {unknown: -1}",
		"FID01: {FID01: 1.5}", "FID02: {}", "FID02: {FID01: 2, FID01: 3}",
	} {
		if err := yaml.Unmarshal([]byte(text), &counts); err == nil {
			t.Errorf("accepted %s", text)
		}
	}
	if sumsTo(1, math.MaxUint64, 2) {
		t.Fatal("accepted wrapping counter sum")
	}
}

func TestMergeWholeUnknownPairs(t *testing.T) {
	// The lowest-ID topology contributes a later sample than the other one.
	// Cross-fragment ties there must still choose the smaller sample ID.
	m, err := NewAnalysisMerger(SimulationOptions{Topologies: 2, ParameterSets: 6}, 42, 3)
	if err != nil {
		t.Fatal(err)
	}
	serial := newAnalysis()
	parts := []*analysis{newAnalysis(), newAnalysis(), newAnalysis()}
	for i, id := range m.selected {
		for sample := range 6 {
			value := float64(i*6 + sample)
			trace := make([]float64, timeCount)
			trace[0] = value
			unknown := runResult{class: "unknown", trace: trace}
			if (i == 0 && sample >= 2) || (i == 1 && sample < 2) {
				distance := 0.2
				unknown.distance = &distance
			}
			failed := runResult{rejection: "solver_failed", baseline: &baselineDiagnostics{A: value}}
			p := pairResult{topologyID: id, parameterSetID: sample, runs: [2]runResult{unknown, failed}}
			if err := serial.add(p); err != nil {
				t.Fatal(err)
			}
			if err := parts[sample%3].add(p); err != nil {
				t.Fatal(err)
			}
		}
	}
	for _, i := range []int{1, 0, 2} {
		dir := t.TempDir()
		if err := parts[i].write(dir); err != nil {
			t.Fatal(err)
		}
		if err := m.Add(dir, i, i+1); err != nil {
			t.Fatal(err)
		}
	}
	if !reflect.DeepEqual(m.total, serial) {
		t.Fatal("merged analysis differs from serial analysis")
	}
	got := m.total.examples.document().Examples
	if len(got) != 2 || got[0].SampleID != 0 || got[1].SampleID != 2 ||
		got[0].AND.UnknownReason != "flat" || got[1].AND.UnknownReason != "dtw" ||
		got[1].AND.Trace[0] != 2 || got[1].OR.Baseline.A != 2 {
		t.Fatalf("expected the two complete winning pairs, got %+v", got)
	}
}
