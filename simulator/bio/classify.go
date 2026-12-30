package bio

import (
	_ "embed"
	"encoding/csv"
	"fmt"
	"math"
	"strconv"
	"strings"
)

const maxDistance = 0.10

//go:embed unfold.csv
var referenceData string

// Keep file order so that equal distances resolve as in Python's dictionary.
type Reference struct {
	Name  string
	Curve []float64
}

func curveRange(curve []float64) (float64, float64) {
	low, high := curve[0], curve[0]
	for _, x := range curve[1:] {
		low, high = math.Min(low, x), math.Max(high, x)
	}
	return low, high - low
}

func normalize(curve []float64, low, span float64) []float64 {
	result := make([]float64, len(curve))
	for i, x := range curve {
		result[i] = (x - low) / span
	}
	return result
}

// LoadReferences parses and normalizes the embedded UNFOLD reference curves.
func LoadReferences() ([]Reference, error) {
	rows, err := csv.NewReader(strings.NewReader(referenceData)).ReadAll()
	if err != nil {
		return nil, err
	}

	var refs []Reference
	for _, row := range rows[1:] {
		curve := make([]float64, len(row)-1)
		for i := range curve {
			curve[i], err = strconv.ParseFloat(row[i], 64)
			if err != nil {
				return nil, err
			}
		}

		id, err := strconv.Atoi(row[len(row)-1])
		if err != nil {
			return nil, err
		}
		low, span := curveRange(curve)
		refs = append(refs, Reference{fmt.Sprintf("FID%02d", id), normalize(curve, low, span)})
	}
	return refs, nil
}

// DTWDistance returns the square root of the accumulated squared warping cost.
func DTWDistance(first, second []float64) float64 {
	previous := make([]float64, len(second)+1)
	current := make([]float64, len(previous))
	for j := 1; j < len(previous); j++ {
		previous[j] = math.Inf(1)
	}

	for _, x := range first {
		current[0] = math.Inf(1)
		for j, y := range second {
			current[j+1] = (x-y)*(x-y) + math.Min(previous[j], math.Min(previous[j+1], current[j]))
		}
		previous, current = current, previous
	}
	return math.Sqrt(previous[len(second)])
}

// Classify returns the nearest reference label and scaled distance, or unknown.
func Classify(output []float64, references []Reference) (string, *float64) {
	low, span := curveRange(output)
	if span <= 1e-5 {
		return "unknown", nil
	}

	curve := normalize(output, low, span)
	var best string
	distance := math.Inf(1)
	for _, ref := range references {
		d := DTWDistance(curve, ref.Curve)
		if d < distance {
			best, distance = ref.Name, d
		}
	}

	distance /= math.Sqrt(float64(len(curve)))
	if distance > maxDistance {
		return "unknown", &distance
	}
	return best, &distance
}
