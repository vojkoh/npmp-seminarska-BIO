# npmp-seminarska-BIO

## Simulator

To use (inside the `simulator/` directory):

```bash
go build ./...
go test ./...
go run . --topologies 1 --samples 100 --seed 42 --workers 8 --output results/example
go build -o bin/npmp-bio .
```

This runs the simulator such that one topology is used and 100 different random samples are tested on it.

Running the simulator produces `summary.yaml`, `examples.yaml` and `parameters.csv` files described in [OUTPUT_SHAPE.md](OUTPUT_SHAPE.md)

### Check the two jobs locally (no Slurm required)

Run from the checkout root with Bash, Go and just. Both checks use temporary directories.

```bash
cd simulator
just check-afterok
just check-merge
```

- **Submission:** the [mock check](simulator/tests/e2e/check-afterok.sh) puts a fake `sbatch` first on `PATH` and calls the real launcher. It checks both ID formats, failure handling, the whole-array dependency, original job directory and fragment count. It submits nothing.
- **Programs:** the [binary test](simulator/tests/e2e/merge_test.go) runs 8 topologies × 4 samples with seed 42 and 2 workers, first unfragmented, then fragments 2, 0, 1. It runs the actual merge batch script locally and compares decoded summaries, pairs, traces and CSV rows (32 pairs, 64 attempts). A separate input missing fragment 1 must fail without publishing `final`.

### Submit one preset on SLING

From `simulator/` on the shared filesystem, build **both** binaries for the target architecture. Run `bash ./simulate.sh PRESET` with just one of `test`, `with100`, `with200` or `with500`.

The launcher prints the simulation array ID, submits one [direct merge](simulator/merge.sbatch) with `--dependency=afterok:ARRAY_ID --kill-on-invalid-dep=yes`, prints its ID and exits without waiting. The merge uses one CPU, 4 GiB and 30 minutes. It reads the original array's `frag-N` directories and writes `results/hpc/PRESET/job-ARRAY_ID/final`. If merge submission fails, the array is already submitted; keep its printed ID rather than submitting the preset again.

**Optional live smoke test** (SLING only, from `simulator/`):

```bash
just build build-merge
bash ./simulate.sh test
```

After completion, use `sacct -X -j ARRAY_ID,MERGE_ID --format=JobID,State,ExitCode,Start,End` with the printed IDs. Check that the merge started after the one test task succeeded, both exited zero, and `results/hpc/test/job-ARRAY_ID/final/summary.yaml` reports 1,000 pairs. A rejection or unknown curve is valid output, not a task failure. Only a real scheduler can confirm cancellation of the dependent job after a failed array task.

## Post-processing

### Merge one experiment

Run the following from the `simulator/` directory. The merger is a separate
command in the existing Go module. Build it on the target architecture:

```bash
go build -o bin/merge ./cmd/merge
# Or build both executables without cgo:
just build build-merge
```

Pass **all four original settings**: `--topologies`, `--samples`, `--seed`
(including zero) and `--frags`. The last is the original array task count,
*not* the number of directories found or the number of groups at this level.
`--input` names one job directory. The merger opens exactly `frag-0` through
`frag-(N-1)`; even an empty fragment must be present. It never walks the tree.

The presets in [`simulate.sh`](simulator/simulate.sh) use 16,038 topologies and
seed 0 for these three **separate** experiments. Use the actual array job ID
in each path, as written by [`simulate.sbatch`](simulator/simulate.sbatch).

| Preset | `--samples` | `--frags` | Example final directory |
| --- | ---: | ---: | --- |
| with100 | 100 | 6 | `results/hpc/with100/job-101/final` |
| with200 | 200 | 6 | `results/hpc/with200/job-102/final` |
| with500 | 500 | 12 | `results/hpc/with500/job-103/final` |

### Local example (Bash)

This makes new test data, deliberately finishing the seven fragments in reverse
order. Use the same `opts` for every merge of this experiment.

```bash
mkdir -p results
demo=$(mktemp -d results/merge-demo.XXXXXXXX)
opts=(--topologies 6 --samples 11 --seed 42)
./bin/npmp-bio "${opts[@]}" --workers 1 --output "$demo/serial"
for i in 6 5 4 3 2 1 0; do
  ./bin/npmp-bio "${opts[@]}" --workers 2 --frags 7 --frag-id "$i" \
    --output "$demo/job/frag-$i"
done
opts+=(--frags 7 --input "$demo/job")

# Direct: one pass over the seven fragments.
./bin/merge "${opts[@]}" --output "$demo/direct"

# Full local hierarchy: 7 inputs -> 4 groups -> 2 groups -> final.
./bin/merge "${opts[@]}" --group-size 2 --output "$demo/tree"

for file in summary.yaml examples.yaml parameters.csv; do
  cmp "$demo/serial/$file" "$demo/direct/$file"
  cmp "$demo/serial/$file" "$demo/tree/$file"
done
```

`--group-size` is a maximum of at least two. Groups are consecutive **numeric**
IDs. A leftover singleton is merged and validated like any other group. Each
non-final group writes `OUTPUT.groups/level-L/group-I`; the root writes
`OUTPUT`. A single original input needs only the root operation.

For a direct merge with explicit directories, omit `--input` and put the paths
last, in any order. They may also be completed partials. For example:

```bash
./bin/merge --topologies 6 --samples 11 --seed 42 --frags 7 \
  --output "$demo/from-groups" "$demo/tree.groups/level-2/group-1" \
  "$demo/tree.groups/level-2/group-0"
```

### Run a group independently

```bash
group=(./bin/merge "${opts[@]}" --group-size 2 --output "$demo/scheduled")
"${group[@]}" --group 1:0   # only frag-0 and frag-1
for g in 1:3 1:2 1:1 2:1 2:0 3:0; do
  "${group[@]}" --group "$g"
done
```

Later levels open only their designated child directories and check the
original fragment ranges in each [merge manifest](OUTPUT_SHAPE.md#merges).
For example `2:1` reads `1:2` and `1:3`, not the original fragments.

The preset launcher already schedules a direct merge. For a separate manual
hierarchy, choose a different output directory so the two cannot compete for `final`.
