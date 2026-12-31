package integration

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"

	"npmp-bio/bio"
	"npmp-bio/merge"
)

func simulateFragments(t *testing.T, e merge.Experiment) (merge.Plan, []string) {
	t.Helper()
	base := t.TempDir()
	p := merge.Plan{Experiment: e, Input: filepath.Join(base, "job"), Output: filepath.Join(base, "final")}
	dirs := make([]string, e.Frags)
	for i := e.Frags - 1; i >= 0; i-- {
		dirs[i] = filepath.Join(p.Input, fmt.Sprintf("frag-%d", i))
		sim := bio.SimulationOptions{Topologies: e.Topologies, ParameterSets: e.Samples}
		exec := bio.ExecutionOptions{Workers: 2, Frags: e.Frags, FragID: i}
		if err := bio.Run(dirs[i], sim, e.Seed, exec); err != nil {
			t.Fatal(err)
		}
	}
	return p, dirs
}

func requireSameResult(t *testing.T, serial, output string) {
	t.Helper()
	if !reflect.DeepEqual(readSummary(t, output), readSummary(t, serial)) {
		t.Fatalf("%s: decoded counts differ from the unfragmented run", output)
	}
	examples := readExamples(t, output)
	if !reflect.DeepEqual(examples, readExamples(t, serial)) {
		t.Fatalf("%s: examples, traces or diagnostics differ from the unfragmented run", output)
	}
	rows := readCSV(t, filepath.Join(output, "parameters.csv"))
	want := readCSV(t, filepath.Join(serial, "parameters.csv"))
	if !reflect.DeepEqual(rows, want) {
		t.Fatalf("%s: changed or duplicated parameter rows", output)
	}
	for _, pair := range examples {
		i := pair.SampleID + 1
		if i < 1 || i >= len(rows) || rows[i][0] != strconv.Itoa(pair.SampleID) || !slices.Equal(rows[i], want[i]) {
			t.Fatalf("%s: example %d/%d does not reference its original parameter row", output, pair.TopologyID, pair.SampleID)
		}
	}
	for _, name := range []string{"summary.yaml", "examples.yaml", "parameters.csv"} {
		if !bytes.Equal(fileBytes(t, filepath.Join(output, name)), fileBytes(t, filepath.Join(serial, name))) {
			t.Fatalf("%s: changed %s serialization", output, name)
		}
	}
}

func parameterFile(t *testing.T, dir string) os.FileInfo {
	t.Helper()
	f, err := os.Stat(filepath.Join(dir, "parameters.csv"))
	if err != nil {
		t.Fatal(err)
	}
	return f
}

func requireUnpublished(t *testing.T, output string, err error, contains string) {
	t.Helper()
	if err == nil || !strings.Contains(err.Error(), contains) {
		t.Fatalf("expected failure containing %q, got %v", contains, err)
	}
	if _, err := os.Lstat(output); !os.IsNotExist(err) {
		t.Fatalf("failed merge published %s: %v", output, err)
	}
	leftovers, err := filepath.Glob(filepath.Join(filepath.Dir(output), "."+filepath.Base(output)+"-*"))
	if err != nil || len(leftovers) != 0 {
		t.Fatalf("temporary output not cleaned up: %v, %v", leftovers, err)
	}
}

