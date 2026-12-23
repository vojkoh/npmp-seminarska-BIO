package tests

import (
	"bytes"
	"path/filepath"
	"testing"

	"go.yaml.in/yaml/v3"
)

type ruleSummary struct {
	Attempted uint64
	Statuses  map[string]uint64
	Classes   map[string]uint64
}

type transitionSummary struct {
	RowRule    string `yaml:"row_rule"`
	ColumnRule string `yaml:"column_rule"`
	Counts     map[string]map[string]uint64
}

type runSummary struct {
	TotalPairs       uint64 `yaml:"total_pairs"`
	Rules            map[string]ruleSummary
	PairedOutcomes   map[string]uint64              `yaml:"paired_outcomes"`
	TransitionMatrix transitionSummary              `yaml:"transition_matrix"`
	PerTopology      map[int]map[string]ruleSummary `yaml:"per_topology"`
}

func readSummary(t *testing.T, output string) runSummary {
	t.Helper()
	var summary runSummary
	decoder := yaml.NewDecoder(bytes.NewReader(fileBytes(t, filepath.Join(output, "summary.yaml"))))
	decoder.KnownFields(true)
	if err := decoder.Decode(&summary); err != nil {
		t.Fatal(err)
	}
	if len(summary.PairedOutcomes) != 4 {
		t.Fatalf("expected four paired outcomes, got %v", summary.PairedOutcomes)
	}
	var pairs uint64
	for _, key := range []string{"both_succeeded", "only_and_succeeded", "only_or_succeeded", "neither_succeeded"} {
		count, ok := summary.PairedOutcomes[key]
		if !ok {
			t.Fatalf("missing paired outcome %s", key)
		}
		pairs += count
	}
	if pairs != summary.TotalPairs {
		t.Fatalf("paired outcomes sum to %d, want %d", pairs, summary.TotalPairs)
	}
	matrix := summary.TransitionMatrix
	if matrix.RowRule != "AND" || matrix.ColumnRule != "OR" || matrix.Counts == nil {
		t.Fatalf("invalid transition matrix: %+v", matrix)
	}
	var transitions uint64
	for and, row := range matrix.Counts {
		if len(row) == 0 {
			t.Fatalf("empty transition row for %s", and)
		}
		for or, count := range row {
			if count == 0 {
				t.Fatalf("zero transition count for %s to %s", and, or)
			}
			transitions += count
		}
	}
	if transitions != summary.PairedOutcomes["both_succeeded"] {
		t.Fatalf("transition counts sum to %d, want %d", transitions, summary.PairedOutcomes["both_succeeded"])
	}
	return summary
}

func checkRuleTotals(t *testing.T, rules map[string]ruleSummary, want uint64) {
	t.Helper()
	if len(rules) != 2 {
		t.Fatalf("expected two rules, got %v", rules)
	}
	for _, logic := range []string{"AND", "OR"} {
		r := rules[logic]
		if r.Attempted != want || len(r.Statuses) != 4 || r.Classes == nil {
			t.Fatalf("%s: expected %d attempts, 4 statuses and a class map; got %+v", logic, want, r)
		}
		var statuses, classes uint64
		for _, key := range []string{"ok", "baseline_low", "baseline_unsettled", "solver_failed"} {
			count, ok := r.Statuses[key]
			if !ok {
				t.Fatalf("%s: missing status %s", logic, key)
			}
			statuses += count
		}
		for label, count := range r.Classes {
			if count == 0 {
				t.Fatalf("%s: zero count for class %s", logic, label)
			}
			classes += count
		}
		if statuses != want || classes != r.Statuses["ok"] {
			t.Fatalf("%s: counts do not reconcile: %+v", logic, r)
		}
	}
}
