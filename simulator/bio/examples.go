package bio

import (
	"cmp"
	"slices"
)

type exampleRun struct {
	Status        string               `yaml:"status"`
	Class         string               `yaml:"class,omitempty"`
	UnknownReason string               `yaml:"unknown_reason,omitempty"`
	DTW           *float64             `yaml:"dtw,omitempty"`
	Trace         []float64            `yaml:"trace,omitempty,flow"`
	Baseline      *baselineDiagnostics `yaml:"baseline,omitempty"`
}

func newExampleRun(run runResult, outcome runOutcome) exampleRun {
	if !outcome.succeeded() {
		return exampleRun{Status: string(run.rejection), Baseline: run.baseline}
	}
	example := exampleRun{Status: "ok", Class: run.class, DTW: run.distance, Trace: run.trace}
	switch outcome {
	case unknownFlat:
		example.UnknownReason = "flat"
	case unknownDTW:
		example.UnknownReason = "dtw"
	}
	return example
}

type examplePair struct {
	TopologyID int        `yaml:"topology_id"`
	SampleID   int        `yaml:"sample_id"`
	AND        exampleRun `yaml:"AND"`
	OR         exampleRun `yaml:"OR"`
}

func (e examplePair) compareIDs(topologyID, sampleID int) int {
	return cmp.Or(cmp.Compare(e.TopologyID, topologyID), cmp.Compare(e.SampleID, sampleID))
}

// At most 25 × 25 entries, regardless of the number of simulated pairs.
type exampleSet map[[2]runOutcome]examplePair

func (s exampleSet) prefers(key [2]runOutcome, topologyID, sampleID int) bool {
	previous, ok := s[key]
	return !ok || previous.compareIDs(topologyID, sampleID) > 0
}

func (s exampleSet) consider(key [2]runOutcome, pair pairResult) {
	if !s.prefers(key, pair.topologyID, pair.parameterSetID) {
		return
	}
	// Workers hand off fresh traces and never mutate them after sending the pair.
	s[key] = examplePair{
		TopologyID: pair.topologyID,
		SampleID:   pair.parameterSetID,
		AND:        newExampleRun(pair.runs[0], key[0]),
		OR:         newExampleRun(pair.runs[1], key[1]),
	}
}

type exampleTime struct {
	Start  int `yaml:"start"`
	Step   int `yaml:"step"`
	Points int `yaml:"points"`
}

type exampleDocument struct {
	Time     exampleTime   `yaml:"time"`
	Examples []examplePair `yaml:"examples"`
}

func (s exampleSet) document() exampleDocument {
	examples := make([]examplePair, 0, len(s))
	for _, pair := range s {
		examples = append(examples, pair)
	}
	slices.SortFunc(examples, func(a, b examplePair) int {
		return a.compareIDs(b.TopologyID, b.SampleID)
	})
	return exampleDocument{Time: exampleTime{timeStart, timeStep, timeCount}, Examples: examples}
}
