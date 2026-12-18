# NPMP Bio — Go simulator

A standalone Go module for simulating and classifying AND vs additive OR
responses, with parallel workers and optional Slurm array fragmentation. Copy
this directory, including hidden files, to move it to another repository. The
module path stays `npmp-bio`; no parent checkout or workspace is required.

## Build, test, and run

From this directory, with Go 1.24 or newer on your PATH:

```sh
go build ./...
go test ./...
go run . --topologies 1 --samples 100 --seed 42 --workers 8 --output results/example
go build -o bin/npmp-bio .
```

Builds and tests need the dependencies pinned in [`go.mod`](go.mod) and
[`go.sum`](go.sum), including [go-ode v1.0.0](https://github.com/cuber-it/go-ode/tree/v1.0.0)
and Gonum, in the Go module cache or available for download. Python and cgo
are not required for normal builds or tests. If the directory is under an
unrelated Go workspace, set `GOWORK=off` before running the Go commands.

The local `just` recipes also disable workspace mode:

```sh
just build
just check
just test
just simulate 1 100 results/go-example 42 8
```

The check recipe tidies the module manifests and vets the Go code. The test
recipe runs normal and race tests. The race check needs a supported platform
and a C compiler; it also instruments the CLI binary built by the integration
tests. All test fixtures are checked in under [`tests/testdata/`](tests/testdata/).

The CLI and recipes require a new output directory for each run. Relative
recipe output paths now resolve inside this module; pass an absolute path
if you want to keep writing to a previous external results location.
See the [CSV format](analysis/README.md) for what each run writes.

The bundled [`bio/unfold.csv`](bio/unfold.csv) is embedded in the binary. It is
the unmodified [integrated reference table](https://raw.githubusercontent.com/RamanLab/UNFOLD-Framework/e20755525c95b72e89c9fafdea1898dce0973ed6/data/integrated_results_v0_v1_v2/csvs/overall_barycenters_v0_and_v1_and_v2.csv)
from Chakraborty, Rengaswamy & Raman, [UNFOLD v1.0](https://doi.org/10.5281/zenodo.15387089),
licensed under [CC BY 4.0](https://creativecommons.org/licenses/by/4.0/).

## Parallel execution

`--workers N` runs N independent topology–parameter set pairs concurrently, keeping
AND and OR together. The CLI defaults to Go's current CPU parallelism; use
`--workers 1` for serial execution. The recipes accept an explicit worker count
as their last argument (default 1). Results are written by one ordered writer,
so changing the worker count produces byte-identical CSVs. Queued work and
out-of-order results are bounded to at most twice the worker count, rather than
buffering the entire atlas.

`--frag-id I --frags N` assigns every Nth pair to fragment I (zero-based). Each
fragment must use **identical topology count, parameter set count, seed, and fragment count**, and a
**different output directory**. Each regenerates the same global topology
selection and shared parameter sets; it only simulates its assigned pairs.
Parameter set IDs (`sample_id`) and topology IDs retain their global meaning. More fragments than pairs
is allowed: empty fragments contain a header-only runs file.

## Slurm / HPC

Copy this module to a shared filesystem accessible from the Slurm compute nodes.
Build **on the HPC**, once, not concurrently inside each array task. From the
copied module directory, with Go (1.24+), Bash and just available:

```sh
just build
bash simulate.sh test
```

This submits the small preset. The other presets are `with100`, `with200`, and
`with500`; each writes under its own subdirectory of the module's results directory.

Without just, or to customize reservation, partition, account, time, or memory:

```sh
CGO_ENABLED=0 go build -o bin/npmp-bio .
sbatch --array=0-5 --cpus-per-task=8 --time=04:00:00 \
  simulate.sbatch 16038 100 42 results/hpc "$PWD/bin/npmp-bio"
```

The direct example submits six independent tasks, each with eight CPUs. No MPI,
network services, or Python are required by the array tasks; they use only the
built executable. The scheduler can place tasks on different nodes. Each task
launches one Go process, with worker count and CPU parallelism matching its Slurm
allocation. The number of topologies is **global**, not per task.

The script defaults to one hour and 4 GiB per task; adjust these to your cluster
and workload. No reservation is requested by default; specify one when
submitting directly if your cluster requires it. Use a contiguous zero-based
array (such as 0-5); sparse arrays are rejected to prevent missing pairs. Do not
rebuild/replace the binary while jobs are queued/running.
Logs are named `npmp-<array-job-id>_<task-id>.out` in the submission directory.

Outputs are separated automatically:

```text
results/hpc/job-12345/frag-0/{parameters.csv,runs.csv}
results/hpc/job-12345/frag-1/{parameters.csv,runs.csv}
...
```

All parameter files are identical: keep one copy, **do not concatenate them**.
For downstream analysis, read all runs files, keeping only one header if merging.
Their union equals a serial run; sort by numeric topology ID, numeric parameter set ID,
then AND before OR to recover serial row order. No rows are duplicated across
fragments. Partial results from killed/failed jobs are not complete: check all task
exit codes with Slurm accounting before analysis. Existing directories are never
overwritten; to retry one failed fragment, run the binary with the original
`--frag-id` and **original** `--frags` count into a fresh output directory.

## Numerical differences

- Seeded Go PCG streams replace NumPy/SciPy random streams. Seeds are reproducible
  within this implementation, but select different topologies and generate different
  Latin hypercube parameter sets than Python. Sampling ranges and stratification are unchanged.
- Go uses go-ode's adaptive Dormand–Prince RK45 solver with the same relative
  tolerance (1e-9) and absolute tolerance (1e-12) as Python's LSODA. RK45 uses
  dense output to sample integer times and does not switch to an implicit
  method for stiff systems. Stiff or borderline cases may still differ.
- CSV numbers use Go's shortest round-trippable formatting, not Python's exact
  textual representation. Empty distances and rejected traces are preserved.

Tests cover the original Python test cases and compare 64 fixed simulations
against Python/LSODA traces, rejection statuses, labels, and distances. The fixture
[`python_parity.json`](tests/testdata/python_parity.json) uses eight reachable graphs
selected with NumPy default_rng(42), four parameter sets sampled with SciPy's
Latin hypercube using seed 7, and both rules (graph first, then parameter set,
then rule). Fixtures store the actual
parameters so the comparison does not depend on matching random generators.
[`legacy_solver.jsonl`](tests/testdata/legacy_solver.jsonl) records the custom
Go solver's results before the replacement (commit 6ab7b27), in the same
case order. A separate regression test compares rejection statuses, all 101
points of each accepted trace, classification labels, and distances against
that snapshot.
These are historical reference results; running the tests does not regenerate
the fixtures or require Python, NumPy, or SciPy.
