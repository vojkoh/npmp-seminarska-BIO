package bio_test

import (
	"math"
	"reflect"
	"testing"

	"npmp-bio/bio"
)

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
