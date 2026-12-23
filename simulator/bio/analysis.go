package bio

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"

	"go.yaml.in/yaml/v3"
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

func (c classCounts) sparse() map[string]uint64 {
	counts := make(map[string]uint64)
	for i, count := range c {
		if count != 0 {
			counts[classLabels[i]] = count
		}
	}
	return counts
}

func (c classCounts) MarshalYAML() (any, error) {
	return c.sparse(), nil
}

type transitionCounts [classCount]classCounts

func (m transitionCounts) MarshalYAML() (any, error) {
	counts := make(map[string]map[string]uint64)
	for i, row := range m {
		if row != (classCounts{}) {
			counts[classLabels[i]] = row.sparse()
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

func runCategory(run runResult) (runOutcome, error) {
	switch run.rejection {
	case "":
		if class := slices.Index(classLabels[:], run.class); class >= 0 {
			// The existing flat-curve path skips DTW entirely.
			if runOutcome(class) == unknownFlat && run.distance != nil {
				return unknownDTW, nil
			}
			return runOutcome(class), nil
		}
		return 0, fmt.Errorf("unexpected response class %q", run.class)
	case "baseline_low":
		return baselineLow, nil
	case "baseline_unsettled":
		return baselineUnsettled, nil
	case "solver_failed":
		return solverFailed, nil
	default:
		return 0, fmt.Errorf("unexpected simulation rejection %q", run.rejection)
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
	// simulatePair always stores AND first and OR second.
	and, err := runCategory(pair.runs[0])
	if err != nil {
		return fmt.Errorf("topology %d sample %d AND: %w", pair.topologyID, pair.parameterSetID, err)
	}
	or, err := runCategory(pair.runs[1])
	if err != nil {
		return fmt.Errorf("topology %d sample %d OR: %w", pair.topologyID, pair.parameterSetID, err)
	}

	topology := a.PerTopology[pair.topologyID]
	if topology == nil {
		topology = new(topologyCounts)
		a.PerTopology[pair.topologyID] = topology
	}
	a.TotalPairs++
	a.Rules.AND.add(and)
	a.Rules.OR.add(or)
	topology.Rules.AND.add(and)
	topology.Rules.OR.add(or)
	andOK, orOK := and.succeeded(), or.succeeded()
	a.PairedOutcomes.add(andOK, orOK)
	topology.PairedOutcomes.add(andOK, orOK)
	if andOK && orOK {
		andClass, orClass := and.classIndex(), or.classIndex()
		a.TransitionMatrix.Counts[andClass][orClass]++
		topology.BothSuccessfulClasses.AND[andClass]++
		topology.BothSuccessfulClasses.OR[orClass]++
	}
	a.examples.consider([2]runOutcome{and, or}, pair)
	return nil
}

func consumePairs(results <-chan pairResult) (*analysis, error) {
	a := newAnalysis()
	var err error
	for pair := range results {
		if err == nil {
			err = a.add(pair)
		}
		// Keep draining after an error so the producer can shut down.
	}
	if err != nil {
		return nil, err
	}
	return a, nil
}

func writeYAML(output, name string, value any) error {
	// Publish the final name only once the complete document has been written.
	f, err := os.CreateTemp(output, "."+name+"-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	encoder := yaml.NewEncoder(f)
	encoder.SetIndent(2)
	encodeErr := encoder.Encode(value)
	if err := errors.Join(encodeErr, encoder.Close(), f.Close()); err != nil {
		return err
	}
	return os.Rename(f.Name(), filepath.Join(output, name))
}
