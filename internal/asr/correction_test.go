package asr_test

import (
	"errors"
	"os"
	"testing"
	"time"

	sherpa "github.com/k2-fsa/sherpa-onnx-go/v2/sherpa_onnx"

	"github.com/haonox/SinkCast/internal/asr"
	"github.com/haonox/SinkCast/internal/deepseek"
)

// Opt-in only. Send text from the fixed synthetic corpus, never the references.
func TestCorrectionAccuracy(t *testing.T) {
	dir := os.Getenv("SINKCAST_EVAL_AI")
	if dir == "" {
		t.Skip("run make eval-ai for a billable test")
	}
	t.Chdir("../..")
	client, err := deepseek.FromEnv()
	if err != nil {
		t.Fatal(err)
	}
	r, err := asr.New(dir, 1)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	var raw, corrected, technical, technicalAI score
	var elapsed []time.Duration
	var history []deepseek.Turn
	var fallback int
	for _, u := range corpus {
		wave := sherpa.ReadWave("testdata/" + u.clip + ".wav")
		if wave == nil {
			t.Fatal(u.clip)
		}
		text := stream(r, wave.Samples).text
		if text == "" {
			t.Fatal(u.clip)
		}
		start := time.Now()
		result, err := client.Correct(t.Context(), deepseek.Input{Text: text, History: history})
		if err != nil && !errors.Is(err, deepseek.ErrPossibleOmission) {
			t.Fatalf("%s: %v", u.clip, err)
		}
		elapsed = append(elapsed, time.Since(start))
		out := result.Text
		history = append(history, deepseek.Turn{Raw: text, Corrected: out})
		if err != nil {
			fallback++
			t.Logf("%s: preserving local transcription (%v)", u.clip, err)
			out = text
		}
		raw.add(u, text)
		corrected.add(u, out)
		if len(u.terms) > 0 {
			technical.add(u, text)
			technicalAI.add(u, out)
		}
		t.Logf("%s %s => %s", u.clip, text, out)
	}
	raw.report(t, "all/local")
	corrected.report(t, "all/AI")
	technical.report(t, "technical/local")
	technicalAI.report(t, "technical/AI")
	t.Logf("API p50/max=%s fallback=%d", timing(elapsed), fallback)
}
