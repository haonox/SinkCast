// Package asr provides a streaming Chinese recognizer backed by sherpa-onnx.
package asr

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	sherpa "github.com/k2-fsa/sherpa-onnx-go/v2/sherpa_onnx"

	"github.com/haonox/SinkCast/internal/audio"
)

const ModelName = "sherpa-onnx-x-asr-160ms-streaming-zipformer-transducer-zh-en-punct-int8-2026-06-05"

// ModelDir resolves the single supported X-ASR package.
func ModelDir() string {
	root := os.Getenv("SINKCAST_MODELS_DIR")
	if root == "" {
		root = "models"
	}
	return filepath.Join(root, ModelName)
}

const pauseSamples = audio.SampleRate * 6 / 10

type Result struct {
	Text  string
	Final bool
}

// Recognizer owns a single stream. Call Close after use, including on errors.
type Recognizer struct {
	model     *sherpa.OnlineRecognizer
	stream    *sherpa.OnlineStream
	last      string
	quiet     int
	finalized bool
}

// New creates a streaming recognizer for the monitor's normalized audio frames.
func New(dir string, threads int) (*Recognizer, error) {
	if threads < 1 || threads > 64 {
		return nil, errors.New("threads must be between 1 and 64")
	}
	cfg := sherpa.OnlineRecognizerConfig{
		FeatConfig: sherpa.FeatureConfig{SampleRate: audio.SampleRate, FeatureDim: 80},
		ModelConfig: sherpa.OnlineModelConfig{
			Provider:   "cpu",
			NumThreads: threads,
			ModelType:  "zipformer2",
			Transducer: sherpa.OnlineTransducerModelConfig{
				Encoder: filepath.Join(dir, "encoder.int8.onnx"),
				Decoder: filepath.Join(dir, "decoder.onnx"),
				Joiner:  filepath.Join(dir, "joiner.int8.onnx"),
			},
			Tokens: filepath.Join(dir, "tokens.txt"),
		},
		DecodingMethod:          "greedy_search",
		EnableEndpoint:          1,
		Rule1MinTrailingSilence: 2.4,
		Rule2MinTrailingSilence: 0.6,
		Rule3MinUtteranceLength: 20,
	}
	t := cfg.ModelConfig.Transducer
	for _, path := range []string{t.Encoder, t.Decoder, t.Joiner, cfg.ModelConfig.Tokens} {
		stat, err := os.Stat(path)
		if err != nil {
			return nil, fmt.Errorf("check X-ASR model (extract the complete Windows ZIP or run 'make model' on Ubuntu): %w", err)
		}
		if !stat.Mode().IsRegular() || stat.Size() == 0 {
			return nil, fmt.Errorf("invalid model file: %s", path)
		}
	}
	model := sherpa.NewOnlineRecognizer(&cfg)
	if model == nil {
		return nil, fmt.Errorf("cannot load X-ASR model from %s", dir)
	}
	r := &Recognizer{model: model}
	r.startStream()
	return r, nil
}

func (r *Recognizer) startStream() {
	r.stream = sherpa.NewOnlineStream(r.model)
	// Supply initial acoustic context, as in sherpa's streaming example.
	r.stream.AcceptWaveform(audio.SampleRate, make([]float32, audio.SampleRate*3/10))
}

// Restart begins a new, independent segment after a break in the audio.
// The model stays loaded. Finish the old segment first to retain its text.
func (r *Recognizer) Restart() {
	sherpa.DeleteOnlineStream(r.stream)
	r.last = ""
	r.quiet = 0
	r.finalized = false
	r.startStream()
}

func (r *Recognizer) Close() {
	if r.stream != nil {
		sherpa.DeleteOnlineStream(r.stream)
		sherpa.DeleteOnlineRecognizer(r.model)
		r.stream, r.model = nil, nil
	}
}

// Accept processes a short block and returns only changed text or a final result.
func (r *Recognizer) Accept(samples []float32) Result {
	if len(samples) == 0 {
		return Result{}
	}
	if r.finalized {
		if r.resumeAfterPause(samples) {
			r.Restart()
		} else if r.quiet == pauseSamples {
			// This stream will be replaced on the first nonzero sample.
			// Keep capture running but skip inference on digital silence.
			return Result{}
		}
	}
	r.stream.AcceptWaveform(audio.SampleRate, samples)
	if !r.model.IsReady(r.stream) {
		return Result{}
	}
	for r.model.IsReady(r.stream) {
		r.model.Decode(r.stream)
	}
	text := strings.TrimSpace(r.model.GetResult(r.stream).Text)
	if r.model.IsEndpoint(r.stream) {
		r.model.Reset(r.stream)
		r.last = ""
		r.finalized = true
		return Result{Text: text, Final: true}
	}
	if text == r.last {
		return Result{}
	}
	r.last = text
	return Result{Text: text}
}

// After an endpoint, a long digital pause can cause the previous encoder
// context to suppress the next sentence. Only restart on the first nonzero
// sample after 600 ms of zeros. Keep the context for continuous speech.
func (r *Recognizer) resumeAfterPause(samples []float32) bool {
	for _, sample := range samples {
		if sample != 0 {
			restart := r.quiet == pauseSamples
			r.quiet = 0
			r.finalized = false
			return restart
		}
		if r.quiet < pauseSamples {
			r.quiet++
		}
	}
	return false
}

// Finish flushes the last words when capture stops or audio is skipped.
// Call it once per stream, before Close or Restart.
func (r *Recognizer) Finish() Result {
	r.stream.AcceptWaveform(audio.SampleRate, make([]float32, audio.SampleRate*12/10))
	r.stream.InputFinished()
	for r.model.IsReady(r.stream) {
		r.model.Decode(r.stream)
	}
	return Result{Text: strings.TrimSpace(r.model.GetResult(r.stream).Text), Final: true}
}
