package tests

import (
	"npmp-bio/bio"
	"path/filepath"
	"strconv"
	"testing"
)

func TestRunOrdersPairs(t *testing.T) {
	output := filepath.Join(t.TempDir(), "run")
	simOpts := bio.SimulationOptions{Topologies: 1, ParameterSets: 10}
	execOpts := bio.ExecutionOptions{Workers: 4, Frags: 1}
	if err := bio.Run(output, simOpts, 42, execOpts); err != nil {
		t.Fatal(err)
	}
	rows := readCSV(t, filepath.Join(output, "runs.csv"))
	if len(rows) != 1+2*simOpts.ParameterSets {
		t.Fatalf("got %d rows, want %d", len(rows), 1+2*simOpts.ParameterSets)
	}
	for id := 0; id < simOpts.ParameterSets; id++ {
		for i, logic := range []string{"AND", "OR"} {
			row := rows[1+2*id+i]
			if row[1] != strconv.Itoa(id) || row[11] != logic {
				t.Fatalf("sample %d %s: got sample %q, logic %q", id, logic, row[1], row[11])
			}
			if row[12] == "" {
				t.Fatalf("sample %d %s has no status", id, logic)
			}
		}
	}
}
