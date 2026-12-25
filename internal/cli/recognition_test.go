package cli

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/spf13/cobra"

	"github.com/haonox/SinkCast/internal/asr"
	"github.com/haonox/SinkCast/internal/output"
	"github.com/haonox/SinkCast/internal/pipeline"
)

func TestCaptionOutputDuringCapture(t *testing.T) {
	var console, status bytes.Buffer
	cmd := &cobra.Command{}
	cmd.SetErr(&status)
	opts := recognitionOptions{path: filepath.Join(t.TempDir(), "会议.txt"), verbose: true}
	term := output.NewTerminal(&console, &status, true)
	err := opts.writeCaptions(t.Context(), cmd, term, captionAI{}, func(_ context.Context, emit func(pipeline.Event) error) error {
		for _, text := range []string{"第一句", "末句"} {
			if err := emit(pipeline.Event{Result: asr.Result{Text: "临时"}}); err != nil {
				return err
			}
			if err := emit(pipeline.Event{Result: asr.Result{Text: text, Final: true}}); err != nil {
				return err
			}
			data, err := os.ReadFile(opts.path)
			if err != nil || !bytes.HasSuffix(data, []byte(text+"\n")) {
				t.Fatalf("pending writes: %q, %v", data, err)
			}
		}
		return context.Canceled
	})
	if !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if data, err := os.ReadFile(opts.path); err != nil || string(data) != "第一句\n末句\n" {
		t.Fatalf("file: %q, %v", data, err)
	}
	if strings.Contains(console.String(), "[") || !strings.Contains(console.String(), "(partial)") ||
		!strings.Contains(status.String(), "lines=2") || strings.Contains(status.String(), "末句") {
		t.Fatalf("console=%q status=%q", console.String(), status.String())
	}
}

func TestQuietKeepsWarnings(t *testing.T) {
	var status bytes.Buffer
	cmd := &cobra.Command{}
	cmd.SetErr(&status)
	opts := recognitionOptions{quiet: true}
	opts.info(cmd, "hidden")
	term := output.NewTerminal(io.Discard, &status, false)
	err := opts.writeCaptions(t.Context(), cmd, term, captionAI{}, func(_ context.Context, emit func(pipeline.Event) error) error {
		return emit(pipeline.Event{Skipped: time.Second})
	})
	if err != nil || !strings.Contains(status.String(), "skipped") || strings.Contains(status.String(), "hidden") {
		t.Fatalf("%q, %v", status.String(), err)
	}
}

func TestRecognitionFlags(t *testing.T) {
	for _, tc := range []struct {
		args              []string
		ai, answer, phone bool
	}{
		{nil, false, false, false},
		{[]string{"--ai"}, true, false, false},
		{[]string{"--answer"}, true, true, false},
		{[]string{"--phone"}, true, true, true},
		{[]string{"--phone", "--phone-addr", "127.0.0.1:0"}, true, true, true},
	} {
		cmd := &cobra.Command{Use: "test", Run: func(*cobra.Command, []string) {}}
		var opts recognitionOptions
		opts.flags(cmd)
		cmd.SetArgs(append([]string{"-o", "notes.txt", "--timestamps=false", "--verbose"}, tc.args...))
		if err := cmd.Execute(); err != nil {
			t.Fatal(err)
		}
		if opts.ai != tc.ai || opts.answer != tc.answer || opts.phoneMode != tc.phone || !opts.verbose || opts.path != "notes.txt" || opts.timestamps {
			t.Fatalf("%+v", opts)
		}
	}
	for _, args := range [][]string{
		{"start", "--phone", "--answer=false"},
		{"start", "--phone", "--ai=false"},
		{"start", "--phone-addr", "127.0.0.1:0"},
		{"start", "--phone", "--phone-addr="},
		{"start", "--answer", "--ai=false"}, {"start", "--output="}, {"start", "--model="}, {"start", "-q", "--verbose"}, {"start", "-o", "dir/"},
	} {
		if out, err := execute(args...); err == nil || out != "" {
			t.Errorf("%q: %q, %v", args, out, err)
		}
	}
}
