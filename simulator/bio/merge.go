package bio

import (
	"fmt"
	"math"
	"slices"

	"npmp-bio/internal/resultyaml"
)

// AnalysisMerger accumulates the two Issue 2 YAML documents. The caller owns
// directory publication, disjoint fragment coverage and the shared CSV.
type AnalysisMerger struct {
	selected []int
	samples  int
	frags    int
	total    *analysis
}

// NewAnalysisMerger reconstructs the simulator's ordinal order without running
// any simulations or generating the parameter table.
func NewAnalysisMerger(opts SimulationOptions, seed uint64, frags int) (*AnalysisMerger, error) {
	graphs := ReachableTopologies()
	if err := opts.Validate(graphs); err != nil {
		return nil, err
	}
	if frags < 1 {
		return nil, fmt.Errorf("frags must be positive")
	}
	return &AnalysisMerger{
		selected: selectTopologyIDs(len(graphs), opts.Topologies, seed),
		samples:  opts.ParameterSets,
		frags:    frags,
		total:    newAnalysis(),
	}, nil
}

// Add reads one raw fragment or partial result covering [first, end). No
// decoded input survives this call except for the winning pairs' payloads.
func (m *AnalysisMerger) Add(dir string, first, end int) error {
	if first < 0 || first >= end || end > m.frags {
		return fmt.Errorf("invalid fragment range [%d,%d)", first, end)
	}
	var part analysis
	if err := resultyaml.Read(dir, "summary.yaml", &part); err != nil {
		return fmt.Errorf("summary.yaml: %w", err)
	}
	if err := m.checkSummary(&part, first, end); err != nil {
		return fmt.Errorf("summary.yaml: %w", err)
	}
	var doc exampleDocument
	if err := resultyaml.Read(dir, "examples.yaml", &doc); err != nil {
		return fmt.Errorf("examples.yaml: %w", err)
	}
	if err := m.checkExamples(&part, doc, first, end); err != nil {
		return fmt.Errorf("examples.yaml: %w", err)
	}
	m.total.merge(&part)
	return nil
}

// Write emits the same sparse counters and sorted whole pairs as Run.
func (m *AnalysisMerger) Write(dir string) error { return m.total.write(dir) }

func (m *AnalysisMerger) checkSummary(a *analysis, first, end int) error {
	// Each full cycle of frags ordinals contributes end-first pairs. A final
	// partial cycle contributes its intersection with [first,end). This works
	// even when a topology crosses a cycle or a fragment has no pairs.
	before := func(n int) int {
		return n/m.frags*(end-first) + max(0, min(n%m.frags, end)-first)
	}
	want := before(len(m.selected) * m.samples)
	if a.TotalPairs != uint64(want) {
		return fmt.Errorf("total_pairs is %d, expected %d for fragments [%d,%d)", a.TotalPairs, want, first, end)
	}
	var totals topologyCounts
	var expectedIDs int
	for i, id := range m.selected {
		count := before((i+1)*m.samples) - before(i*m.samples)
		if count == 0 {
			continue
		}
		expectedIDs++
		t := a.PerTopology[id]
		if t == nil || !t.valid(uint64(count)) {
			return fmt.Errorf("missing or inconsistent topology %d (expected %d pairs)", id, count)
		}
		totals.merge(t)
	}
	if len(a.PerTopology) != expectedIDs {
		return fmt.Errorf("unexpected topology outside the assigned selection")
	}
	if a.Rules != totals.Rules || a.PairedOutcomes != totals.PairedOutcomes {
		return fmt.Errorf("global rules or paired outcomes disagree with topology totals")
	}
	matrix := &a.TransitionMatrix
	if matrix.RowRule != "AND" || matrix.ColumnRule != "OR" {
		return fmt.Errorf("expected AND rows and OR columns")
	}
	var columns classCounts
	for i, row := range matrix.Counts {
		if !sumsTo(totals.BothSuccessfulClasses.AND[i], row[:]...) {
			return fmt.Errorf("inconsistent AND transition row %s", classLabels[i])
		}
		columns.merge(row)
	}
	if columns != totals.BothSuccessfulClasses.OR {
		return fmt.Errorf("OR transition columns disagree with both_successful_classes")
	}
	return nil
}

func finite(x float64) bool { return !math.IsNaN(x) && !math.IsInf(x, 0) }

