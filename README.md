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

Keep the input, **final** output path, original settings and group size fixed.
`--group LEVEL:INDEX` runs just one group. Levels start at 1; group indices start
at 0. For the demo above, these commands build a separate hierarchy:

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

**SLURM example only** (run on SLING from `simulator/`, substituting the actual
with500 simulation array job ID and any required site resource options). This
uses `afterok` on the simulation array, then on the three-group merge array.
The escaped task ID expands in the scheduled job, not on the submission host.

```bash
array=103
job="results/hpc/with500/job-$array"
cmd="./bin/merge --input $job --output $job/final --topologies 16038 --samples 500 --seed 0 --frags 12 --group-size 4"
children=$(sbatch --parsable --array=0-2 --dependency="afterok:$array" \
  --wrap="$cmd --group 1:\${SLURM_ARRAY_TASK_ID}")
sbatch --dependency="afterok:${children%%;*}" --wrap="$cmd --group 2:0"
```

### Publication, recovery and limits

- Each operation checks one input at a time, keeping accumulated counts, at
  most 625 winning pairs and coverage information. The merger checks the CSV
  header, rows, seed and table digest. **Use one filesystem for fragments and
  intermediate groups**: their tables are hard links. Treat them as read-only.
  The final table is an independent, streamed copy, not a concatenation.
- A group writes to a temporary sibling and renames it only on success. Missing,
  overlapping, malformed or incompatible inputs fail with a nonzero exit. No
  existing result is overwritten or silently reused. Rerun a failed group with
  the same `--group` after repairing its inputs, then run the remaining groups.
  For a fresh full run, choose a new output name.
- **Replacing a fragment:** move the old directory aside, never edit a linked
  table in place. Regenerate the fragment with its original settings. Move
  aside its published group, every ancestor and the final directory, then run
  those groups bottom-up. For fragment 5 in the binary demo, rebuild `1:2`,
  `2:1`, then `3:0`. Unaffected siblings can stay. For a direct merge rebuild
  the entire result. There is no automatic invalidation or retry.
- Original Issue 2 output does not record job identity, topology count or
  fragment settings. The merger verifies the seeded topology selection,
  per-topology assignment, example IDs, time grid and count relationships.
  It cannot distinguish jobs with identical observable data or reconstruct
  discarded candidates. Use one job and simulator version per experiment.

Run `just test` for Go vet, tests and race checks, including the decoded
seven-fragment comparison, isolated groups and failure cases.
