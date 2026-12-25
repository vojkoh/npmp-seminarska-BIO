# Simulator output format

Each run or Slurm fragment writes three files. No per-simulation CSV is written.

## parameters.csv

One row per shared parameter set, with a header and CRLF line endings:

- `sample_id` (zero-based), `seed`, and node time constants `tau_A`, `tau_B`, `tau_C`.
- Edge thresholds `K_XY` and Hill coefficients `n_XY` (X → Y). Each group uses
  edge order AA, AB, AC, BA, BB, BC, CA, CB, CC.

## summary.yaml

- `total_pairs`: all processed pairs, including rejections.
- `rules.AND` and `rules.OR`: each has `attempted`, `statuses`, `classes`, and
  `unknown_counts`. Status keys are `ok`, `baseline_low`, `baseline_unsettled`,
  and `solver_failed`. Classes (`FID01`–`FID20` and `unknown`) sum to `ok`.
  `unknown_counts.flat` (skipped DTW) and `unknown_counts.dtw` (no close match)
  sum to `classes.unknown`.
- `paired_outcomes`: `both_succeeded`, `only_and_succeeded`, `only_or_succeeded`,
  and `neither_succeeded`. They sum to `total_pairs` globally and to the pair
  count per topology.
- `transition_matrix`: sparse `counts` keyed by AND class (`row_rule`), then
  OR class (`column_rule`). Counts sum to `both_succeeded`.
- `per_topology`: keyed by zero-based reachable-topology ID, not selection
  order. Each entry has `AND`, `OR`, `paired_outcomes`, and
  `both_successful_classes` (AND and OR class maps, each summing to
  `both_succeeded`). Fully rejected topologies are included.

Unknowns count as successes. Status, paired outcome, and unknown reason keys
are always present. Class and transition maps omit zero counts and empty rows.

## examples.yaml

- `time`: `start: 0`, `step: 1`, `points: 101`.
- `examples`: pairs with `topology_id`, `sample_id`, `AND`, and `OR`. Look up
  the shared parameters by `sample_id` in `parameters.csv`.
- Success: `status: ok`, `class`, and all 101 raw C concentrations in `trace`.
  Unknowns add `unknown_reason: flat` or `dtw`. The scaled `dtw` distance is
  included only when measured.
- Rejection: `status` and, when available, `baseline` with final `A`, `B`, `C`,
  and `max_abs_derivative`. No trace or class.
- At most 625 pairs: one per ordered AND → OR combination of the 20 FIDs,
  `unknown_flat`, `unknown_dtw`, and the three rejection statuses. The lowest
  topology ID wins, then the lowest sample ID. Output uses that same ID order.

## Fragments

Parameter files are identical across fragments. Counts and examples written
by the simulator are local to each fragment. Empty fragments have zero counts,
`per_topology: {}`, and `examples: []`.

## Merges

The [separate merger](README.md#merge-one-experiment) writes the same three
files and one additional `merge.yaml` in each partial and final directory:

```yaml
version: 1
experiment:
  topologies: 6
  samples: 11
  seed: 42
  frags: 7
coverage:
  first: 4
  end: 7
parameters_sha256: 3c32f5c46d059337aa1a93bc43fe6d3f5a8b1a9894b44a46e228e49ea2508d29
```

Coverage is the half-open interval of **original** task IDs `[first, end)`;
this partial covers 4, 5 and 6. A complete result covers `[0, frags)`. The
digest covers the exact bytes of the shared parameter file. A partial carries
a hard link, so its inputs need not be reopened by a later level.

Pair ordinal `k` belongs to fragment `k % frags`. Its topology is at position
`k / samples` (integer division) in the seeded, sorted topology selection and
its sample ID is `k % samples`. Merging adds every count, including repeated
topology IDs. Absent sparse entries contribute zero. There are no percentages
or sets to combine. The minimum pair ID per ordered category is independent of
grouping, so retaining only the winning whole pairs at each level suffices.
