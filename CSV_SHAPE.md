# Simulation CSV convention

- Comma-separated, header row, CRLF line endings.
- IDs are zero-based. Join files on `sample_id`.

## parameters.csv

One row per shared parameter set.

| Columns | Meaning |
| --- | --- |
| `sample_id`, `seed` | Parameter set ID and random seed |
| `tau_A`, `tau_B`, `tau_C` | Node time constants |
| `K_XY` | Edge threshold, source X to target Y |
| `n_XY` | Edge Hill coefficient, source X to target Y |

Edge order for each parameter group: AA, AB, AC, BA, BB, BC, CA, CB, CC.

## runs.csv

One row per topology, parameter set, and logic. AND precedes OR.

| Columns | Meaning |
| --- | --- |
| `topology_id`, `sample_id` | Reachable topology ID and parameter set ID |
| `AA` … `CC` | Edges in the order above; -1 repression, 0 absent, 1 activation |
| `logic` | `AND` or `OR` |
| `status` | `ok`, `baseline_unsettled`, `baseline_low`, or `solver_failed` |
| `response_class` | Nearest reference label, or `unknown` |
| `dtw` | Scaled dynamic time warping distance; empty for a flat response |
| `C_0` … `C_100` | Node C response at integer times 0–100 |

For non-`ok` rows, class, distance, and response values are empty.

## Fragments

- Parameter files are identical; keep one copy.
- Combine run rows from all fragments; keep one header.
- Check all fragment exit codes before analysis.
