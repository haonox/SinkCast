package asr

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/haonox/SinkCast/internal/audio"
)

func TestModelDir(t *testing.T) {
	t.Setenv("SINKCAST_MODELS_DIR", "")
	if got := ModelDir(); got != filepath.Join("models", ModelName) {
		t.Fatal(got)
	}
	root := t.TempDir()
	t.Setenv("SINKCAST_MODELS_DIR", root)
	if got := ModelDir(); got != filepath.Join(root, ModelName) {
		t.Fatal(got)
	}
}

func TestBadConfig(t *testing.T) {
	for _, tc := range []struct {
		threads int
		want    string
	}{{0, "threads"}, {65, "threads"}, {1, "make model"}} {
		if _, err := New(t.TempDir(), tc.threads); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("expected %q, got %v", tc.want, err)
		}
	}
}

func TestStreamingModelSilence(t *testing.T) {
	dir := os.Getenv("SINKCAST_TEST_MODEL")
	if dir == "" {
		t.Skip("run make test-asr with the downloaded model")
	}
	r, err := New(dir, 1)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	var silence [audio.FrameSamples]float32
	endpoint := false
	// Feed five minutes of frames without waiting for the audio clock.
	for elapsed := time.Duration(0); elapsed < 5*time.Minute; elapsed += audio.FrameDuration {
		result := r.Accept(silence[:])
		if result.Text != "" {
			t.Fatalf("unexpected text during silence: %q", result.Text)
		}
		if endpoint && result.Final {
			t.Fatalf("decoder still producing endpoints after %s of silence", elapsed)
		}
		endpoint = endpoint || result.Final
	}
	if !endpoint || r.quiet != pauseSamples {
		t.Fatalf("expected paused stream, endpoint=%t quiet=%d", endpoint, r.quiet)
	}
	if got := r.Finish(); got != (Result{Final: true}) {
		t.Fatalf("unexpected result after silence: %+v", got)
	}
	r.Restart()
	if r.finalized || r.quiet != 0 {
		t.Fatal("restart kept stale pause state")
	}
	if got := r.Accept(silence[:]); got != (Result{}) {
		t.Fatalf("unexpected result after restart: %+v", got)
	}
}

func TestWeakSignalAtPauseBoundary(t *testing.T) {
	// A frame containing even one nonzero PCM sample must reach the model.
	const quietest = float32(-1.0 / 32768)
	for _, tc := range []struct {
		leading int
		restart bool
	}{{0, false}, {1, true}, {audio.FrameSamples - 1, true}} {
		var frame [audio.FrameSamples]float32
		frame[tc.leading] = quietest
		r := Recognizer{finalized: true, quiet: pauseSamples - 1}
		if restart := r.resumeAfterPause(frame[:]); restart != tc.restart {
			t.Errorf("%d leading zeros: restart=%t, want %t", tc.leading, restart, tc.restart)
		}
		if r.finalized || r.quiet != 0 {
			t.Fatal("weak signal did not end silence")
		}
	}
}

func TestResumeAfterPause(t *testing.T) {
	for _, tc := range []struct {
		zeros int
		want  bool
	}{{0, false}, {9599, false}, {9600, true}, {16000, true}} {
		r := Recognizer{finalized: true}
		if r.resumeAfterPause(make([]float32, tc.zeros)) {
			t.Fatal("restarted during silence")
		}
		if got := r.resumeAfterPause([]float32{0.25}); got != tc.want {
			t.Errorf("%d samples: restart=%t, want %t", tc.zeros, got, tc.want)
		}
		if r.finalized || r.quiet != 0 {
			t.Fatal("did not clear pause state")
		}
	}
}
