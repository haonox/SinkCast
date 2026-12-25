# Helpers for test-live.sh, using its private sink and running SinkCast process.
# Use monotonic uptime for observations. Caption timestamps use the audio clock.
now() { cut -d' ' -f1 /proc/uptime; }
cpu_ticks() { awk '{ print $14+$15 }' "/proc/$live/stat"; }
rss_kib() { awk '/^VmRSS:/ { print $2 }' "/proc/$live/status"; }

# Silence on the remote output represents the candidate answering locally.
pause() {
    local seconds=$1 start ticks rss left
    echo "Waiting ${seconds}s for the next question..."
    start=$(now)
    ticks=$(cpu_ticks)
    rss=$(rss_kib)
    for ((left=seconds; left>0; left-=5)); do
        sleep "$((left < 5 ? left : 5))"
        kill -0 "$live"
        if [[ $(wc -l <"$work/out") != "$seen" ]]; then
            echo 'Unexpected captions during silence' >&2
            return 1
        fi
    done
    awk -v end="$(now)" -v start="$start" -v hz="$hz" \
        -v before="$ticks" -v after="$(cpu_ticks)" -v rss="$rss" -v last="$(rss_kib)" \
        'BEGIN { printf "pause CPU %.2f%% of one core, RSS %.1f -> %.1f MiB\n",
                 100*(after-before)/hz/(end-start), rss/1024, last/1024 }'
}

new_caption() { [[ $(wc -l <"$work/out") -gt "$seen" ]]; }

# An utterance can span multiple endpoints. Join only its finalized lines.
# Check the whole phrase unless the caller specifies a shell pattern.
complete_turn() {
    text=$(tail -n "+$((seen+1))" "$work/out" |
        sed -E '/\(partial\)/d; s/^\[[0-9:]+\] //; s/[[:space:]，。？！、：；,.?!]//g' | tr -d '\n')
    [[ $text == $1 ]]
}

play_turn() {
    local clip=$1 expected=$2 pattern=${3:-$2} begin first end final player text
    begin=$(now)
    # Timestamp playback completion even if the first caption arrives later.
    (
        paplay --device=sinkcast_test --latency-msec=40 "testdata/interview/$clip.wav"
        now >"$work/playback-end"
    ) &
    player=$!
    wait_for new_caption
    first=$(now)
    wait "$player"
    end=$(<"$work/playback-end")
    wait_for complete_turn "$pattern"
    final=$(now)
    awk -v start="$begin" -v first="$first" -v end="$end" -v final="$final" -v text="$text" \
        'BEGIN { printf "first %.2fs, final %+.2fs  %s\n", first-start, final-end, text }'
    if [[ $text != "$expected" ]]; then
        echo "Recognition mismatch: expected $expected, got $text" >&2
        mismatches=$((mismatches+1))
    fi
    seen=$(wc -l <"$work/out")
}

interview() {
    local hz seen=0 mismatches=0
    hz=$(getconf CLK_TCK)
    local gaps=(4 4 4 4)
    if [[ $1 == long ]]; then gaps=(120 180 60 300); fi

    pause 4
    play_turn intro 你好请先简单介绍一下自己
    pause 4
    play_turn why 为什么
    pause "${gaps[0]}"
    play_turn question 我想问一下你是如何解决这个问题的
    pause "${gaps[1]}"
    play_turn why 为什么
    pause "${gaps[2]}"
    play_turn how 怎么实现的
    pause 4
    # Require the onset and a third character, report errors on the final particle.
    play_turn more 还有呢 '还有?'
    pause "${gaps[3]}"
    play_turn why 为什么
    pause 4
    play_turn end 好的今天的面试就到这里谢谢你
    pause 2
    # No new captions should appear during shutdown after the last endpoint.
    interview_lines=$seen
    echo "Exact matches: $((8-mismatches))/8"
}
