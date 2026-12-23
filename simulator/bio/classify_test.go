package bio_test

import (
	"math"
	"testing"

	"npmp-bio/bio"
)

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
