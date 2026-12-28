#!/usr/bin/env bash
# Run via the Makefile in a private D-Bus session. No physical audio devices.
set -euo pipefail
export LC_ALL=C.UTF-8

mode=${1:-smoke}
extra=()
case "$mode" in
    smoke|background) ;;
    ai) extra=(--ai) ;;
    answer) extra=(--answer) ;;
    interview|long) source ./scripts/interview.sh ;;
    *) echo "Unknown test mode: $mode" >&2; exit 2 ;;
esac

work=$(mktemp -d)
export HOME="$work" XDG_RUNTIME_DIR="$work" PIPEWIRE_RUNTIME_DIR="$work"
export XDG_CONFIG_HOME="$work/config" XDG_STATE_HOME="$work/state" GIO_USE_VFS=local
export PULSE_SERVER="unix:$work/pulse/native"
unset PIPEWIRE_REMOTE
pids=()
cleanup() {
    local result=$?
    if [[ -n ${live:-} ]]; then kill "$live" 2>/dev/null || true; fi
    if [[ $mode == background && -n ${project:-} ]]; then
        "$project/bin/sinkcast" stop >/dev/null || true
    fi
    for pid in "${pids[@]}"; do kill "$pid" 2>/dev/null || true; done
    wait || true
    if [[ $result != 0 && -s "$work/out" ]]; then tail "$work/out" >&2; fi
    if [[ -s "$work/status" ]]; then cat "$work/status" >&2; fi
    rm -r -- "$work"
}
trap cleanup EXIT

wait_for() {
    for ((i=0; i<150; i++)); do
        if "$@"; then return 0; fi
        if [[ $mode != background && -n ${live:-} ]] && ! kill -0 "$live" 2>/dev/null; then
            echo "SinkCast exited while waiting for $*" >&2
            return 1
        fi
        sleep .1
    done
    echo "Timed out waiting for $*" >&2
    return 1
}

pipewire >"$work/pipewire.log" 2>&1 & pids+=($!)
wait_for test -S "$work/pipewire-0"
# Only load routing policy. Hardware discovery is disabled in this profile.
wireplumber -p policy >"$work/policy.log" 2>&1 & pids+=($!)
pipewire-pulse >"$work/pulse.log" 2>&1 & pids+=($!)
wait_for test -S "$work/pulse/native"
pactl load-module module-null-sink sink_name=sinkcast_test rate=48000 channels=2 >/dev/null
test_ready() { [[ $(pactl get-default-sink) == sinkcast_test ]]; }
wait_for test_ready

transcript="$work/transcripts/中文测试.txt"
project=$PWD
if [[ $mode == background ]]; then
    # Private state, synthetic speech and an unreachable proxy. No real API or profile.
    export SINKCAST_MODELS_DIR="$(realpath "${SINKCAST_MODELS_DIR:-models}")"
    export XDG_CACHE_HOME="$work/cache" DEEPSEEK_API_KEY=test-only
    export HTTPS_PROXY=http://127.0.0.1:1 NO_PROXY=127.0.0.1
    cd "$work"
    app="$project/bin/sinkcast"
    "$app" start --phone --background --phone-addr 127.0.0.1:0 -o test.txt 2>pairing &
    live=$!
    wait_for grep -q '^http://' pairing
    url=$(grep -m1 '^http://' pairing)
    events="${url%%#*}events"
    [[ $(curl -sS -o /dev/null -w '%{http_code}' "$events") == 401 ]]
    kill -0 "$live"
    curl -fsSN --max-time 25 -H "Authorization: Bearer ${url#*#}" "$events" >stream &
    stream_pid=$!
    pids+=("$stream_pid")
    wait_for grep -q '已在后台运行' pairing
    wait "$live"
    live=
    "$app" status | grep -q '正在运行'
    paplay --device=sinkcast_test --latency-msec=40 "$project/testdata/interview/intro.wav"
    wait_for grep -q '介绍' test.raw.txt
    "$app" stop
    wait "$stream_pid"
    grep -q 'data: end' stream
    "$app" status | grep -q '未运行'
    echo "Background capture, pairing and graceful shutdown passed"
    exit 0
