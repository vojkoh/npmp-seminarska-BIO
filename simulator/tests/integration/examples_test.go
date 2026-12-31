package integration

import (
	"bytes"
	"math"
	"path/filepath"
	"testing"

	"go.yaml.in/yaml/v3"
	"npmp-bio/bio"
)

type exampleBaseline struct {
	A                float64 `yaml:"A"`
	B                float64 `yaml:"B"`
	C                float64 `yaml:"C"`
	MaxAbsDerivative float64 `yaml:"max_abs_derivative"`
}

type exampleRule struct {
	Status        string
	Class         string
	UnknownReason string `yaml:"unknown_reason"`
	DTW           *float64
	Trace         []float64
	Baseline      *exampleBaseline
}

func (r exampleRule) outcome() string {
	if r.Status != "ok" {
		return r.Status
	}
	if r.Class == "unknown" {
		return "unknown_" + r.UnknownReason
	}
	return r.Class
}

type savedPair struct {
	TopologyID int         `yaml:"topology_id"`
	SampleID   int         `yaml:"sample_id"`
	AND        exampleRule `yaml:"AND"`
	OR         exampleRule `yaml:"OR"`
}

func (p savedPair) outcomes() [2]string { return [2]string{p.AND.outcome(), p.OR.outcome()} }

func readExamples(t *testing.T, output string) []savedPair {
	t.Helper()
	var doc struct {
		Time     map[string]int
		Examples []savedPair
	}
	decoder := yaml.NewDecoder(bytes.NewReader(fileBytes(t, filepath.Join(output, "examples.yaml"))))
	decoder.KnownFields(true)
	if err := decoder.Decode(&doc); err != nil {
		t.Fatal(err)
	}
	if len(doc.Time) != 3 || doc.Time["start"] != 0 || doc.Time["step"] != 1 || doc.Time["points"] != 101 {
		t.Fatalf("unexpected time grid: %v", doc.Time)
	}
	if doc.Examples == nil || len(doc.Examples) > 625 {
		t.Fatalf("invalid example sequence (length %d)", len(doc.Examples))
	}
	refs, err := bio.LoadReferences()
	if err != nil {
		t.Fatal(err)
	}
	seen := make(map[[2]string]bool)
	for i, pair := range doc.Examples {
		if i > 0 {
			prev := doc.Examples[i-1]
			if pair.TopologyID < prev.TopologyID || pair.TopologyID == prev.TopologyID && pair.SampleID <= prev.SampleID {
				t.Fatalf("examples are out of ID order at index %d", i)
			}
		}
		key := pair.outcomes()
		if seen[key] {
			t.Fatalf("duplicate outcome %v", key)
		}
		seen[key] = true
		for _, rule := range []exampleRule{pair.AND, pair.OR} {
			checkExampleRule(t, rule, refs)
		}
	}
	return doc.Examples
}

func checkExampleRule(t *testing.T, r exampleRule, refs []bio.Reference) {
	t.Helper()
	switch r.Status {
	case "ok":
		if len(r.Trace) != 101 || r.Baseline != nil {
			t.Fatalf("successful example has %d points or unexpected diagnostics", len(r.Trace))
		}
		class, distance := bio.Classify(r.Trace, refs)
		if class != r.Class || (distance == nil) != (r.DTW == nil) || distance != nil && *distance != *r.DTW {
			t.Fatalf("example does not match classification: %s vs %s", r.Class, class)
		}
		var reason string
		if class == "unknown" {
			reason = "flat"
			if distance != nil {
				reason = "dtw"
			}
		}
		if r.UnknownReason != reason {
			t.Fatalf("unknown reason %q, want %q", r.UnknownReason, reason)
		}
	case "baseline_low", "baseline_unsettled", "solver_failed":
		if r.Class != "" || r.DTW != nil || r.Trace != nil || r.UnknownReason != "" {
			t.Fatalf("rejected example has success fields: %+v", r)
		}
		b := r.Baseline
		if b != nil && (math.IsNaN(b.MaxAbsDerivative) || b.MaxAbsDerivative < 0) {
			t.Fatalf("invalid baseline derivative: %v", b.MaxAbsDerivative)
		}
		if r.Status == "baseline_low" && (b == nil || b.MaxAbsDerivative > 1e-7 || min(b.A, b.B, b.C) > 0.001) ||
			r.Status == "baseline_unsettled" && (b == nil || b.MaxAbsDerivative <= 1e-7) {
			t.Fatalf("missing or inconsistent baseline diagnostics for %s: %+v", r.Status, b)
		}
	default:
		t.Fatalf("unexpected example status %q", r.Status)
	}
}
