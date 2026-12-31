package bio

import (
	"math"
	"testing"
)

func TestFailedBaselineHasNoDiagnostics(t *testing.T) {
	trace, baseline, err := simulateSingle(Topology{}, Parameters{Tau: State{math.Inf(1), 1, 1}}, AND)
	if trace != nil || baseline != nil || err != SimulationError("solver_failed") {
		t.Fatalf("got trace %v, baseline %v and error %v", trace, baseline, err)
	}
}
