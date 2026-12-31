#!/usr/bin/env bash
# Project-specific version of the supplied check-afterok.sh. No jobs are run.
set -euo pipefail

tmp=$(mktemp -d)
trap 'rm -rf -- "$tmp"' EXIT

# Each sbatch runs in a subshell. Record its arguments and the launcher's
# output so far in files shared by the two calls.
cat > "$tmp/sbatch" <<'STUB'
#!/usr/bin/env bash
set -eu
if [[ ! -e $calls/array ]]; then
    printf '%s\n' "$@" > "$calls/array"
    [[ $scenario != reject_array ]] || exit 1
    echo "$reply"
elif [[ ! -e $calls/merge ]]; then
    printf '%s\n' "$@" > "$calls/merge"
    cp "$calls/output" "$calls/before_merge"
    [[ $scenario != reject_merge ]] || exit 1
    if [[ $scenario == bad_merge_id ]]; then
        echo 'invalid'
    else
        echo '99999;local-cluster'
    fi
else
    touch "$calls/extra"
    exit 1
fi
STUB
chmod +x "$tmp/sbatch"

fail() {
    echo "FAIL: $scenario: $1" >&2
    cat "$calls"/* >&2
    exit 1
}

for scenario in plain suffix reject_array bad_id reject_merge bad_merge_id large; do
    calls="$tmp/$scenario"
    mkdir "$calls"
    preset=test
    fragments=1
    reply=41001
    case $scenario in
        suffix) reply='52002;local-cluster' ;;
        bad_id) reply='unparseable' ;;
        large) preset=with500; fragments=12 ;;
    esac
    status=0
    PATH="$tmp:$PATH" calls="$calls" reply="$reply" scenario="$scenario" \
        bash ./simulate.sh "$preset" > "$calls/output" 2>&1 || status=$?

    [[ -s $calls/array && ! -e $calls/extra ]] || fail 'unexpected submission count'
    mapfile -t array < "$calls/array"
    [[ " ${array[*]} " == *' --parsable '* && ${array[-1]} == simulate.sbatch ]] || fail 'array options'
    [[ " ${array[*]} " == *" --array=0-$((fragments - 1)) "* ]] || fail 'array range'
    if [[ $scenario == reject_array || $scenario == bad_id ]]; then
        [[ $status != 0 && ! -e $calls/merge ]] || fail 'must stop before merge'
        echo "PASS: $scenario stopped after one submission"
        continue
    fi

    id=${reply%%;*}
    [[ -s $calls/merge && $(<"$calls/before_merge") == *"$id"* ]] || fail 'array ID not printed before merge'
    mapfile -t merge < "$calls/merge"
    [[ " ${merge[*]} " == *" --dependency=afterok:$id "* ]] || fail 'whole-array dependency'
    [[ " ${merge[*]} " == *' --kill-on-invalid-dep=yes '* && ${merge[*]} != *--array* ]] || fail 'merge options'
    [[ ${merge[-3]} == merge.sbatch && ${merge[-2]} == "results/hpc/$preset/job-$id" ]] || fail 'merge input directory'
    [[ ${merge[-1]} == "$fragments" ]] || fail 'expected fragment count'
    [[ "${array[*]} ${merge[*]}" != *--wait* ]] || fail 'blocking submission'
    if [[ $scenario == reject_merge || $scenario == bad_merge_id ]]; then
        (( status != 0 )) || fail 'hidden merge submission failure'
    else
        [[ $status == 0 && $(<"$calls/output") == *'Merge job ID: 99999' ]] || fail 'merge ID'
    fi
    echo "PASS: $scenario afterok:$id, $preset/job-$id, fragments=$fragments"
done
