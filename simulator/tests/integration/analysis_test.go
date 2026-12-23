package integration

import (
	"maps"
	"path/filepath"
	"reflect"
	"testing"

	"npmp-bio/bio"
)

func TestPairedAnalysis(t *testing.T) {
	output := filepath.Join(t.TempDir(), "run")
	sim := bio.SimulationOptions{Topologies: 8, ParameterSets: 4}
	if err := bio.Run(output, sim, 42, bio.ExecutionOptions{Workers: 4, Frags: 1}); err != nil {
		t.Fatal(err)
	}
	summary := readSummary(t, output)
	if summary.TotalPairs != 32 || len(summary.PerTopology) != 8 {
		t.Fatalf("got %d pairs across %d topologies, want 32 across 8", summary.TotalPairs, len(summary.PerTopology))
	}
	checkRuleTotals(t, summary.Rules, 32)
	for _, topology := range summary.PerTopology {
		checkTopologyTotals(t, topology, 4)
	}

	wantRules := map[string]ruleSummary{
		"AND": {
			Attempted:     32,
			Statuses:      map[string]uint64{"ok": 12, "baseline_low": 19, "baseline_unsettled": 1, "solver_failed": 0},
			Classes:       map[string]uint64{"FID01": 1, "FID02": 4, "FID03": 2, "FID04": 4, "FID20": 1},
			UnknownCounts: map[string]uint64{"flat": 0, "dtw": 0},
		},
		"OR": {
			Attempted:     32,
			Statuses:      map[string]uint64{"ok": 31, "baseline_low": 1, "baseline_unsettled": 0, "solver_failed": 0},
			Classes:       map[string]uint64{"FID01": 3, "FID02": 12, "FID03": 4, "FID04": 9, "unknown": 3},
			UnknownCounts: map[string]uint64{"flat": 3, "dtw": 0},
		},
	}
	if !reflect.DeepEqual(summary.Rules, wantRules) {
		t.Errorf("global rule counts = %+v, want %+v", summary.Rules, wantRules)
	}
	wantOutcomes := map[string]uint64{"both_succeeded": 11, "only_and_succeeded": 1, "only_or_succeeded": 20, "neither_succeeded": 0}
	if !maps.Equal(summary.PairedOutcomes, wantOutcomes) {
		t.Errorf("paired outcomes = %v, want %v", summary.PairedOutcomes, wantOutcomes)
	}
	wantTransitions := map[string]map[string]uint64{
		"FID01": {"FID01": 1},
		"FID02": {"FID02": 3, "FID04": 1},
		"FID03": {"FID03": 2},
		"FID04": {"FID04": 2, "unknown": 2},
	}
	if got := summary.TransitionMatrix.Counts; !reflect.DeepEqual(got, wantTransitions) {
		t.Errorf("AND-to-OR transitions = %v, want %v", got, wantTransitions)
	}
	wantMutual := map[string]map[string]uint64{"AND": {}, "OR": {}}
	for and, row := range wantTransitions {
		for or, count := range row {
			wantMutual["AND"][and] += count
			wantMutual["OR"][or] += count
		}
	}
	gotMutual := map[string]map[string]uint64{"AND": {}, "OR": {}}
	gotOutcomes := make(map[string]uint64)
	for _, topology := range summary.PerTopology {
		for outcome, count := range topology.PairedOutcomes {
			gotOutcomes[outcome] += count
		}
		for rule, classes := range topology.BothSuccessfulClasses {
			for class, count := range classes {
				gotMutual[rule][class] += count
			}
		}
	}
	if !reflect.DeepEqual(gotMutual, wantMutual) || !maps.Equal(gotOutcomes, wantOutcomes) {
		t.Errorf("per-topology counts do not reconcile: mutual %v, outcomes %v", gotMutual, gotOutcomes)
	}
	wantTopology := map[string]ruleSummary{
		"AND": {
			Attempted:     4,
			Statuses:      map[string]uint64{"ok": 2, "baseline_low": 2, "baseline_unsettled": 0, "solver_failed": 0},
			Classes:       map[string]uint64{"FID04": 2},
			UnknownCounts: map[string]uint64{"flat": 0, "dtw": 0},
		},
		"OR": {
			Attempted:     4,
			Statuses:      map[string]uint64{"ok": 4, "baseline_low": 0, "baseline_unsettled": 0, "solver_failed": 0},
			Classes:       map[string]uint64{"FID02": 1, "unknown": 3},
			UnknownCounts: map[string]uint64{"flat": 3, "dtw": 0},
		},
	}
	if got := summary.PerTopology[4346].rules(); !reflect.DeepEqual(got, wantTopology) {
		t.Errorf("topology 4346 rule counts = %+v, want %+v", got, wantTopology)
	}
	var rawAboveOne, flat, unsettled bool
	for _, p := range readExamples(t, output) {
		for _, r := range []exampleRule{p.AND, p.OR} {
			flat = flat || r.UnknownReason == "flat"
			unsettled = unsettled || r.Status == "baseline_unsettled"
			for _, concentration := range r.Trace {
				rawAboveOne = rawAboveOne || concentration > 1
			}
		}
	}
	if !rawAboveOne || !flat || !unsettled {
		t.Errorf("expected raw values above 1 and examples of flat and unsettled responses")
	}
}

func TestAnalysisRetainsFullyRejectedTopology(t *testing.T) {
	output := filepath.Join(t.TempDir(), "run")
	sim := bio.SimulationOptions{Topologies: 1, ParameterSets: 1}
	if err := bio.Run(output, sim, 4, bio.ExecutionOptions{Workers: 1, Frags: 1}); err != nil {
		t.Fatal(err)
	}
	summary := readSummary(t, output)
	if summary.TotalPairs != 1 || summary.PairedOutcomes["neither_succeeded"] != 1 || len(summary.PerTopology) != 1 {
		t.Fatalf("expected one fully rejected topology, got %+v", summary)
	}
	topology := summary.PerTopology[8914]
	checkTopologyTotals(t, topology, 1)
	for _, rules := range []map[string]ruleSummary{summary.Rules, topology.rules()} {
		checkRuleTotals(t, rules, 1)
		for logic, rule := range rules {
			if rule.Statuses["baseline_low"] != 1 || len(rule.Classes) != 0 {
				t.Errorf("%s: expected one baseline rejection and no classes, got %+v", logic, rule)
			}
		}
	}
}