// Recreate the simulator's inputs to runCategory, not a new classification of
// the trace. In particular a flat unknown did not measure a DTW distance.
func (r exampleRun) result() (runResult, error) {
	if r.Status != "ok" {
		if r.Status == "" || r.Class != "" || r.UnknownReason != "" || r.Trace != nil || r.DTW != nil {
			return runResult{}, fmt.Errorf("invalid rejection fields for %q", r.Status)
		}
		b := r.Baseline
		if b == nil && r.Status != "solver_failed" || b != nil &&
			(!finite(b.A) || !finite(b.B) || !finite(b.C) || !finite(b.MaxAbsDerivative) || b.MaxAbsDerivative < 0) {
			return runResult{}, fmt.Errorf("invalid baseline for %q", r.Status)
		}
		return runResult{rejection: SimulationError(r.Status), baseline: b}, nil
	}
	if r.Baseline != nil || len(r.Trace) != timeCount {
		return runResult{}, fmt.Errorf("expected successful run with %d trace points and no baseline", timeCount)
	}
	for _, value := range r.Trace {
		if !finite(value) {
			return runResult{}, fmt.Errorf("non-finite trace point")
		}
	}
	if r.DTW != nil && (!finite(*r.DTW) || *r.DTW < 0) {
		return runResult{}, fmt.Errorf("invalid DTW distance")
	}
	if r.Class == "unknown" {
		if r.DTW == nil && r.UnknownReason != "flat" || r.DTW != nil && r.UnknownReason != "dtw" {
			return runResult{}, fmt.Errorf("inconsistent unknown reason and DTW distance")
		}
	} else if r.UnknownReason != "" || r.DTW == nil {
		return runResult{}, fmt.Errorf("invalid classification fields for %q", r.Class)
	}
	return runResult{class: r.Class, distance: r.DTW, trace: r.Trace}, nil
}

func (m *AnalysisMerger) checkExamples(a *analysis, doc exampleDocument, first, end int) error {
	if doc.Time != (exampleTime{timeStart, timeStep, timeCount}) {
		return fmt.Errorf("incompatible time grid: %+v", doc.Time)
	}
	if len(doc.Examples) > int(outcomeCount*outcomeCount) || uint64(len(doc.Examples)) > a.TotalPairs {
		return fmt.Errorf("too many examples: %d", len(doc.Examples))
	}
	// The lowest assigned ordinal cannot lose its category to any other
	// candidate. It is also first in the simulator's numeric output order.
	if a.TotalPairs != 0 && (len(doc.Examples) == 0 ||
		doc.Examples[0].compareIDs(m.selected[first/m.samples], first%m.samples) != 0) {
		return fmt.Errorf("missing first assigned pair for fragment %d", first)
	}
	// Reusing add preserves ordered categories and gives lower bounds on the
	// summary counts. Every represented global outcome must have a witness.
	witnesses := newAnalysis()
	for i, p := range doc.Examples {
		idx, found := slices.BinarySearch(m.selected, p.TopologyID)
		if !found || p.SampleID < 0 || p.SampleID >= m.samples {
			return fmt.Errorf("invalid topology/sample %d/%d", p.TopologyID, p.SampleID)
		}
		frag := (idx*m.samples + p.SampleID) % m.frags
		if frag < first || frag >= end {
			return fmt.Errorf("topology/sample %d/%d belongs to fragment %d, not [%d,%d)", p.TopologyID, p.SampleID, frag, first, end)
		}
		if i > 0 && doc.Examples[i-1].compareIDs(p.TopologyID, p.SampleID) >= 0 {
			return fmt.Errorf("duplicate or out-of-order example %d/%d", p.TopologyID, p.SampleID)
		}
		pair := pairResult{topologyID: p.TopologyID, parameterSetID: p.SampleID}
		for j, r := range [...]exampleRun{p.AND, p.OR} {
			run, err := r.result()
			if err != nil {
				return fmt.Errorf("example %d/%d %s: %w", p.TopologyID, p.SampleID, Logic(j == 1), err)
			}
			pair.runs[j] = run
		}
		if err := witnesses.add(pair); err != nil {
			return err
		}
		if len(witnesses.examples) != i+1 {
			return fmt.Errorf("duplicate AND/OR category at %d/%d", p.TopologyID, p.SampleID)
		}
	}
	if err := a.checkWitnesses(witnesses); err != nil {
		return err
	}
	a.examples = witnesses.examples
	return nil
}
