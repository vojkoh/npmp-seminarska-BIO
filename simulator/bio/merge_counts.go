package bio

import (
	"fmt"
	"slices"
	"strconv"

	"go.yaml.in/yaml/v3"
)

// Invert the sparse YAML writers. Only a missing label means zero; do not
// silently drop unknown labels, duplicate keys or fractional counters.
func sparseEntries(n *yaml.Node, set func(int, *yaml.Node) error) error {
	if n.Kind != yaml.MappingNode {
		return fmt.Errorf("line %d: expected sparse class map", n.Line)
	}
	var seen [classCount]bool
	for i := 0; i < len(n.Content); i += 2 {
		key := n.Content[i]
		class := slices.Index(classLabels[:], key.Value)
		if class < 0 || seen[class] {
			return fmt.Errorf("line %d: invalid or repeated class %q", key.Line, key.Value)
		}
		seen[class] = true
		if err := set(class, n.Content[i+1]); err != nil {
			return err
		}
	}
	return nil
}

func (c *classCounts) UnmarshalYAML(n *yaml.Node) error {
	*c = classCounts{}
	return sparseEntries(n, func(i int, value *yaml.Node) error {
		count, err := strconv.ParseUint(value.Value, 10, 64)
		if value.Tag != "!!int" || err != nil || count == 0 {
			return fmt.Errorf("line %d: invalid count for %s", value.Line, classLabels[i])
		}
		c[i] = count
		return nil
	})
}

func (m *transitionCounts) UnmarshalYAML(n *yaml.Node) error {
	*m = transitionCounts{}
	return sparseEntries(n, func(i int, row *yaml.Node) error {
		if len(row.Content) == 0 {
			return fmt.Errorf("line %d: empty transition row for %s", row.Line, classLabels[i])
		}
		return m[i].UnmarshalYAML(row)
	})
}

func (c *classCounts) merge(other classCounts) {
	for i, count := range other {
		c[i] += count
	}
}

func (c *ruleCounts) merge(other ruleCounts) {
	c.Attempted += other.Attempted
	c.Statuses.OK += other.Statuses.OK
	c.Statuses.BaselineLow += other.Statuses.BaselineLow
	c.Statuses.BaselineUnsettled += other.Statuses.BaselineUnsettled
	c.Statuses.SolverFailed += other.Statuses.SolverFailed
	c.UnknownCounts.Flat += other.UnknownCounts.Flat
	c.UnknownCounts.DTW += other.UnknownCounts.DTW
	c.Classes.merge(other.Classes)
}

func (p *pairOutcomes) merge(other pairOutcomes) {
	p.BothSucceeded += other.BothSucceeded
	p.OnlyAND += other.OnlyAND
	p.OnlyOR += other.OnlyOR
	p.Neither += other.Neither
}

func (t *topologyCounts) merge(other *topologyCounts) {
	t.Rules.AND.merge(other.Rules.AND)
	t.Rules.OR.merge(other.Rules.OR)
	t.PairedOutcomes.merge(other.PairedOutcomes)
	t.BothSuccessfulClasses.AND.merge(other.BothSuccessfulClasses.AND)
	t.BothSuccessfulClasses.OR.merge(other.BothSuccessfulClasses.OR)
}

// All counts have already been bounded by their assigned, disjoint pair counts.
func (a *analysis) merge(other *analysis) {
	a.TotalPairs += other.TotalPairs
	a.Rules.AND.merge(other.Rules.AND)
	a.Rules.OR.merge(other.Rules.OR)
	a.PairedOutcomes.merge(other.PairedOutcomes)
	for i, row := range other.TransitionMatrix.Counts {
		a.TransitionMatrix.Counts[i].merge(row)
	}
	for id, counts := range other.PerTopology {
		if a.PerTopology[id] == nil {
			a.PerTopology[id] = new(topologyCounts)
		}
		a.PerTopology[id].merge(counts)
	}
	for key, pair := range other.examples {
		if a.examples.prefers(key, pair.TopologyID, pair.SampleID) {
			a.examples[key] = pair
		}
	}
}

