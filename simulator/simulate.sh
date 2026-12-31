#!/bin/bash
set -euo pipefail

preset="${1:-default}"

# Common settings
topologies=16038
seed=0
output_root="results/hpc/$preset"

case "$preset" in
    test)
        topologies=100
        samples=10
        fragments=1
        cpus=2
        memory=2G
        time=00:10:00
        ;;
    with100)
        samples=100
        fragments=6
        cpus=2
        memory=2G
        time=00:15:00
        ;;
    with200)
        samples=200
        fragments=6
        cpus=8
        memory=2G
        time=00:40:00
        ;;
    with500)
        samples=500
        fragments=12
        cpus=16
        memory=4G
        time=00:15:00
        ;;
    with1000)
        samples=1000
        fragments=12
        cpus=16
        memory=4G
        time=00:20:00
        ;;
    with2000)
        samples=2000
        fragments=24
        cpus=16
        memory=4G
        time=00:20:00
        ;;
    with5000)
        samples=5000
        fragments=40
        cpus=16
        memory=4G
        time=00:30:00
        ;;
    with10000)
        samples=10000
        fragments=60
        cpus=16
        memory=4G
        time=00:40:00
        ;;
    *)
        echo "Unknown preset: $preset" >&2
        exit 1
        ;;
esac

export topologies samples seed output_root

# sbatch --parsable returns either a job ID or job ID;cluster.
submit() {
    local job=$1 reply
    local pattern='^([1-9][0-9]*)(;[[:alnum:]_.-]+)?$'
    shift
    if ! reply=$(sbatch --parsable "$@"); then
        printf 'Failed to submit %s\n' "$job" >&2
        return 1
    fi
    if [[ ! $reply =~ $pattern ]]; then
        printf 'Invalid %s job ID from sbatch: %q\n' "$job" "$reply" >&2
        return 1
    fi
    printf '%s\n' "${BASH_REMATCH[1]}"
}

log_dir="logs/$preset"
mkdir -p "$log_dir"

array_id=$(submit 'simulation array' \
    --job-name="npmp-$preset" \
    --nodes=1 \
    --ntasks=1 \
    --array="0-$((fragments - 1))" \
    --cpus-per-task="$cpus" \
    --mem="$memory" \
    --time="$time" \
    --output="$log_dir/npmp-%A_%a.out" \
    simulate.sbatch)
printf 'Simulation array ID: %s\n' "$array_id"

job_dir="$output_root/job-$array_id"
merge_id=$(submit merge \
    --job-name="npmp-$preset-merge" \
    --dependency="afterok:$array_id" \
    --kill-on-invalid-dep=yes \
    --nodes=1 --ntasks=1 --cpus-per-task=1 \
    --mem=4G --time=00:10:00 \
    --output="$log_dir/npmp-merge-%j.out" \
    merge.sbatch "$job_dir" "$fragments")
printf 'Merge job ID: %s\n' "$merge_id"
