package merge

import (
	"crypto/sha256"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"npmp-bio/bio"
)

// Every fragment stores the *entire* table. Hash the original bytes (including
// CRLF) while validating one row at a time. Only the first input supplies the
// output table: an immutable hard link for a partial, a private copy at the root.
func (e Experiment) parameters(dir, stage string, first, final bool) (digest string, err error) {
	path := filepath.Join(dir, "parameters.csv")
	info, err := os.Lstat(path)
	if err != nil {
		return "", err
	}
	if !info.Mode().IsRegular() {
		return "", fmt.Errorf("%s is not a regular file", path)
	}

	h := sha256.New()
	var dst io.Writer = h
	if first {
		output := filepath.Join(stage, "parameters.csv")
		if final {
			var out *os.File
			out, err = os.Create(output)
			if err != nil {
				return "", err
			}
			defer func() { err = errors.Join(err, out.Close()) }()
			dst = io.MultiWriter(h, out)
		} else {
			if err := os.Link(path, output); err != nil {
				return "", fmt.Errorf("hard-link shared parameters (groups must be on the same filesystem): %w", err)
			}
			path = output
		}
	}

	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer func() { err = errors.Join(err, f.Close()) }()
	r := csv.NewReader(io.TeeReader(f, dst))
	r.ReuseRecord = true

	header := bio.ParameterHeader()
	row, err := r.Read()
	if err != nil {
		return "", fmt.Errorf("read parameters.csv header: %w", err)
	}
	if !slices.Equal(row, header) {
		return "", fmt.Errorf("invalid parameters.csv header, expected %v", header)
	}

	seed := strconv.FormatUint(e.Seed, 10)
	for i := 0; ; i++ {
		row, err := r.Read()
		if err == io.EOF {
			if i != e.Samples {
				return "", fmt.Errorf("parameters.csv has %d samples, expected %d", i, e.Samples)
			}
			return fmt.Sprintf("%x", h.Sum(nil)), nil
		}
		if err != nil {
			return "", fmt.Errorf("parameters.csv sample %d: %w", i, err)
		}
		if i >= e.Samples || row[0] != strconv.Itoa(i) || row[1] != seed {
			return "", fmt.Errorf("parameters.csv: unexpected sample_id/seed %s/%s at sample %d (expected %d samples, seed %s)", row[0], row[1], i, e.Samples, seed)
		}

		for j := 2; j < len(row); j++ {
			if strings.HasPrefix(header[j], "n_") {
				n, err := strconv.Atoi(row[j])
				if err != nil || n < 1 || n > 4 {
					return "", fmt.Errorf("parameters.csv: invalid %s at sample %d", header[j], i)
				}
				continue
			}
			x, err := strconv.ParseFloat(row[j], 64)
			if err != nil || !(x > 0) || math.IsInf(x, 0) {
				return "", fmt.Errorf("parameters.csv: invalid %s at sample %d", header[j], i)
			}
		}
	}
}
