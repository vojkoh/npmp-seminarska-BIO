#!/bin/bash
set -euo pipefail

# Settings are exported by simulate.sh; build once before submitting.

# One process per array task; goroutines use only its allocated CPUs.
export GOMAXPROCS="$SLURM_CPUS_PER_TASK"
output="$output_root/job-$SLURM_ARRAY_JOB_ID/frag-$SLURM_ARRAY_TASK_ID"
printf 'topologies=%s samples=%s seed=%s frag=%s/%s workers=%s output=%s\n' \
    "$topologies" "$samples" "$seed" "$SLURM_ARRAY_TASK_ID" \
    "$SLURM_ARRAY_TASK_COUNT" "$SLURM_CPUS_PER_TASK" "$output"

exec srun --ntasks=1 --cpus-per-task="$SLURM_CPUS_PER_TASK" --cpu-bind=cores \
    ./bin/npmp-bio --topologies "$topologies" --samples "$samples" \
    --seed "$seed" --workers "$SLURM_CPUS_PER_TASK" \
    --frag-id "$SLURM_ARRAY_TASK_ID" --frags "$SLURM_ARRAY_TASK_COUNT" \
    --output "$output"
