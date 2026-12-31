package merge

import (
	"fmt"
	"path/filepath"
	"strings"
)

// Plan names a single array job and its final directory. GroupSize zero is a
// direct merge. Larger plans derive all intermediate names from Output.
type Plan struct {
	Experiment
	Input, Output string
	GroupSize     int
}

type level struct {
	number, groups    int
	width, childWidth int // original fragments, not directories on disk
}

func (p Plan) levels() ([]level, error) {
	if p.Input == "" || p.Output == "" || p.Frags < 1 {
		return nil, fmt.Errorf("input, output and a positive original fragment count are required")
	}
	rel, err := relativeTo(p.Input, p.Output)
	if err != nil {
		return nil, err
	}
	if rel == "." || strings.HasPrefix(rel, "frag-") {
		return nil, fmt.Errorf("output must be separate from the input fragments")
	}

	size := p.GroupSize
	if size == 0 {
		size = p.Frags
	} else if size < 2 {
		return nil, fmt.Errorf("group size must be at least two")
	}

	var levels []level
	for childWidth := 1; ; {
		// Cap the last level before multiplying, even for an enormous fan-in.
		width := p.Frags
		if size <= (p.Frags-1)/childWidth {
			width = size * childWidth
		}
		groups := 1 + (p.Frags-1)/width
		levels = append(levels, level{len(levels) + 1, groups, width, childWidth})
		if groups == 1 {
			return levels, nil
		}
		childWidth = width
	}
}

func (p Plan) path(number, index int) string {
	if number == 0 {
		return filepath.Join(p.Input, fmt.Sprintf("frag-%d", index))
	}
	return filepath.Join(filepath.Clean(p.Output)+".groups", fmt.Sprintf("level-%d", number), fmt.Sprintf("group-%d", index))
}

func (p Plan) run(l level, index int) error {
	if index < 0 || index >= l.groups {
		return fmt.Errorf("level %d: group must be in [0,%d)", l.number, l.groups)
	}

	output := p.Output
	if l.groups > 1 {
		output = p.path(l.number, index)
	}
	start := index * l.width
	goal := span{start, start + min(l.width, p.Frags-start)}

	err := p.reduce(output, goal, func(yield func(input) bool) {
		for first := goal.First; first < goal.End; {
			end := first + min(l.childWidth, goal.End-first)
			dir := p.path(l.number-1, first/l.childWidth)
			if !yield(input{dir: dir, expected: span{first, end}, merged: l.number > 1}) {
				return
			}
			first = end
		}
	})
	if err != nil {
		return fmt.Errorf("level %d group %d: %w", l.number, index, err)
	}
	return nil
}

// Run executes the whole numeric plan locally, one group at a time.
func (p Plan) Run() error {
	levels, err := p.levels()
	if err != nil {
		return err
	}
	if err := newOutput(p.Output); err != nil {
		return err
	}

	for _, l := range levels {
		for index := range l.groups {
			if err := p.run(l, index); err != nil {
				return err
			}
		}
	}
	return nil
}

// RunGroup executes only one group. Levels start at one, groups at zero.
func (p Plan) RunGroup(number, index int) error {
	if p.GroupSize < 2 {
		return fmt.Errorf("independent groups require a group size of at least two")
	}
	levels, err := p.levels()
	if err != nil {
		return err
	}
	if number < 1 || number > len(levels) {
		return fmt.Errorf("level must be in [1,%d]", len(levels))
	}
	return p.run(levels[number-1], index)
}
