# Simulator output format

Each completed run or Slurm fragment writes `parameters.csv` and `summary.yaml`.
Raw curves and per-simulation rows are not written.

## parameters.csv

This file contains the settings (parameters) used for running the simulations.

One comma-separated row per shared parameter set, with a header row and CRLF
line endings. Sample IDs are zero-based. The columns are as follows: 

- `sample_id` - parameter set ID
- `seed` - seed for randomness
- `tau_A`, `tau_B`, `tau_C` - node time constants
- `K_XY` - edge threshold, source X to target Y
- `n_XY` - edge Hill coefficient, source X to target Y

Edge order for each parameter group: AA, AB, AC, BA, BB, BC, CA, CB, CC.

## summary.yaml

The `sumarry.yaml` file contains simulation results. It consists of the following fields:

- `total_pairs` - Number of topology–sample pairs processed, including pairs with rejected runs
- `rules` - Global counts for `AND` and `OR`
- `paired_outcomes` - `both_succeeded`, `only_and_succeeded`, `only_or_succeeded`, and `neither_succeeded`
- `transition_matrix` - Sparse `counts` for pairs where both rules succeeded. Outer keys are AND class labels (`row_rule`); inner keys are OR class labels (`column_rule`). Zero counts and empty rows are omitted.
- `per_topology` - Map keyed by integer, zero-based reachable-topology ID (not the topology's position in the selected subset). Each value has `AND` and `OR` counts with the same fields as the global counts.

Each rule has `attempted`, named `statuses` (`ok`, `baseline_low`,
`baseline_unsettled`, `solver_failed`), and a sparse `classes` map keyed by
`FID01` through `FID20` or `unknown`. A missing class means zero occurrences,
and a rule with no successful runs has `classes: {}`. Only successful runs
contribute to `classes`, so its sum equals `ok`. `unknown` is a successful
classification, not a rejection. All four statuses are always present, even
when they are zero.

The paired outcomes always appear and sum to `total_pairs`. The matrix counts
sum to `both_succeeded`; if no pair succeeded under both rules, `counts` is
`{}`. A fully rejected topology still appears, with `classes: {}` for both rules.

For example, one rule's counts might look like this:

```yaml
attempted: 4
statuses:
  ok: 4
  baseline_low: 0
  baseline_unsettled: 0
  solver_failed: 0
classes:
  FID02: 1
  unknown: 3
```

## Fragments

- Parameter files are identical; keep one copy.
- Counts describe only the pairs assigned to that fragment. An empty fragment
  has zero counts and `per_topology: {}`.
- A topology may occur in multiple fragments. A fragment's observed classes
  are not the full repertoire; this simulator does not merge fragments.
- Check all fragment exit codes before analysis.
