package tests

import (
	"bytes"
	"fmt"
	"maps"
	"npmp-bio/bio"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func fileBytes(t *testing.T, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestParallelAndFragmentedEquivalence(t *testing.T) {
	simOpts := bio.SimulationOptions{Topologies: 3, ParameterSets: 4}
	total := simOpts.Topologies * simOpts.ParameterSets
	base := t.TempDir()
	serial := filepath.Join(base, "serial")
	if err := bio.Run(serial, simOpts, 42, bio.ExecutionOptions{Workers: 1, Frags: 1}); err != nil {
		t.Fatal(err)
	}
	for _, workers := range []int{1, 2, 4, 100} {
		parallel := filepath.Join(base, fmt.Sprintf("workers-%d", workers))
		if err := bio.Run(parallel, simOpts, 42, bio.ExecutionOptions{Workers: workers, Frags: 1}); err != nil {
			t.Fatal(err)
		}
		for _, file := range []string{"parameters.csv", "summary.yaml"} {
			if !bytes.Equal(fileBytes(t, filepath.Join(serial, file)), fileBytes(t, filepath.Join(parallel, file))) {
				t.Fatalf("%s differs with %d workers", file, workers)
			}
		}
	}
	serialSummary := readSummary(t, serial)
	if serialSummary.TotalPairs != uint64(total) || len(serialSummary.PerTopology) != simOpts.Topologies {
		t.Fatal("serial run has incorrect pair or topology count")
	}
	selected := slices.Sorted(maps.Keys(serialSummary.PerTopology))
	for _, frags := range []int{1, 2, 5, total + 3} {
		for frag := 0; frag < frags; frag++ {
			output := filepath.Join(base, fmt.Sprintf("frags-%d-%d", frags, frag))
			if err := bio.Run(output, simOpts, 42, bio.ExecutionOptions{Workers: 3, Frags: frags, FragID: frag}); err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(fileBytes(t, filepath.Join(serial, "parameters.csv")), fileBytes(t, filepath.Join(output, "parameters.csv"))) {
				t.Fatal("parameters differ across fragments")
			}
			summary := readSummary(t, output)
			want := make(map[int]uint64)
			var pairs uint64
			for pair := frag; pair < total; pair += frags {
				want[selected[pair/simOpts.ParameterSets]]++
				pairs++
			}
			if summary.TotalPairs != pairs || summary.PerTopology == nil || len(summary.PerTopology) != len(want) {
				t.Fatalf("frag %d/%d: expected %d pairs across %d topologies", frag, frags, pairs, len(want))
			}
			checkRuleTotals(t, summary.Rules, pairs)
			for topologyID, count := range want {
				checkRuleTotals(t, summary.PerTopology[topologyID], count)
			}
		}
	}
}

func TestExecutionValidation(t *testing.T) {
	simOpts := bio.SimulationOptions{Topologies: 2, ParameterSets: 2}
	for _, options := range []bio.ExecutionOptions{
		{Workers: 0, Frags: 1}, {Workers: -1, Frags: 1},
		{Workers: 1, Frags: 0}, {Workers: 1, Frags: -1},
		{Workers: 1, Frags: 2, FragID: -1}, {Workers: 1, Frags: 2, FragID: 2},
	} {
		output := filepath.Join(t.TempDir(), "invalid")
		if err := bio.Run(output, simOpts, 0, options); err == nil {
			t.Fatal("accepted", options)
		}
		if _, err := os.Stat(output); !os.IsNotExist(err) {
			t.Fatal("created output for invalid options")
		}
	}
	for _, flags := range [][]string{{"--workers", "0"}, {"--frags", "0"}, {"--frag-id", "1"}} {
		var stdout, stderr bytes.Buffer
		if runCLI(t, flags, &stdout, &stderr) != 2 {
			t.Fatal(flags)
		}
	}
}
