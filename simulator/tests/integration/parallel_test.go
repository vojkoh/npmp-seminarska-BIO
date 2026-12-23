package integration

import (
	"bytes"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"

	"npmp-bio/bio"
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
		for _, file := range []string{"parameters.csv", "summary.yaml", "examples.yaml"} {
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
	// Single-pair fragments provide the candidates before any outcomes are deduplicated.
	singlePairs := make([]savedPair, total)
	for _, frags := range []int{total + 3, 1, 2, 5} {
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
				checkTopologyTotals(t, summary.PerTopology[topologyID], count)
			}
			examples := readExamples(t, output)
			if frags > total {
				if len(examples) != int(pairs) {
					t.Fatalf("single-pair fragment %d has %d examples for %d pairs", frag, len(examples), pairs)
				}
				if pairs == 1 {
					p := examples[0]
					if p.TopologyID != selected[frag/simOpts.ParameterSets] || p.SampleID != frag%simOpts.ParameterSets {
						t.Fatalf("fragment %d has unexpected example IDs %d/%d", frag, p.TopologyID, p.SampleID)
					}
					singlePairs[frag] = p
				}
				continue
			}
			wantExamples := make([]savedPair, 0)
			seen := make(map[[2]string]bool)
			for ordinal := frag; ordinal < total; ordinal += frags {
				p := singlePairs[ordinal]
				key := p.outcomes()
				if !seen[key] {
					wantExamples = append(wantExamples, p)
					seen[key] = true
				}
			}
			if !reflect.DeepEqual(examples, wantExamples) {
				t.Fatalf("fragment %d/%d retained the wrong examples", frag, frags)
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
}
