package tests

import (
	"bytes"
	"fmt"
	"npmp-bio/bio"
	"os"
	"path/filepath"
	"reflect"
	"strings"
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
		for _, file := range []string{"parameters.csv", "runs.csv"} {
			if !bytes.Equal(fileBytes(t, filepath.Join(serial, file)), fileBytes(t, filepath.Join(parallel, file))) {
				t.Fatalf("%s differs with %d workers", file, workers)
			}
		}
	}
	serialRows := readCSV(t, filepath.Join(serial, "runs.csv"))
	if len(serialRows) != 1+2*total {
		t.Fatalf("got %d serial rows, want %d", len(serialRows), 1+2*total)
	}
	for _, frags := range []int{1, 2, 5, total + 3} {
		seen := make(map[string]bool)
		for frag := 0; frag < frags; frag++ {
			output := filepath.Join(base, fmt.Sprintf("frags-%d-%d", frags, frag))
			if err := bio.Run(output, simOpts, 42, bio.ExecutionOptions{Workers: 3, Frags: frags, FragID: frag}); err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(fileBytes(t, filepath.Join(serial, "parameters.csv")), fileBytes(t, filepath.Join(output, "parameters.csv"))) {
				t.Fatal("parameters differ across fragments")
			}
			rows := readCSV(t, filepath.Join(output, "runs.csv"))
			if !reflect.DeepEqual(rows[0], serialRows[0]) {
				t.Fatal("header mismatch")
			}
			want := [][]string{serialRows[0]}
			for pair := frag; pair < total; pair += frags {
				want = append(want, serialRows[1+2*pair], serialRows[2+2*pair])
			}
			if !reflect.DeepEqual(rows, want) {
				t.Fatalf("frag %d/%d mismatch", frag, frags)
			}
			for _, row := range rows[1:] {
				key := strings.Join(row[:2], "/") + "/" + row[11]
				if seen[key] {
					t.Fatal("duplicate row", key)
				}
				seen[key] = true
			}
		}
		if len(seen) != len(serialRows)-1 {
			t.Fatal("missing rows", frags)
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
