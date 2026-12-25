package asr_test

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"
	"unicode"

	sherpa "github.com/k2-fsa/sherpa-onnx-go-linux/v2"

	"github.com/haonox/SinkCast/internal/asr"
	"github.com/haonox/SinkCast/internal/audio"
)

type recognition struct {
	text         string
	first, final time.Duration
}

// Simulate one serial decoder fed by a real-time source. Charge each decode
// to the audio clock and carry any backlog into the next 20 ms frame.
func stream(r *asr.Recognizer, samples []float32) recognition {
	r.Restart()
	var result recognition
	var clock time.Duration
	length := time.Duration(len(samples)) * time.Second / audio.SampleRate
	for i := 0; i < len(samples)+3*audio.SampleRate; i += audio.FrameSamples {
		var frame [audio.FrameSamples]float32
		if i < len(samples) {
			copy(frame[:], samples[i:])
		}
		available := time.Duration(i+audio.FrameSamples) * time.Second / audio.SampleRate
		start := time.Now()
		update := r.Accept(frame[:])
		clock = max(clock, available) + time.Since(start)
		if update.Text == "" {
			continue
		}
		if result.first == 0 {
			result.first = clock
		}
		if update.Final {
			result.text += update.Text
			result.final = clock - length
		}
	}
	return result
}

func timing(values []time.Duration) string {
	if len(values) == 0 {
		return "n/a"
	}
	slices.Sort(values)
	return values[(len(values)-1)/2].Round(time.Millisecond).String() + "/" + values[len(values)-1].Round(time.Millisecond).String()
}

func usage(t *testing.T) (time.Duration, int64) {
	t.Helper()
	var u syscall.Rusage
	if err := syscall.Getrusage(syscall.RUSAGE_SELF, &u); err != nil {
		t.Fatal(err)
	}
	return time.Duration(u.Utime.Nano() + u.Stime.Nano()), u.Maxrss
}

func (s score) report(t *testing.T, group string) {
	t.Helper()
	if s.chars == 0 {
		return
	}
	t.Logf("%-16s CER=%.2f%% (%d/%d) terms=%d/%d exact=%d/%d", group,
		100*float64(s.errors)/float64(s.chars), s.errors, s.chars, s.hits, s.terms, s.exact, s.total)
}

// Only fixed test fixtures are decoded. The CLI only accepts live capture.
func TestInterviewAccuracy(t *testing.T) {
	dir := os.Getenv("SINKCAST_EVAL_MODEL")
	if dir == "" {
		t.Skip("run make eval-asr")
	}
	load := time.Now()
	r, err := asr.New(dir, 1)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(r.Close)
	t.Logf("X-ASR load=%s", time.Since(load).Round(time.Millisecond))
	var first, final []time.Duration
	var interview, chinese, mixed, technical, total score
	var duration time.Duration
	before, _ := usage(t)
	for _, u := range corpus {
		wave := sherpa.ReadWave(filepath.Join("..", "..", "testdata", u.clip+".wav"))
		if wave == nil || wave.SampleRate != audio.SampleRate {
			t.Fatalf("missing or invalid fixture %s", u.clip)
		}
		duration += time.Duration(len(wave.Samples)) * time.Second / audio.SampleRate
		result := stream(r, wave.Samples)
		if len(u.terms) == 0 {
			interview.add(u, result.text)
		} else {
			technical.add(u, result.text)
			if strings.IndexFunc(u.reference, func(r rune) bool { return unicode.Is(unicode.Latin, r) }) >= 0 {
				mixed.add(u, result.text)
			} else {
				chinese.add(u, result.text)
			}
		}
		total.add(u, result.text)
		preview := "n/a"
		if result.first != 0 {
			first = append(first, result.first)
			preview = result.first.Round(time.Millisecond).String()
		}
		if result.text != "" {
			final = append(final, result.final)
		}
		t.Logf("%-20s first=%s final=%v %s", u.clip, preview, result.final.Round(time.Millisecond), result.text)
	}
	after, peak := usage(t)
	interview.report(t, "interview")
	chinese.report(t, "technical-zh")
	mixed.report(t, "technical-mixed")
	technical.report(t, "technical-total")
	total.report(t, "all")
	t.Logf("X-ASR audio=%s CPU=%s peak=%.1fMiB first(p50/max)=%s final(p50/max)=%s nonempty=%d/%d", duration.Round(time.Millisecond), (after - before).Round(time.Millisecond), float64(peak)/1024, timing(first), timing(final), len(final), len(corpus))
	if len(final) != len(corpus) {
		t.Error("one or more turns had no final transcription")
	}
}