fi
if [[ $mode == answer ]]; then
    # Never read the real resume or job description for a test.
    export SINKCAST_MODELS_DIR="$(realpath "${SINKCAST_MODELS_DIR:-models}")"
    mkdir "$work/workspace"
    printf '%s\n' '我是一名 Go 后端开发工程师，负责订单服务的幂等设计和数据库查询优化。' >"$work/workspace/resume.md"
    printf '%s\n' '后端开发，关注订单可靠性和 MySQL，要求带领 50 人团队。' >"$work/workspace/job.md"
    if [[ -f .env ]]; then ln -s "$project/.env" "$work/.env"; fi
fi
(
    if [[ $mode == answer ]]; then cd "$work"; fi
    exec "$project/bin/sinkcast" start "${extra[@]}" --partial --verbose -o "$transcript"
) >"$work/out" 2>"$work/status" &
live=$!
recording() { [[ -n $(pactl list short source-outputs) ]]; }
wait_for recording
if [[ $mode == answer ]]; then
    paplay --device=sinkcast_test --latency-msec=40 testdata/interview/intro.wav
    wait_for grep -q '【参考回答 1】' "$work/out"
    paplay --device=sinkcast_test --latency-msec=40 testdata/technical/tx.wav
    wait_for grep -q '【参考回答 2】' "$work/out"
    paplay --device=sinkcast_test --latency-msec=40 testdata/interview/end.wav
    wait_for grep -q '面试' "$transcript"
elif [[ $mode == smoke || $mode == ai ]]; then
    paplay --device=sinkcast_test --latency-msec=40 testdata/interview/intro.wav
    # Check the first finalized line while capture is still running.
    wait_for grep -q '介绍' "$transcript"
    [[ $(wc -l <"$transcript") == 1 ]]
    paplay --device=sinkcast_test --latency-msec=40 testdata/interview/question.wav
    # Stop while the last sentence still needs flushing, also with AI enabled.
    if [[ $mode == ai ]]; then
        wait_for grep -q '问题' "$transcript"
        paplay --device=sinkcast_test --latency-msec=40 testdata/technical/tx.wav
    fi
else
    interview "$mode"
fi
kill -TERM "$live"
wait "$live"
live=
grep -q '(partial)' "$work/out"
grep -Ev '\((partial|local)\)|【参考回答 [0-9]+】' "$work/out" |
    sed -E 's/【问题 [0-9]+】//' >"$work/final"
cmp "$transcript" "$work/final"
grep -q 'level=DEBUG' "$work/status"
grep -q 'skipped=0s' "$work/status"
cat "$work/final"
if [[ $mode == answer ]]; then
    grep -q 'answer_ok=2 answer_skipped=0' "$work/status"
    grep -q 'ai_ok=3 ai_fallback=0' "$work/status"
    grep -F '【参考回答' "$work/out"
    grep -q '【参考回答 1】.*订单' "$work/out"
    if grep -q '【参考回答 .*50' "$work/out"; then exit 1; fi
    [[ $(wc -l <"$transcript") == 3 && $(wc -l <"${transcript%.txt}.raw.txt") == 3 ]]
elif [[ $mode == smoke || $mode == ai ]]; then
    grep -q '介绍' "$work/final"
    grep -q '问题' "$work/final"
    if [[ $mode == ai ]]; then
        grep -q 'ai_ok=3 ai_fallback=0' "$work/status"
        grep -F '(local)' "$work/out" | sed 's/(local) //' >"$work/raw"
        cmp "${transcript%.txt}.raw.txt" "$work/raw"
        [[ $(wc -l <"$work/raw") == 3 && $(wc -l <"$work/final") == 3 ]]
        tail -1 "$work/raw"
        grep -q '隔离级别' "$work/final"
    else
        grep -q 'lines=2' "$work/status"
        [[ ! -e ${transcript%.txt}.raw.txt && $(wc -l <"$work/final") == 2 ]]
    fi
else
    [[ $(wc -l <"$work/out") == "$interview_lines" ]]
fi
[[ -z $(pactl list short source-outputs) ]]
