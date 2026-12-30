package bio

import (
	"fmt"
	"slices"

	"npmp-bio/internal/resultyaml"
)

var classLabels = [...]string{
	"FID01", "FID02", "FID03", "FID04", "FID05", "FID06", "FID07", "FID08", "FID09", "FID10",
	"FID11", "FID12", "FID13", "FID14", "FID15", "FID16", "FID17", "FID18", "FID19", "FID20",
	"unknown",
}

const classCount = len(classLabels)

// Examples distinguish flat and DTW unknowns; summaries collapse them to one class.
type runOutcome int

const unknownFlat = runOutcome(classCount - 1)

const (
	unknownDTW = runOutcome(classCount + iota)
	baselineLow
	baselineUnsettled
	solverFailed
	outcomeCount
)

func (o runOutcome) succeeded() bool { return o < baselineLow }

func (o runOutcome) classIndex() int {
	if o == unknownDTW {
		return int(unknownFlat)
	}
	return int(o)
}

type byRule[T any] struct {
	AND T `yaml:"AND"`
	OR  T `yaml:"OR"`
}

type statusCounts struct {
	OK                uint64 `yaml:"ok"`
	BaselineLow       uint64 `yaml:"baseline_low"`
	BaselineUnsettled uint64 `yaml:"baseline_unsettled"`
	SolverFailed      uint64 `yaml:"solver_failed"`
}

type ruleCounts struct {
	Attempted     uint64        `yaml:"attempted"`
	Statuses      statusCounts  `yaml:"statuses"`
	Classes       classCounts   `yaml:"classes"`
	UnknownCounts unknownCounts `yaml:"unknown_counts"`
}

type unknownCounts struct {
	Flat uint64 `yaml:"flat"`
	DTW  uint64 `yaml:"dtw"`
}

// Keep counters in fixed arrays and translate indices into labels only for YAML.
type classCounts [classCount]uint64

func (c classCounts) MarshalYAML() (any, error) {
	counts := make(map[string]uint64)
	for i, count := range c {
		if count != 0 {
			counts[classLabels[i]] = count
		}
	}
	return counts, nil
}

type transitionCounts [classCount]classCounts

func (m transitionCounts) MarshalYAML() (any, error) {
	counts := make(map[string]classCounts)
	for i, row := range m {
		if row != (classCounts{}) {
			counts[classLabels[i]] = row
		}
	}
	return counts, nil
}

type pairOutcomes struct {
	BothSucceeded uint64 `yaml:"both_succeeded"`
	OnlyAND       uint64 `yaml:"only_and_succeeded"`
	OnlyOR        uint64 `yaml:"only_or_succeeded"`
	Neither       uint64 `yaml:"neither_succeeded"`
}

func (p *pairOutcomes) add(andOK, orOK bool) {
	switch {
	case andOK && orOK:
		p.BothSucceeded++
	case andOK:
		p.OnlyAND++
	case orOK:
		p.OnlyOR++
	default:
		p.Neither++
	}
}

type transitions struct {
	RowRule    string           `yaml:"row_rule"`
	ColumnRule string           `yaml:"column_rule"`
	Counts     transitionCounts `yaml:"counts"`
}

type topologyCounts struct {
	Rules                 byRule[ruleCounts]  `yaml:",inline"`
	PairedOutcomes        pairOutcomes        `yaml:"paired_outcomes"`
	BothSuccessfulClasses byRule[classCounts] `yaml:"both_successful_classes"`
}

// analysis accumulates one fragment's counters and a bounded set of example pairs.
type analysis struct {
	TotalPairs       uint64                  `yaml:"total_pairs"`
	Rules            byRule[ruleCounts]      `yaml:"rules"`
	PairedOutcomes   pairOutcomes            `yaml:"paired_outcomes"`
	TransitionMatrix transitions             `yaml:"transition_matrix"`
	PerTopology      map[int]*topologyCounts `yaml:"per_topology"`
	examples         exampleSet
}

func newAnalysis() *analysis {
	return &analysis{
		TransitionMatrix: transitions{RowRule: "AND", ColumnRule: "OR"},
		PerTopology:      make(map[int]*topologyCounts),
		examples:         make(exampleSet),
	}
}

func (r runResult) outcome() (runOutcome, error) {
	switch r.Status {
	case "ok":
		if r.Class == "unknown" && r.UnknownReason == "dtw" {
			return unknownDTW, nil
		}
		class := slices.Index(classLabels[:], r.Class)
		if class < 0 {
			return 0, fmt.Errorf("unexpected response class %q", r.Class)
		}
		return runOutcome(class), nil
	case "baseline_low":
		return baselineLow, nil
	case "baseline_unsettled":
		return baselineUnsettled, nil
	case "solver_failed":
		return solverFailed, nil
	default:
		return 0, fmt.Errorf("unexpected simulation rejection %q", r.Status)
	}
}

func (c *ruleCounts) add(category runOutcome) {
	c.Attempted++
	switch category {
	case baselineLow:
		c.Statuses.BaselineLow++
	case baselineUnsettled:
		c.Statuses.BaselineUnsettled++
	case solverFailed:
		c.Statuses.SolverFailed++
	default:
		c.Statuses.OK++
		c.Classes[category.classIndex()]++
		switch category {
		case unknownFlat:
			c.UnknownCounts.Flat++
		case unknownDTW:
			c.UnknownCounts.DTW++
		}
	}
}

func (a *analysis) add(pair pairResult) error {
	if pair.err != nil {
		return pair.err
	}

	and, err := pair.AND.outcome()
	if err != nil {
		return fmt.Errorf("topology %d sample %d AND: %w", pair.TopologyID, pair.SampleID, err)
	}
	or, err := pair.OR.outcome()
	if err != nil {
		return fmt.Errorf("topology %d sample %d OR: %w", pair.TopologyID, pair.SampleID, err)
	}

	topology := a.PerTopology[pair.TopologyID]
	if topology == nil {
		topology = new(topologyCounts)
		a.PerTopology[pair.TopologyID] = topology
	}
	andOK, orOK := and.succeeded(), or.succeeded()

	a.TotalPairs++
	a.Rules.AND.add(and)
	a.Rules.OR.add(or)
	a.PairedOutcomes.add(andOK, orOK)

	topology.Rules.AND.add(and)
	topology.Rules.OR.add(or)
	topology.PairedOutcomes.add(andOK, orOK)

	// An unknown is still a successful response. Rejections have no class.
	if andOK && orOK {
		andClass, orClass := and.classIndex(), or.classIndex()
		a.TransitionMatrix.Counts[andClass][orClass]++
		topology.BothSuccessfulClasses.AND[andClass]++
		topology.BothSuccessfulClasses.OR[orClass]++
	}

	a.examples.consider(byRule[runOutcome]{AND: and, OR: or}, pair)
	return nil
}

func (a *analysis) write(output string) error {
	if err := resultyaml.Write(output, "examples.yaml", a.examples.document()); err != nil {
		return fmt.Errorf("write examples: %w", err)
	}
	if err := resultyaml.Write(output, "summary.yaml", a); err != nil {
		return fmt.Errorf("write summary: %w", err)
	}
	return nil
}