func TestSevenFragmentMerge(t *testing.T) {
	e := merge.Experiment{Topologies: 6, Samples: 11, Seed: 42, Frags: 7}
	p, dirs := simulateFragments(t, e)
	serial := filepath.Join(t.TempDir(), "serial")
	sim := bio.SimulationOptions{Topologies: e.Topologies, ParameterSets: e.Samples}
	if err := bio.Run(serial, sim, e.Seed, bio.ExecutionOptions{Workers: 1, Frags: 1}); err != nil {
		t.Fatal(err)
	}
	var candidates int
	for _, dir := range dirs {
		if len(readSummary(t, dir).PerTopology) != e.Topologies {
			t.Fatal("expected each topology to recur in every fragment")
		}
		candidates += len(readExamples(t, dir))
	}
	if candidates <= len(readExamples(t, serial)) {
		t.Fatal("expected competing examples across fragments")
	}
	direct := p.Output + "-direct"
	reversed := slices.Clone(dirs)
	slices.Reverse(reversed)
	if err := e.Direct(direct, reversed...); err != nil {
		t.Fatal(err)
	}
	requireSameResult(t, serial, direct)
	p.GroupSize = 2
	if err := p.Run(); err != nil {
		t.Fatal(err)
	}
	requireSameResult(t, serial, p.Output)
	group := func(l, g int) string {
		return filepath.Join(p.Output+".groups", fmt.Sprintf("level-%d/group-%d", l, g))
	}
	for _, tc := range []struct{ level, index, first int }{{1, 0, 0}, {1, 1, 2}, {1, 2, 4}, {1, 3, 6}, {2, 0, 0}, {2, 1, 4}} {
		if !os.SameFile(parameterFile(t, dirs[tc.first]), parameterFile(t, group(tc.level, tc.index))) {
			t.Errorf("level %d group %d copied the table", tc.level, tc.index)
		}
	}
	for _, dir := range []string{p.Output, direct} {
		for _, raw := range dirs {
			if os.SameFile(parameterFile(t, raw), parameterFile(t, dir)) {
				t.Fatalf("%s: final table is not independent", dir)
			}
		}
	}
	bad := p.Output + "-bad"
	requireUnpublished(t, bad, e.Direct(bad, group(2, 1), group(1, 0), group(2, 0)), "overlapping")
	requireUnpublished(t, bad, e.Direct(bad, dirs[:6]...), "missing fragment 6")
	if err := p.Run(); err == nil || !strings.Contains(err.Error(), "already exists") {
		t.Fatalf("overwrote a successful result: %v", err)
	}

	// An independent group need not wait for unrelated fragments. Hide the
	// last fragment, repair just its failed group, then hide all raw inputs.
	p.Output += "-scheduled"
	move := func(from, to string) {
		t.Helper()
		if err := os.Rename(from, to); err != nil {
			t.Fatal(err)
		}
	}
	move(dirs[6], dirs[6]+"-pending")
	requireUnpublished(t, group(1, 3), p.RunGroup(1, 3), "frag-6")
	for _, i := range []int{2, 0, 1} {
		if err := p.RunGroup(1, i); err != nil {
			t.Fatal(err)
		}
	}
	move(dirs[6]+"-pending", dirs[6])
	if err := p.RunGroup(1, 3); err != nil {
		t.Fatal(err)
	}
	move(p.Input, p.Input+"-offline")
	for _, i := range []int{1, 0} {
		if err := p.RunGroup(2, i); err != nil {
			t.Fatal(err)
		}
	}
	move(p.Output+".groups/level-1", p.Output+".groups/offline")
	if err := p.RunGroup(3, 0); err != nil {
		t.Fatal(err)
	}
	requireSameResult(t, serial, p.Output)
}

func TestSingletonAndEmptyFragments(t *testing.T) {
	e := merge.Experiment{Topologies: 1, Samples: 2, Seed: 0, Frags: 1}
	p, dirs := simulateFragments(t, e)
	p.GroupSize = 2
	if err := p.Run(); err != nil {
		t.Fatal(err)
	}
	requireSameResult(t, dirs[0], p.Output)
	e.Frags = 12
	p, more := simulateFragments(t, e)
	p.GroupSize = 4
	if err := p.Run(); err != nil {
		t.Fatal(err)
	}
	requireSameResult(t, dirs[0], p.Output)
	last := filepath.Join(p.Output+".groups", "level-1/group-2")
	if readSummary(t, last).TotalPairs != 0 || len(readExamples(t, last)) != 0 ||
		!os.SameFile(parameterFile(t, last), parameterFile(t, more[8])) {
		t.Fatal("expected empty numeric group 8..11")
	}
	if err := os.Rename(more[11], more[11]+"-pending"); err != nil {
		t.Fatal(err)
	}
	p.Output += "-incomplete"
	p.GroupSize = 0
	requireUnpublished(t, p.Output, p.Run(), "frag-11")
}

