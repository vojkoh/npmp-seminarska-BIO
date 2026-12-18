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
        memory=4G
        time=00:40:00
        ;;
    with500)
        samples=500
        fragments=12
        cpus=16
        memory=8G
        time=01:30:00
        ;;
    *)
        echo "Unknown preset: $preset" >&2
        exit 1
        ;;
esac

export topologies samples seed output_root

sbatch \
    --job-name="npmp-$preset" \
    --nodes=1 \
    --ntasks=1 \
    --array="0-$((fragments - 1))" \
    --cpus-per-task="$cpus" \
    --mem="$memory" \
    --time="$time" \
    --output=npmp-%A_%a.out \
    simulate.sbatch
