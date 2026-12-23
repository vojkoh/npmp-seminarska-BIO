package e2e

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

var executable string

// Build the real CLI once for the end-to-end suite.
func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "npmp-bio-tests-")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	executable = filepath.Join(dir, "npmp-bio")
	cmd := exec.Command("go", "build", "-o", executable, "../..")
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	code := 1
	if err := cmd.Run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
	} else {
		code = m.Run()
	}
	os.RemoveAll(dir)
	os.Exit(code)
}

func runCLI(t *testing.T, args []string, stdout, stderr io.Writer) int {
	t.Helper()
	cmd := exec.Command(executable, args...)
	cmd.Stdout, cmd.Stderr = stdout, stderr
	if err := cmd.Run(); err != nil {
		if exit, ok := err.(*exec.ExitError); ok {
			return exit.ExitCode()
		}
		t.Fatal(err)
	}
	return 0
}

func TestCLIUsage(t *testing.T) {
	for _, tt := range []struct {
		name string
		args []string
		code int
		out  string
		err  string
	}{
		{"short help", []string{"-h"}, 0, "", "Usage of npmp-bio:"},
		{"long help", []string{"--help"}, 0, "", "-workers"},
		{"parameter set help", []string{"--help"}, 0, "", "number of shared parameter sets per topology"},
		{"unknown argument", []string{"unknown"}, 2, "", "unexpected arguments"},
		{"removed counting command", []string{"count-topologies"}, 2, "", "unexpected arguments"},
		{"removed pilot command", []string{"pilot"}, 2, "", "unexpected arguments"},
		{"removed simulate command", []string{"simulate"}, 2, "", "unexpected arguments"},
		{"unknown flag", []string{"--unknown"}, 2, "", "flag provided but not defined"},
		{"negative seed", []string{"--seed", "-1"}, 2, "", "invalid value"},
		{"zero samples", []string{"--samples", "0"}, 2, "", "positive number of parameter sets"},
		{"zero workers", []string{"--workers", "0"}, 2, "", "workers must be positive"},
		{"zero fragments", []string{"--frags", "0"}, 2, "", "frags must be positive"},
		{"out-of-range fragment ID", []string{"--frag-id", "1"}, 2, "", "frag-id must be in [0, frags)"},
		{"extra removed-command argument", []string{"count-topologies", "extra"}, 2, "", "unexpected arguments"},
		{"invalid flag value", []string{"--samples", "bad"}, 2, "", "invalid value"},
		{"missing flag value", []string{"--samples"}, 2, "", "flag needs an argument"},
		{"unexpected argument", []string{"extra", "--samples", "1"}, 2, "", "unexpected arguments"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			if code := runCLI(t, tt.args, &stdout, &stderr); code != tt.code {
				t.Fatalf("exit code = %d, want %d; stderr: %s", code, tt.code, &stderr)
			}
			for _, stream := range []struct{ got, want string }{
				{stdout.String(), tt.out}, {stderr.String(), tt.err},
			} {
				if (stream.want == "" && stream.got != "") || !strings.Contains(stream.got, stream.want) {
					t.Errorf("output = %q, want %q", stream.got, stream.want)
				}
			}
		})
	}
}

func TestCLIFlags(t *testing.T) {
	output := filepath.Join(t.TempDir(), "results")
	var stdout, stderr bytes.Buffer
	args := []string{"--topologies", "1", "--samples", "1", "--seed", "42", "--workers", "2", "--frags", "2", "--frag-id", "0", "--output", output}
	if code := runCLI(t, args, &stdout, &stderr); code != 0 {
		t.Fatalf("exit code = %d; stderr: %s", code, &stderr)
	}
	if stdout.String() != "Saved simulations to "+output+"\n" || stderr.Len() != 0 {
		t.Fatalf("stdout: %s; stderr: %s", &stdout, &stderr)
	}
	for _, name := range []string{"examples.yaml", "parameters.csv", "summary.yaml"} {
		if _, err := os.Stat(filepath.Join(output, name)); err != nil {
			t.Fatal(err)
		}
	}
}
