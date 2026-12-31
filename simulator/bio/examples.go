package bio

import (
	"cmp"
	"slices"
)

func (p pairResult) compareIDs(topologyID, sampleID int) int {
	return cmp.Or(cmp.Compare(p.TopologyID, topologyID), cmp.Compare(p.SampleID, sampleID))
}

// At most 25 × 25 entries, regardless of the number of simulated pairs.
type exampleSet map[byRule[runOutcome]]pairResult

func (s exampleSet) consider(key byRule[runOutcome], pair pairResult) {
	previous, ok := s[key]
	if !ok || previous.compareIDs(pair.TopologyID, pair.SampleID) > 0 {
		// Workers hand off fresh traces and never mutate them after sending the pair.
		s[key] = pair
	}
}

type exampleTime struct {
	Start  int `yaml:"start"`
	Step   int `yaml:"step"`
	Points int `yaml:"points"`
}

type exampleDocument struct {
	Time     exampleTime  `yaml:"time"`
	Examples []pairResult `yaml:"examples"`
}

func (s exampleSet) document() exampleDocument {
	examples := make([]pairResult, 0, len(s))
	for _, pair := range s {
		examples = append(examples, pair)
	}

	slices.SortFunc(examples, func(a, b pairResult) int {
		return a.compareIDs(b.TopologyID, b.SampleID)
	})
	return exampleDocument{Time: exampleTime{timeStart, timeStep, timeCount}, Examples: examples}
}