func replaceField(t *testing.T, path, old, replacement string) {
	t.Helper()
	data := fileBytes(t, path)
	if !bytes.Contains(data, []byte(old)) {
		t.Fatalf("%q not found in %s", old, path)
	}
	if err := os.WriteFile(path, bytes.Replace(data, []byte(old), []byte(replacement), 1), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.WriteFile(path, data, 0o600); err != nil {
			t.Error(err)
		}
	})
}

func TestMergeRejectsIncompatibleInputs(t *testing.T) {
	e := merge.Experiment{Topologies: 2, Samples: 6, Seed: 0, Frags: 3}
	p, dirs := simulateFragments(t, e)
	for _, tc := range []struct {
		name, file, old, replacement string
	}{
		{"truncated", "summary.yaml", "total_pairs: 4", "total_pairs: ["},
		{"extra document", "summary.yaml", "total_pairs: 4", "total_pairs: 4\n---"},
		{"wrong direction", "summary.yaml", "row_rule: AND", "row_rule: OR"},
		{"fractional count", "summary.yaml", "attempted: 4", "attempted: 4.5"},
		{"inconsistent counts", "summary.yaml", "attempted: 4", "attempted: 3"},
		{"missing field", "summary.yaml", "solver_failed: 0", ""},
		{"unknown field", "summary.yaml", "total_pairs: 4", "total_pairs: 4\nextra: 1"},
		{"wrong grid", "examples.yaml", "points: 101", "points: 100"},
		{"missing zero", "examples.yaml", "start: 0", ""},
		{"wrong fragment", "examples.yaml", "sample_id: 2", "sample_id: 1"},
		{"bad row reference", "examples.yaml", "sample_id: 2", "sample_id: 6"},
		{"unknown status", "examples.yaml", "status: ", "status: invalid_"},
		{"missing side", "examples.yaml", "AND:", "AND: null\n    bad:"},
		{"wrong CSV header", "parameters.csv", "sample_id,seed", "seed,sample_id"},
		{"wrong CSV seed", "parameters.csv", "\n5,0,", "\n5,1,"},
		{"duplicate CSV ID", "parameters.csv", "\n5,0,", "\n4,0,"},
		{"different table", "parameters.csv", "\n5,0,", "\n5,0,0"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			replaceField(t, filepath.Join(dirs[2], tc.file), tc.old, tc.replacement)
			requireUnpublished(t, p.Output, p.Run(), tc.file)
		})
	}
	for _, bad := range []merge.Experiment{
		{Topologies: 1, Samples: 6, Seed: 0, Frags: 3},
		{Topologies: 2, Samples: 5, Seed: 0, Frags: 3},
		{Topologies: 2, Samples: 6, Seed: 1, Frags: 3},
		{Topologies: 2, Samples: 6, Seed: 0, Frags: 2},
	} {
		wrong := p
		wrong.Experiment = bad
		requireUnpublished(t, p.Output, wrong.Run(), "frag-0")
	}
	requireUnpublished(t, p.Output, e.Direct(p.Output, dirs[0], dirs[0], dirs[2]), "overlapping")
	inside := p
	inside.Output = filepath.Join(dirs[1], "result")
	requireUnpublished(t, inside.Output, inside.Run(), "separate")
	requireUnpublished(t, inside.Output, e.Direct(inside.Output, dirs...), "separate")
	p.GroupSize = 2
	for i := range 2 {
		if err := p.RunGroup(1, i); err != nil {
			t.Fatal(err)
		}
	}
	meta := filepath.Join(p.Output+".groups", "level-1/group-1/merge.yaml")
	for _, tc := range []struct{ old, replacement, want string }{
		{"first: 2", "first: 1", "coverage"},
		{"frags: 3", "frags: 4", "incompatible"},
		{"seed: 0", "", "merge.yaml"},
		{"parameters_sha256: ", "parameters_sha256: bad", "parameters.csv"},
	} {
		t.Run(tc.old, func(t *testing.T) {
			replaceField(t, meta, tc.old, tc.replacement)
			requireUnpublished(t, p.Output, p.RunGroup(2, 0), tc.want)
		})
	}
	if err := os.Remove(meta); err != nil {
		t.Fatal(err)
	}
	requireUnpublished(t, p.Output, p.RunGroup(2, 0), "merge.yaml")
}
