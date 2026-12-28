package pipeline

import (
	"math"
	"os"
	"strings"
	"testing"
	"time"

	sherpa "github.com/k2-fsa/sherpa-onnx-go/v2/sherpa_onnx"

	"github.com/haonox/SinkCast/internal/asr"
	"github.com/haonox/SinkCast/internal/audio"
)

// Use the same 20 ms framing and audio clock as live capture without sleeping
// or overflowing the real-time backlog while simulating a two-minute reply.
func TestInterviewSegmentation(t *testing.T) {
	dir := os.Getenv("SINKCAST_TEST_MODEL")
	if dir == "" {
		t.Skip("run make test-turns")
	}
	model, err := asr.New(dir, 1)
	if err != nil {
		t.Fatal(err)
	}
	defer model.Close()
	read := func(name string) []float32 {
		wave := sherpa.ReadWave("../../testdata/" + name + ".wav")
		if wave == nil || wave.SampleRate != audio.SampleRate {
			t.Fatal(name)
		}
		return wave.Samples
	}
	silent := func(ms int) []float32 { return make([]float32, ms*audio.SampleRate/1000) }
	run := func(parts ...[]float32) []string {
		model.Restart()
		var samples []float32
		for _, part := range parts {
			samples = append(samples, part...)
		}
		samples = append(samples, silent(4000)...)
		frames := make(chan packet, bufferFrames)
		go func() {
			defer close(frames)
			for i := 0; i+audio.FrameSamples <= len(samples); i += audio.FrameSamples {
				var p packet
				p.at = time.Duration(i/audio.FrameSamples+1) * audio.FrameDuration
				for j := range p.frame {
					p.frame[j] = int16(math.Round(float64(samples[i+j]) * 32768))
				}
				frames <- p
			}
		}()
		var lines []string
		err := decode(frames, model, func(e Event) error {
			if e.Result.Final && e.Result.Text != "" {
				t.Logf("%s %s", e.At, e.Result.Text)
				lines = append(lines, normalize(e.Result.Text))
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
		return lines
	}
	load := read("technical/load")
	ask := read("interview/question")
	const midLoad = 2 * audio.SampleRate
	const midAsk = 16 * audio.SampleRate / 10
	lines := run(load[:midLoad], silent(1300), load[midLoad:], silent(5000),
		ask[:midAsk], silent(1700), ask[midAsk:], silent(120000), read("interview/why"))
	if strings.Join(lines, "|") != "如果数据库的负载并不高你会如何排查性能问题|我想问一下你是如何解决这个问题的|为什么" {
		t.Errorf("incorrect pause handling: %v", lines)
	}
	lines = run(load, ask, read("technical/order"), read("technical/cache"), read("technical/go"), read("technical/docker"), ask)
	if len(lines) != 1 || !strings.Contains(lines[0], "已经关闭了") || !strings.HasSuffix(lines[0], "解决这个问题的") {
		t.Errorf("20s boundary: %v", lines)
	}
}
