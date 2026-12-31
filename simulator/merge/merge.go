// Package merge reduces one experiment's Issue 2 result directories. It never
// discovers inputs by walking a directory tree.
package merge

import (
	"cmp"
	"errors"
	"fmt"
	"iter"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"npmp-bio/bio"
	"npmp-bio/internal/resultyaml"
)

// Experiment describes the original simulation, not a particular merge level.
type Experiment struct {
	Topologies int    `yaml:"topologies"`
	Samples    int    `yaml:"samples"`
	Seed       uint64 `yaml:"seed"`
	Frags      int    `yaml:"frags"`
}

// All intervals are half-open and refer to original array task IDs.
type span struct {
	First int `yaml:"first"`
	End   int `yaml:"end"`
}

type manifest struct {
	Version    int        `yaml:"version"`
	Experiment Experiment `yaml:"experiment"`
	Coverage   span       `yaml:"coverage"`
	Parameters string     `yaml:"parameters_sha256"`
}

type input struct {
	dir      string
	expected span // zero only for an explicitly supplied list
	merged   bool
}

func (e Experiment) inspect(in input) (manifest, error) {
	var m manifest
	_, err := os.Lstat(filepath.Join(in.dir, "merge.yaml"))
	switch {
	case err == nil:
		if in.expected.End != 0 && !in.merged {
			return m, errors.New("expected an original fragment, found a merge result")
		}
		if err := resultyaml.Read(in.dir, "merge.yaml", &m); err != nil {
			return m, fmt.Errorf("merge.yaml: %w", err)
		}
		if m.Version != 1 || m.Experiment != e || m.Parameters == "" {
			return m, fmt.Errorf("incompatible merge.yaml: expected version 1 and experiment %+v", e)
		}
	case errors.Is(err, os.ErrNotExist):
		if in.merged {
			return m, fmt.Errorf("missing intermediate merge.yaml: %w", err)
		}

		// Raw Issue 2 files don't contain the task ID. Use the exact SLURM
		// directory name, then verify the assignment against the YAML payload.
		name := filepath.Base(filepath.Clean(in.dir))
		id, err := strconv.Atoi(strings.TrimPrefix(name, "frag-"))
		if err != nil || id < 0 || id >= e.Frags || name != fmt.Sprintf("frag-%d", id) {
			return m, fmt.Errorf("expected frag-N with 0 <= N < %d or a merge.yaml", e.Frags)
		}
		m.Coverage = span{id, id + 1}
	default:
		return m, err
	}

	if in.expected.End != 0 && m.Coverage != in.expected {
		return m, fmt.Errorf("coverage [%d,%d), expected [%d,%d)", m.Coverage.First, m.Coverage.End, in.expected.First, in.expected.End)
	}
	return m, nil
}

func checkCoverage(want span, parts []span) error {
	slices.SortFunc(parts, func(a, b span) int { return cmp.Compare(a.First, b.First) })
	next := want.First
	for _, part := range parts {
		if part.First < next {
			return fmt.Errorf("overlapping coverage at fragment %d", part.First)
		}
		if part.First > next {
			return fmt.Errorf("missing fragment %d", next)
		}
		next = part.End
	}
	if next != want.End {
		return fmt.Errorf("missing fragment %d (expected coverage [%d,%d))", next, want.First, want.End)
	}
	return nil
}

func newOutput(path string) error {
	if path == "" {
		return errors.New("output directory is required")
	}
	if _, err := os.Lstat(path); err == nil {
		return fmt.Errorf("output %s already exists", path)
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

// Compare absolute paths even when one argument was relative. This is purely
// lexical: a scheduled parent must not have to open the original job directory.
func relativeTo(dir, path string) (string, error) {
	base, err := filepath.Abs(dir)
	if err != nil {
		return "", err
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	return filepath.Rel(base, abs)
}

// Direct merges explicitly named fragments or partials in the supplied order.
// Only their small coverage intervals are sorted, not the input documents.
func (e Experiment) Direct(output string, dirs ...string) error {
	for _, dir := range dirs {
		rel, err := relativeTo(dir, output)
		if err != nil {
			return err
		}
		if filepath.IsLocal(rel) {
			return fmt.Errorf("output must be separate from input %s", dir)
		}
	}

	return e.reduce(output, span{0, e.Frags}, func(yield func(input) bool) {
		for _, dir := range dirs {
			if !yield(input{dir: dir}) {
				return
			}
		}
	})
}

// reduce is the only merge operation, including for singleton groups. The
// temporary directory is a sibling so publication is a single rename.
func (e Experiment) reduce(output string, want span, inputs iter.Seq[input]) error {
	if err := newOutput(output); err != nil {
		return err
	}
	opts := bio.SimulationOptions{Topologies: e.Topologies, ParameterSets: e.Samples}
	reducer, err := bio.NewAnalysisMerger(opts, e.Seed, e.Frags)
	if err != nil {
		return err
	}

	output = filepath.Clean(output)
	parent := filepath.Dir(output)
	if err := os.MkdirAll(parent, 0o755); err != nil {
		return err
	}
	stage, err := os.MkdirTemp(parent, "."+filepath.Base(output)+"-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(stage)

	result := manifest{Version: 1, Experiment: e, Coverage: want}
	final := want == (span{0, e.Frags})
	var parts []span
	for in := range inputs {
		m, err := e.inspect(in)
		if err != nil {
			return fmt.Errorf("%s: %w", in.dir, err)
		}
		s := m.Coverage
		if s.First < want.First || s.First >= s.End || s.End > want.End {
			return fmt.Errorf("%s: invalid coverage [%d,%d) for [%d,%d)", in.dir, s.First, s.End, want.First, want.End)
		}

		digest, err := e.parameters(in.dir, stage, len(parts) == 0, final)
		if err != nil {
			return fmt.Errorf("%s: %w", in.dir, err)
		}
		if m.Parameters != "" && digest != m.Parameters || len(parts) > 0 && digest != result.Parameters {
			return fmt.Errorf("%s: parameters.csv differs from the shared table or merge.yaml", in.dir)
		}
		result.Parameters = digest

		if err := reducer.Add(in.dir, s.First, s.End); err != nil {
			return fmt.Errorf("%s: %w", in.dir, err)
		}
		parts = append(parts, s)
	}

	if err := checkCoverage(want, parts); err != nil {
		return err
	}

	if err := reducer.Write(stage); err != nil {
		return err
	}
	if err := resultyaml.Write(stage, "merge.yaml", result); err != nil {
		return err
	}
	return os.Rename(stage, output)
}
