package bio_test

import (
	"math"
	"reflect"
	"testing"

	"npmp-bio/bio"
)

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
