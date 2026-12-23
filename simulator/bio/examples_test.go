package bio

import (
	"fmt"
	"reflect"
	"slices"
	"testing"

	"go.yaml.in/yaml/v3"
)

func TestExampleSelectionIsBoundedAndOrderIndependent(t *testing.T) {
	const outcomes = 25
	const pairs = outcomes * outcomes
	newRun := func(outcome, sample, rule int) runResult {
		if outcome >= 22 {
			return runResult{rejection: [...]SimulationError{"baseline_low", "baseline_unsettled", "solver_failed"}[outcome-22]}
		}
		trace := make([]float64, timeCount)
		for i := range trace {
			trace[i] = float64(2*sample+rule) + 2.5
			if outcome != 20 {
				trace[i] += float64(i) / 100
			}
		}
		distance := 0.02
		switch outcome {
		case 20:
			return runResult{class: "unknown", trace: trace}
		case 21:
			distance = 0.15
			return runResult{class: "unknown", trace: trace, distance: &distance}
		default:
			return runResult{class: fmt.Sprintf("FID%02d", outcome+1), trace: trace, distance: &distance}
		}
	}
	var candidates []pairResult
	// Each key sees a smaller topology win despite its larger sample ID, and
	// the smallest sample ID win within that topology.
	for _, ids := range [][2]int{{3, 0}, {2, 2 * pairs}, {2, pairs}} {
		for i := range pairs {
			sample := ids[1] + i
			candidates = append(candidates, pairResult{
				topologyID: ids[0], parameterSetID: sample,
				runs: [2]runResult{newRun(i/outcomes, sample, 0), newRun(i%outcomes, sample, 1)},
			})
		}
	}

	var first exampleDocument
	for _, reversed := range []bool{false, true} {
		if reversed {
			slices.Reverse(candidates)
		}
		a := newAnalysis()
		for _, pair := range candidates {
			if err := a.add(pair); err != nil {
				t.Fatal(err)
			}
			if len(a.examples) > pairs {
				t.Fatalf("retained %d pairs, want at most %d", len(a.examples), pairs)
			}
		}
		doc := a.examples.document()
		if len(doc.Examples) != pairs {
			t.Fatalf("retained %d pairs, want %d", len(doc.Examples), pairs)
		}
		for i, p := range doc.Examples {
			if p.TopologyID != 2 || p.SampleID != pairs+i {
				t.Fatalf("unexpected winning IDs at index %d: %d/%d", i, p.TopologyID, p.SampleID)
			}
			if !slices.Equal(p.AND.Trace, newRun(i/outcomes, p.SampleID, 0).trace) ||
				!slices.Equal(p.OR.Trace, newRun(i%outcomes, p.SampleID, 1).trace) {
				t.Fatalf("the winning pair %d contains a different trace", p.SampleID)
			}
		}
		for _, r := range []ruleCounts{a.Rules.AND, a.Rules.OR} {
			if r.UnknownCounts != (unknownCounts{Flat: 75, DTW: 75}) || r.Classes[unknownFlat] != 150 {
				t.Fatalf("unexpected rule unknown counts: %+v", r)
			}
		}
		topology := a.PerTopology[2]
		if got := topology.Rules.OR.UnknownCounts; got != (unknownCounts{Flat: 50, DTW: 50}) {
			t.Fatalf("unexpected per-topology unknown counts: %+v", got)
		}
		if got := topology.BothSuccessfulClasses.OR[unknownFlat]; got != 88 {
			t.Fatalf("got %d mutually successful OR unknowns, want 88", got)
		}
		if reversed && !reflect.DeepEqual(doc, first) {
			t.Fatal("selected examples differ with reversed arrivals")
		}
		first = doc
	}
}

func TestExampleRunYAMLFields(t *testing.T) {
	zero, distance := 0.0, 0.15
	trace := make([]float64, timeCount)
	for _, tc := range []struct {
		name string
		run  runResult
		want map[string]any
	}{
		{"known zero distance", runResult{class: "FID01", distance: &zero, trace: trace},
			map[string]any{"status": "ok", "class": "FID01", "dtw": 0}},
		{"flat unknown", runResult{class: "unknown", trace: trace},
			map[string]any{"status": "ok", "class": "unknown", "unknown_reason": "flat"}},
		{"DTW unknown", runResult{class: "unknown", distance: &distance, trace: trace},
			map[string]any{"status": "ok", "class": "unknown", "unknown_reason": "dtw", "dtw": distance}},
		{"no baseline available", runResult{rejection: "solver_failed"},
			map[string]any{"status": "solver_failed"}},
		{"baseline available", runResult{rejection: "solver_failed", baseline: &baselineDiagnostics{A: 1.25}},
			map[string]any{"status": "solver_failed", "baseline": map[string]any{"A": 1.25, "B": 0, "C": 0, "max_abs_derivative": 0}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			outcome, err := runCategory(tc.run)
			if err != nil {
				t.Fatal(err)
			}
			data, err := yaml.Marshal(newExampleRun(tc.run, outcome))
			if err != nil {
				t.Fatal(err)
			}
			var got map[string]any
			if err := yaml.Unmarshal(data, &got); err != nil {
				t.Fatal(err)
			}
			if tc.run.trace != nil {
				if points, ok := got["trace"].([]any); !ok || len(points) != timeCount {
					t.Fatalf("invalid trace field: %v", got["trace"])
				}
				delete(got, "trace")
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("YAML fields = %v, want %v", got, tc.want)
			}
		})
	}
}
