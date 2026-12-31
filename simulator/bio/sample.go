package bio

import (
	"math"
	"math/rand/v2"
)

// GenerateParameters samples parameter sets with a Latin hypercube and a separate seeded stream.
func GenerateParameters(count int, seed uint64) []Parameters {
	rng := rand.New(rand.NewPCG(seed, seed))
	rows := make([][21]float64, count)
	for i := range rows {
		for j := range rows[i] {
			rows[i][j] = rng.Float64()
		}
	}

	for j := 0; j < 21; j++ {
		permutation := rng.Perm(count)
		for i := range rows {
			rows[i][j] = (float64(permutation[i]+1) - rows[i][j]) / float64(count)
		}
	}

	parameterSets := make([]Parameters, count)
	for i, row := range rows {
		for j := 0; j < 3; j++ {
			parameterSets[i].Tau[j] = math.Pow(10, 2*row[j])
		}
		for j := 0; j < 9; j++ {
			parameterSets[i].K[j/3][j%3] = math.Pow(10, -3+3*row[3+j])
			parameterSets[i].N[j/3][j%3] = int(math.RoundToEven(1 + 3*row[12+j]))
		}
	}
	return parameterSets
}
