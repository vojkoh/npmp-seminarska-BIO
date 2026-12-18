package tests

import (
	"bytes"
	"encoding/csv"
	"math"
	"npmp-bio/bio"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestEnumeration(t *testing.T) {
	all, reachable := bio.GenerateTopologies(), bio.ReachableTopologies()
	if len(all) != 19683 || len(reachable) != 16038 {
		t.Fatal(len(all), len(reachable))
	}
	seen := make(map[bio.Topology]bool)
	for _, graph := range all {
		if seen[graph] {
			t.Fatal("duplicate graph")
		}
		seen[graph] = true
	}
	for _, test := range []struct {
		graph bio.Topology
		want  bool
	}{
		{bio.Topology{{0, -1, 0}, {0, 0, 1}, {0, 0, 0}}, true},
		{bio.Topology{{0, 0, 1}, {0, 0, 0}, {0, 0, 0}}, true},
		{bio.Topology{{1, 0, 0}, {0, 0, 0}, {1, 0, 1}}, false},
	} {
		got, err := bio.HasInputOutputPath(test.graph)
		if err != nil || got != test.want {
			t.Fatal(got, err)
		}
	}
	if _, err := bio.HasInputOutputPath(bio.Topology{{0, 0, 2}}); err == nil {
		t.Fatal("invalid edge accepted")
	}
}

func unitParameters() bio.Parameters {
	p := bio.Parameters{Tau: bio.State{1, 1, 1}}
	for i := 0; i < 3; i++ {
		for j := 0; j < 3; j++ {
			p.K[i][j], p.N[i][j] = 1, 1
		}
	}
	return p
}

func TestStepEquilibria(t *testing.T) {
	graph, params := bio.Topology{{0, 0, 1}, {0, 0, 1}}, unitParameters()
	for _, logic := range [...]bio.Logic{bio.AND, bio.OR} {
		trace, err := bio.SimulateSingle(graph, params, logic)
		if err != nil {
			t.Fatal(err)
		}
		for i, a := range []float64{0.06 / 0.46, 0.6} {
			want := a / (1 + a) * 0.5
			if logic == bio.OR {
				want = a/(1+a) + 0.5
			}
			if math.Abs(trace[i*100]-want) > 1e-8 {
				t.Fatalf("%s: %g != %g", logic, trace[i*100], want)
			}
		}
	}
	graph[1][2] = 0
	and, _ := bio.SimulateSingle(graph, params, bio.AND)
	or, _ := bio.SimulateSingle(graph, params, bio.OR)
	if !reflect.DeepEqual(and, or) {
		t.Fatal("single regulator differs")
	}
	graph[1][1], params.N[1][1] = 1, 2
	if _, err := bio.SimulateSingle(graph, params, bio.AND); err != bio.SimulationError("baseline_low") {
		t.Fatal(err)
	}
}

func TestLatinHypercube(t *testing.T) {
	parameterSets := bio.GenerateParameters(100, 7)
	if !reflect.DeepEqual(parameterSets, bio.GenerateParameters(100, 7)) {
		t.Fatal("not deterministic")
	}
	if reflect.DeepEqual(parameterSets, bio.GenerateParameters(100, 8)) {
		t.Fatal("seed ignored")
	}
	var occupied [12][100]bool
	for _, p := range parameterSets {
		for j, tau := range p.Tau {
			bin := int(math.Floor(50 * math.Log10(tau)))
			if bin < 0 || bin >= 100 || occupied[j][bin] {
				t.Fatal("invalid tau stratum", bin)
			}
			occupied[j][bin] = true
		}
		for j := 0; j < 9; j++ {
			k, n := p.K[j/3][j%3], p.N[j/3][j%3]
			if k < 0.001 || k > 1 || n < 1 || n > 4 {
				t.Fatal(p)
			}
			bin := int(math.Floor(100 * (math.Log10(k) + 3) / 3))
			if bin < 0 || bin >= 100 || occupied[3+j][bin] {
				t.Fatal("invalid K stratum", bin)
			}
			occupied[3+j][bin] = true
		}
	}
}

func TestClassification(t *testing.T) {
	if bio.DTWDistance([]float64{0, 1, 1}, []float64{0, 0, 1}) != 0 {
		t.Fatal("DTW")
	}
	refs, err := bio.LoadReferences()
	if err != nil || len(refs) != 20 {
		t.Fatal(len(refs), err)
	}
	for _, ref := range refs {
		curve := make([]float64, len(ref.Curve))
		for i, x := range ref.Curve {
			curve[i] = 3 + 2*x
		}
		label, distance := bio.Classify(curve, refs)
		if label != ref.Name || distance == nil || *distance > 1e-12 {
			t.Fatal(label, ref.Name, distance)
		}
	}
	constant, alternating := make([]float64, 101), make([]float64, 101)
	for i := range constant {
		constant[i], alternating[i] = 1, float64(i%2)
	}
	if label, d := bio.Classify(constant, refs); label != "unknown" || d != nil {
		t.Fatal(label, d)
	}
	if label, _ := bio.Classify(alternating, refs); label != "unknown" {
		t.Fatal(label)
	}
	if label, distance := bio.Classify(alternating, nil); label != "unknown" || distance == nil || !math.IsInf(*distance, 1) {
		t.Fatalf("expected unknown with infinite distance without references; got %q, %v", label, distance)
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

func TestPairedCSV(t *testing.T) {
	simOpts := bio.SimulationOptions{Topologies: 2, ParameterSets: 2}
	execOpts := bio.ExecutionOptions{Workers: 1, Frags: 1}
	output := filepath.Join(t.TempDir(), "nested", "run")
	if err := bio.Run(output, simOpts, 42, execOpts); err != nil {
		t.Fatal(err)
	}
	parameters := readCSV(t, filepath.Join(output, "parameters.csv"))
	rows := readCSV(t, filepath.Join(output, "runs.csv"))
	if len(parameters) != 3 || len(parameters[0]) != 23 || len(rows) != 9 || len(rows[0]) != 116 {
		t.Fatal("CSV dimensions")
	}
	if rows[0][2] != "AA" || rows[0][10] != "CC" || rows[0][115] != "C_100" {
		t.Fatal(rows[0])
	}
	for i := 1; i < len(rows); i += 2 {
		a, b := rows[i], rows[i+1]
		if !reflect.DeepEqual(a[:11], b[:11]) || a[11] != "AND" || b[11] != "OR" {
			t.Fatal("not paired")
		}
	}
	for _, row := range rows[1:] {
		if (row[115] != "") != (row[12] == "ok") || (row[13] != "") != (row[12] == "ok") {
			t.Fatal("status/trace mismatch")
		}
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
	other := filepath.Join(t.TempDir(), "run")
	if err := bio.Run(other, simOpts, 42, execOpts); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(rows, readCSV(t, filepath.Join(other, "runs.csv"))) {
		t.Fatal("runs not reproducible")
	}
}

func TestCLI(t *testing.T) {
	var out, stderr bytes.Buffer
	for _, args := range [][]string{{"bogus"}, {"--seed", "-1"}, {"count-topologies", "extra"}, {"--samples", "0"}} {
		if code := runCLI(t, args, &out, &stderr); code != 2 {
			t.Fatal(args, code)
		}
	}
	if code := runCLI(t, []string{"--help"}, &out, &stderr); code != 0 {
		t.Fatal(code)
	}
}

type solverResult struct {
	Status, Label string
	Trace         []float64
	Distance      *float64
}

type solverFixture struct {
	Graph  bio.Topology
	Params bio.Parameters
	Logic  string
	solverResult
}

func TestSolverFailure(t *testing.T) {
	for _, tau := range []float64{0, math.Inf(1)} {
		params := unitParameters()
		params.Tau[0] = tau
		trace, err := bio.SimulateSingle(bio.Topology{{0, 0, 1}}, params, bio.AND)
		if trace != nil || err != bio.SimulationError("solver_failed") {
			t.Errorf("tau %g: trace %v, error %v; want solver_failed", tau, trace, err)
		}
	}
}

func checkSolverParity(t *testing.T, fixtures []solverFixture, atol, rtol float64) {
	t.Helper()
	refs, err := bio.LoadReferences()
	if err != nil {
		t.Fatal(err)
	}
	for i, f := range fixtures {
		var logic bio.Logic
		switch f.Logic {
		case "AND":
			logic = bio.AND
		case "OR":
			logic = bio.OR
		default:
			t.Fatalf("fixture %d: invalid logic %q", i, f.Logic)
		}
		trace, err := bio.SimulateSingle(f.Graph, f.Params, logic)
		if f.Status != "ok" {
			if trace != nil || err == nil || err.Error() != f.Status {
				t.Errorf("fixture %d: want no trace and status %s, got %d points and %v", i, f.Status, len(trace), err)
			}
			continue
		}
		if err != nil {
			t.Errorf("fixture %d: %v", i, err)
			continue
		}
		if len(trace) != 101 || len(trace) != len(f.Trace) {
			t.Errorf("fixture %d: got %d trace points; expected 101 (reference has %d)", i, len(trace), len(f.Trace))
			continue
		}
		for j, want := range f.Trace {
			if !(math.Abs(trace[j]-want) <= atol+rtol*math.Abs(want)) {
				t.Errorf("fixture %d time %d: %g != %g", i, j, trace[j], want)
				break
			}
		}
		label, distance := bio.Classify(trace, refs)
		if label != f.Label {
			t.Errorf("fixture %d: class %s != %s", i, label, f.Label)
		}
		if (distance == nil) != (f.Distance == nil) {
			t.Errorf("fixture %d: distance presence", i)
		} else if distance != nil && !(math.Abs(*distance-*f.Distance) <= 1e-6) {
			t.Errorf("fixture %d: distance %g != %g", i, *distance, *f.Distance)
		}
	}
}
