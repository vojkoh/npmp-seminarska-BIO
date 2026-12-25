package e2e

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestMergeCLI(t *testing.T) {
	base := t.TempDir()
	bin := filepath.Join(base, "merge")
	if out, err := exec.Command("go", "build", "-o", bin, "../../cmd/merge").CombinedOutput(); err != nil {
		t.Fatalf("build merger: %v: %s", err, out)
	}
	job, final := filepath.Join(base, "job"), filepath.Join(base, "final")
	settings := []string{"--topologies", "1", "--samples", "3", "--frags", "2", "--seed", "0"}
	args := append(slices.Clone(settings), "--input", job, "--output", final)
	fail := func(args []string, want string) {
		t.Helper()
		out, err := exec.Command(bin, args...).CombinedOutput()
		if err == nil || !strings.Contains(string(out), want) {
			t.Fatalf("%q: expected failure containing %q, got %v: %s", args, want, err, out)
		}
		if _, err := os.Stat(final); !os.IsNotExist(err) {
			t.Fatalf("failed command published %s", final)
		}
	}
	for i := 0; i < len(settings); i += 2 {
		fail(slices.Delete(slices.Clone(args), i, i+2), settings[i])
	}
	for _, size := range []string{"0", "1", "-1"} {
		fail(append(args, "--group-size", size), "at least two")
	}
	fail(append(args, "--group-size", "2", "--group", "1:1"), "group must")
	fail(append(args, "--group-size", "2", "--group", "2:0"), "level must")
	fail(append(args, "--group", "1:0"), "group size")
	for _, i := range []string{"0", "1"} {
		dir := filepath.Join(job, "frag-"+i)
		simArgs := append(settings, "--workers", "1", "--frag-id", i, "--output", dir)
		if out, err := exec.Command(executable, simArgs...).CombinedOutput(); err != nil {
			t.Fatalf("simulate: %v: %s", err, out)
		}
		if i == "0" {
			fail(args, "frag-1")
		}
	}
	if out, err := exec.Command(bin, args...).CombinedOutput(); err != nil {
		t.Fatalf("direct merge: %v: %s", err, out)
	}
	other := filepath.Join(base, "by-group")
	byGroup := append(settings, "--input", job, "--output", other, "--group-size", "2", "--group", "1:0")
	if out, err := exec.Command(bin, byGroup...).CombinedOutput(); err != nil {
		t.Fatalf("group: %v: %s", err, out)
	}
	for _, name := range []string{"summary.yaml", "examples.yaml", "parameters.csv", "merge.yaml"} {
		a, errA := os.ReadFile(filepath.Join(final, name))
		b, errB := os.ReadFile(filepath.Join(other, name))
		if errA != nil || errB != nil || !bytes.Equal(a, b) {
			t.Fatalf("%s missing or different: %v, %v", name, errA, errB)
		}
	}
}
