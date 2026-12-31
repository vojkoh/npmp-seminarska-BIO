#!/bin/bash
set -euo pipefail

# This is a separate job, not an array task. Use the original array's inputs.
job_dir=${1:?expected simulation job directory}
fragments=${2:?expected original fragment count}

export GOMAXPROCS="$SLURM_CPUS_PER_TASK"
exec ./bin/merge --input "$job_dir" --output "$job_dir/final" \
    --topologies "$topologies" --samples "$samples" --seed "$seed" \
    --frags "$fragments"
