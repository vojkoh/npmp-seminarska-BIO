package integration

import (
	"encoding/csv"
	"os"
	"path/filepath"
	"testing"

	"npmp-bio/bio"
)

func TestRunOutput(t *testing.T) {
	simOpts := bio.SimulationOptions{Topologies: 2, ParameterSets: 2}
	execOpts := bio.ExecutionOptions{Workers: 1, Frags: 1}
	output := filepath.Join(t.TempDir(), "nested", "run")
	if err := bio.Run(output, simOpts, 42, execOpts); err != nil {
		t.Fatal(err)
	}
	parameters := readCSV(t, filepath.Join(output, "parameters.csv"))
	if len(parameters) != 3 || len(parameters[0]) != 23 {
		t.Fatal("parameter CSV dimensions")
	}
	entries, err := os.ReadDir(output)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 3 || entries[0].Name() != "examples.yaml" || entries[1].Name() != "parameters.csv" || entries[2].Name() != "summary.yaml" {
		t.Fatalf("unexpected output files: %v", entries)
	}
	summary := readSummary(t, output)
	if summary.TotalPairs != 4 || len(summary.PerTopology) != 2 {
		t.Fatal("unexpected number of pairs or topologies")
	}
	checkRuleTotals(t, summary.Rules, 4)
	for _, topology := range summary.PerTopology {
		checkTopologyTotals(t, topology, 2)
	}
	if err := bio.Run(output, simOpts, 42, execOpts); err == nil {
		t.Fatal("overwrote output")
	}
	for _, invalid := range []bio.SimulationOptions{
		{Topologies: 0, ParameterSets: 1},
		{Topologies: 16039, ParameterSets: 1},
		{Topologies: 1, ParameterSets: 0},
	} {
		path := filepath.Join(t.TempDir(), "invalid")
		if err := bio.Run(path, invalid, 0, execOpts); err == nil {
			t.Fatal("invalid counts accepted")
		}
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Fatal("created invalid output")
		}
	}
}

func readCSV(t *testing.T, path string) [][]string {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	rows, err := csv.NewReader(f).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	return rows
}
