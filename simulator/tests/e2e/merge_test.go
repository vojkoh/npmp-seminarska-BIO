package e2e

import (
	"bytes"
	"encoding/csv"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

func buildMerger(t *testing.T, base string) string {
	t.Helper()
	bin := filepath.Join(base, "bin", "merge")
	if out, err := exec.Command("go", "build", "-o", bin, "../../cmd/merge").CombinedOutput(); err != nil {
		t.Fatalf("build merger: %v: %s", err, out)
	}
	return bin
}

func TestMergeCLI(t *testing.T) {
	base := t.TempDir()
	bin := buildMerger(t, base)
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

func TestBatchMerge(t *testing.T) {
	base := t.TempDir()
	buildMerger(t, base)
	script, err := filepath.Abs("../../merge.sbatch")
	if err != nil {
		t.Fatal(err)
	}
	simulate := func(output string, extra ...string) {
		t.Helper()
		args := []string{"--topologies", "8", "--samples", "4", "--seed", "42", "--workers", "2", "--output", output}
		if out, err := exec.Command(executable, append(args, extra...)...).CombinedOutput(); err != nil {
			t.Fatalf("simulate %s: %v: %s", output, err, out)
		}
	}
	merge := func(job string) ([]byte, error) {
		// Run the actual batch command with a distinct job ID and no Slurm tools on PATH.
		cmd := exec.Command("bash", script, job, "3")
		cmd.Dir = base
		cmd.Env = []string{"PATH=" + filepath.Join(base, "bin"), "SLURM_JOB_ID=99999",
			"SLURM_CPUS_PER_TASK=1", "topologies=8", "samples=4", "seed=42"}
		return cmd.CombinedOutput()
	}

	reference := filepath.Join(base, "reference")
	job := filepath.Join(base, "job-41001")
	simulate(reference)
	for _, id := range []string{"2", "0", "1"} {
		simulate(filepath.Join(job, "frag-"+id), "--frags", "3", "--frag-id", id)
	}
	if out, err := merge(job); err != nil {
		t.Fatalf("batch merge: %v: %s", err, out)
	}
	checkBatchResult(t, reference, filepath.Join(job, "final"))

	incomplete := t.TempDir()
	for _, name := range []string{"frag-0", "frag-2"} {
		if err := os.CopyFS(filepath.Join(incomplete, name), os.DirFS(filepath.Join(job, name))); err != nil {
			t.Fatal(err)
		}
	}
	if out, err := merge(incomplete); err == nil || !strings.Contains(string(out), "frag-1") {
		t.Fatalf("expected missing frag-1 failure, got %v: %s", err, out)
	}
	if _, err := os.Lstat(filepath.Join(incomplete, "final")); !os.IsNotExist(err) {
		t.Fatalf("expected no final result after failed merge, got %v", err)
	}
	t.Log("missing frag-1 rejected; no final result published")
}

func checkBatchResult(t *testing.T, reference, final string) {
	t.Helper()
	read := func(dir, name string) []byte {
		t.Helper()
		data, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		return data
	}
	for _, name := range []string{"summary.yaml", "examples.yaml"} {
		var want, got any
		if err := yaml.Unmarshal(read(reference, name), &want); err != nil {
			t.Fatal(err)
		}
		if err := yaml.Unmarshal(read(final, name), &got); err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("decoded %s differs from the unfragmented run", name)
		}
	}
	var counts struct {
		Pairs int `yaml:"total_pairs"`
		Rules map[string]struct{ Attempted int }
	}
	if err := yaml.Unmarshal(read(final, "summary.yaml"), &counts); err != nil {
		t.Fatal(err)
	}
	if counts.Pairs != 32 || counts.Rules["AND"].Attempted != 32 || counts.Rules["OR"].Attempted != 32 {
		t.Fatalf("expected 32 pairs and 64 attempts, got %+v", counts)
	}
	parameters := func(dir string) [][]string {
		t.Helper()
		rows, err := csv.NewReader(bytes.NewReader(read(dir, "parameters.csv"))).ReadAll()
		if err != nil {
			t.Fatal(err)
		}
		return rows
	}
	if rows := parameters(final); len(rows) != 5 || !reflect.DeepEqual(rows, parameters(reference)) {
		t.Fatal("expected the same CSV header and four shared parameter rows")
	}
	t.Log("32 pairs, 64 attempts; summaries, examples, traces and four parameter rows match")
}
