package bio

import "math"

type State [3]float64

// Logic combines incoming regulatory signals. Its zero value is AND.
type Logic bool

const (
	AND Logic = false
	OR  Logic = true
)

func (logic Logic) String() string {
	if logic == OR {
		return "OR"
	}
	return "AND"
}

type Parameters struct {
	Tau State
	K   [3][3]float64
	N   [3][3]int
}

func activate(x, k float64, n int) float64 {
	xn, kn := math.Pow(x, float64(n)), math.Pow(k, float64(n))
	return xn / (kn + xn)
}

func repress(x, k float64, n int) float64 {
	xn, kn := math.Pow(x, float64(n)), math.Pow(k, float64(n))
	return kn / (kn + xn)
}

func derivatives(state State, graph Topology, params Parameters, logic Logic, stimulus float64) State {
	var result State
	for target := range result {
		production, regulated := 0.0, false
		if logic == AND {
			production = 1
		}

		for source := range state {
			edge := graph[source][target]
			if edge == 0 {
				continue
			}

			x := math.Max(state[source], 0)
			response := activate
			if edge != 1 {
				response = repress
			}
			signal := response(x, params.K[source][target], params.N[source][target])

			if logic == AND {
				production *= signal
			} else {
				production += signal
			}
			regulated = true
		}

		if !regulated {
			production = 1
		}
		if target == 0 {
			production *= activate(stimulus, 0.4, 1)
		}
		result[target] = (production - state[target]) / params.Tau[target]
	}
	return result
}