// Subtract from a known bound so malformed uint64 counts cannot wrap a sum.
func sumsTo(total uint64, values ...uint64) bool {
	for _, v := range values {
		if v > total {
			return false
		}
		total -= v
	}
	return total == 0
}

func (r ruleCounts) valid(attempted, ok, both uint64, mutual classCounts) bool {
	s := r.Statuses
	if r.Attempted != attempted || s.OK != ok ||
		!sumsTo(attempted, s.OK, s.BaselineLow, s.BaselineUnsettled, s.SolverFailed) ||
		!sumsTo(ok, r.Classes[:]...) || !sumsTo(both, mutual[:]...) ||
		!sumsTo(r.Classes[unknownFlat], r.UnknownCounts.Flat, r.UnknownCounts.DTW) {
		return false
	}
	for i, count := range mutual {
		if count > r.Classes[i] {
			return false
		}
	}
	return true
}

func (t *topologyCounts) valid(pairs uint64) bool {
	p := t.PairedOutcomes
	both := p.BothSucceeded
	return sumsTo(pairs, both, p.OnlyAND, p.OnlyOR, p.Neither) &&
		t.Rules.AND.valid(pairs, both+p.OnlyAND, both, t.BothSuccessfulClasses.AND) &&
		t.Rules.OR.valid(pairs, both+p.OnlyOR, both, t.BothSuccessfulClasses.OR)
}

// Every nonzero global marginal must appear in at least one winning category.
// A topology can lose all its examples to lower IDs, so only check upper bounds
// there. The summary does not contain a full 25-by-25 outcome table.
func supports(total, examples uint64, global bool) bool {
	return examples <= total && (!global || total == 0 || examples > 0)
}

func (r ruleCounts) supports(w ruleCounts, global bool) bool {
	for i, count := range r.Classes {
		if !supports(count, w.Classes[i], global) {
			return false
		}
	}
	return supports(r.UnknownCounts.Flat, w.UnknownCounts.Flat, global) &&
		supports(r.UnknownCounts.DTW, w.UnknownCounts.DTW, global) &&
		supports(r.Statuses.BaselineLow, w.Statuses.BaselineLow, global) &&
		supports(r.Statuses.BaselineUnsettled, w.Statuses.BaselineUnsettled, global) &&
		supports(r.Statuses.SolverFailed, w.Statuses.SolverFailed, global)
}

func (p pairOutcomes) supports(w pairOutcomes, global bool) bool {
	return supports(p.BothSucceeded, w.BothSucceeded, global) &&
		supports(p.OnlyAND, w.OnlyAND, global) && supports(p.OnlyOR, w.OnlyOR, global) &&
		supports(p.Neither, w.Neither, global)
}

func (a *analysis) checkWitnesses(w *analysis) error {
	if !a.Rules.AND.supports(w.Rules.AND, true) || !a.Rules.OR.supports(w.Rules.OR, true) ||
		!a.PairedOutcomes.supports(w.PairedOutcomes, true) {
		return fmt.Errorf("examples disagree with global outcome counts")
	}
	for i, row := range a.TransitionMatrix.Counts {
		for j, count := range row {
			if !supports(count, w.TransitionMatrix.Counts[i][j], true) {
				return fmt.Errorf("examples disagree with %s to %s transitions", classLabels[i], classLabels[j])
			}
		}
	}
	for id, examples := range w.PerTopology {
		t := a.PerTopology[id]
		if t == nil || !t.Rules.AND.supports(examples.Rules.AND, false) || !t.Rules.OR.supports(examples.Rules.OR, false) ||
			!t.PairedOutcomes.supports(examples.PairedOutcomes, false) {
			return fmt.Errorf("examples disagree with topology %d", id)
		}
		for i := range classCount {
			if examples.BothSuccessfulClasses.AND[i] > t.BothSuccessfulClasses.AND[i] ||
				examples.BothSuccessfulClasses.OR[i] > t.BothSuccessfulClasses.OR[i] {
				return fmt.Errorf("examples disagree with both_successful_classes for topology %d", id)
			}
		}
	}
	return nil
}
