package integration

import (
	"bytes"
	"path/filepath"
	"testing"

	"go.yaml.in/yaml/v3"
)

type ruleSummary struct {
	Attempted     uint64
	Statuses      map[string]uint64
	Classes       map[string]uint64
	UnknownCounts map[string]uint64 `yaml:"unknown_counts"`
}

type transitionSummary struct {
	RowRule    string `yaml:"row_rule"`
	ColumnRule string `yaml:"column_rule"`
	Counts     map[string]map[string]uint64
}

type runSummary struct {
	TotalPairs       uint64 `yaml:"total_pairs"`
	Rules            map[string]ruleSummary
	PairedOutcomes   map[string]uint64       `yaml:"paired_outcomes"`
	TransitionMatrix transitionSummary       `yaml:"transition_matrix"`
	PerTopology      map[int]topologySummary `yaml:"per_topology"`
}

type topologySummary struct {
	AND                   ruleSummary                  `yaml:"AND"`
	OR                    ruleSummary                  `yaml:"OR"`
	PairedOutcomes        map[string]uint64            `yaml:"paired_outcomes"`
	BothSuccessfulClasses map[string]map[string]uint64 `yaml:"both_successful_classes"`
}

func (s topologySummary) rules() map[string]ruleSummary {
	return map[string]ruleSummary{"AND": s.AND, "OR": s.OR}
}

func readSummary(t *testing.T, output string) runSummary {
	t.Helper()
	var summary runSummary
	decoder := yaml.NewDecoder(bytes.NewReader(fileBytes(t, filepath.Join(output, "summary.yaml"))))
	decoder.KnownFields(true)
	if err := decoder.Decode(&summary); err != nil {
		t.Fatal(err)
	}
	checkPairedOutcomes(t, summary.PairedOutcomes, summary.TotalPairs)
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

func checkPairedOutcomes(t *testing.T, outcomes map[string]uint64, want uint64) {
	t.Helper()
	keys := []string{"both_succeeded", "only_and_succeeded", "only_or_succeeded", "neither_succeeded"}
	if len(outcomes) != len(keys) {
		t.Fatalf("expected four paired outcomes, got %v", outcomes)
	}
	var pairs uint64
	for _, key := range keys {
		count, ok := outcomes[key]
		if !ok {
			t.Fatalf("missing paired outcome %s", key)
		}
		pairs += count
	}
	if pairs != want {
		t.Fatalf("paired outcomes sum to %d, want %d", pairs, want)
	}
}

func checkTopologyTotals(t *testing.T, s topologySummary, want uint64) {
	t.Helper()
	rules := s.rules()
	checkRuleTotals(t, rules, want)
	checkPairedOutcomes(t, s.PairedOutcomes, want)
	both := s.PairedOutcomes["both_succeeded"]
	if both+s.PairedOutcomes["only_and_succeeded"] != s.AND.Statuses["ok"] ||
		both+s.PairedOutcomes["only_or_succeeded"] != s.OR.Statuses["ok"] {
		t.Fatalf("topology success counts do not reconcile: %+v", s)
	}
	if len(s.BothSuccessfulClasses) != 2 {
		t.Fatalf("expected AND and OR mutual class counts, got %v", s.BothSuccessfulClasses)
	}
	for rule, all := range rules {
		mutual := s.BothSuccessfulClasses[rule]
		if mutual == nil {
			t.Fatalf("%s: missing mutual class map", rule)
		}
		var sum uint64
		for class, count := range mutual {
			if count == 0 || count > all.Classes[class] {
				t.Fatalf("%s: invalid mutual count %d for %s", rule, count, class)
			}
			sum += count
		}
		if sum != both {
			t.Fatalf("%s: mutual classes sum to %d, want %d", rule, sum, both)
		}
	}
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
		flat, hasFlat := r.UnknownCounts["flat"]
		dtw, hasDTW := r.UnknownCounts["dtw"]
		if !hasFlat || !hasDTW || len(r.UnknownCounts) != 2 || flat+dtw != r.Classes["unknown"] {
			t.Fatalf("%s: unknown counts do not reconcile: %+v", logic, r)
		}
	}
}
