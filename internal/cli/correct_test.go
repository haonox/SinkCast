package cli

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/spf13/cobra"

	"github.com/haonox/SinkCast/internal/asr"
	"github.com/haonox/SinkCast/internal/deepseek"
	"github.com/haonox/SinkCast/internal/output"
	"github.com/haonox/SinkCast/internal/pipeline"
)

func sentence(text string) pipeline.Event {
	return pipeline.Event{Result: asr.Result{Text: text, Final: true}}
}

func TestAsyncCorrections(t *testing.T) {
	var console, status bytes.Buffer
	cmd := &cobra.Command{}
	cmd.SetErr(&status)
	dir := t.TempDir()
	opts := recognitionOptions{path: filepath.Join(dir, "问题.txt"), verbose: true}
	rawPath := filepath.Join(dir, "问题.raw.txt")
	term := output.NewTerminal(&console, &status, false)
	second := make(chan struct{})
	correct := func(ctx context.Context, in deepseek.Input) (deepseek.Result, error) {
		text := in.Text
		switch text {
		case "狗语言":
			if len(in.History) != 0 {
				t.Error("unexpected history in first request")
			}
			select {
			case <-second:
				return deepseek.Result{Text: "Go 语言"}, nil
			case <-ctx.Done():
				return deepseek.Result{}, ctx.Err()
			}
		case "事物":
			if len(in.History) != 1 || in.History[0] != (deepseek.Turn{Raw: "狗语言"}) {
				t.Errorf("pending history: %+v", in.History)
			}
			data, err := os.ReadFile(rawPath)
			if err != nil || !strings.HasPrefix(string(data), "狗语言\n事物\n") {
				t.Errorf("raw text missing before request: %q %v", data, err)
			}
			close(second)
			return deepseek.Result{Text: "事务"}, nil
		case "还有呢":
			if len(in.History) != 2 || in.History[0].Raw != "狗语言" || in.History[1].Raw != "事物" {
				t.Errorf("history order: %+v", in.History)
			}
			return deepseek.Result{}, context.DeadlineExceeded
		default:
			t.Errorf("unexpected input %q", text)
			return deepseek.Result{}, errors.New("unexpected")
		}
	}
	err := opts.writeCaptions(t.Context(), cmd, term, captionAI{correct: correct}, func(_ context.Context, emit func(pipeline.Event) error) error {
		for _, e := range []pipeline.Event{
			{Result: asr.Result{Text: "临时"}}, sentence(""), sentence("狗语言"),
			{Skipped: time.Second}, sentence("事物"), sentence("还有呢"),
		} {
			if err := emit(e); err != nil {
				return err
			}
		}
		return context.Canceled
	})
	if err != context.Canceled {
		t.Fatal(err)
	}
	want := "Go 语言\n事务\n还有呢\n"
	for path, expected := range map[string]string{opts.path: want, rawPath: "狗语言\n事物\n还有呢\n"} {
		if data, err := os.ReadFile(path); err != nil || string(data) != expected {
			t.Fatalf("%q: %q %v", path, data, err)
		}
	}
	if console.String() != want || !strings.Contains(status.String(), "ai_ok=2 ai_fallback=1") || !strings.Contains(status.String(), "skipped 1.00s") || strings.Contains(status.String(), "还有呢") {
		t.Fatalf("console=%q status=%q", console.String(), status.String())
	}
}

func TestCorrectionQueuePressure(t *testing.T) {
	var lines []string
	run := func(_ context.Context, emit func(pipeline.Event) error) error {
		for i := range correctionLimit + 1 {
			if err := emit(sentence(fmt.Sprint(i))); err != nil {
				return err
			}
		}
		return nil
	}
	correct := func(ctx context.Context, in deepseek.Input) (deepseek.Result, error) {
		text := in.Text
		if text == "0" {
			<-ctx.Done()
			return deepseek.Result{}, ctx.Err()
		}
		return deepseek.Result{Text: text + "!"}, nil
	}
	err := correctCaptions(t.Context(), run, captionAI{correct: correct}, func(pipeline.Event) error { return nil }, func(e pipeline.Event, _ int, cause error) error {
		if (cause != nil) != (len(lines) == 0) {
			t.Errorf("unexpected fallback: %v", cause)
		}
		lines = append(lines, e.Result.Text)
		return nil
	})
	if err != nil || strings.Join(lines, " ") != "0 1! 2! 3! 4!" {
		t.Fatalf("%q, %v", lines, err)
	}
}

func TestStopDrainsLastSentence(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	run := func(ctx context.Context, emit func(pipeline.Event) error) error {
		cancel()
		if err := emit(sentence("末句")); err != nil {
			return err
		}
		return ctx.Err()
	}
	correct := func(ctx context.Context, in deepseek.Input) (deepseek.Result, error) {
		if ctx.Err() != nil {
			t.Error("canceled before shutdown grace")
		}
		<-ctx.Done()
		return deepseek.Result{}, ctx.Err()
	}
	var last string
	err := correctCaptions(ctx, run, captionAI{correct: correct}, func(pipeline.Event) error { return nil }, func(e pipeline.Event, _ int, cause error) error {
		if cause == nil {
			t.Error("expected fallback")
		}
		last = e.Result.Text
		return nil
	})
	if err != context.Canceled || last != "末句" {
		t.Fatalf("last=%q err=%v", last, err)
	}
}

func TestCorrectionOutputErrorStopsCapture(t *testing.T) {
	run := func(ctx context.Context, emit func(pipeline.Event) error) error {
		if err := emit(sentence("为什么")); err != nil {
			return err
		}
		<-ctx.Done()
		return ctx.Err()
	}
	correct := func(ctx context.Context, in deepseek.Input) (deepseek.Result, error) {
		return deepseek.Result{Text: in.Text}, nil
	}
	err := correctCaptions(t.Context(), run, captionAI{correct: correct}, func(pipeline.Event) error { return nil }, func(pipeline.Event, int, error) error { return io.ErrClosedPipe })
	if !errors.Is(err, io.ErrClosedPipe) {
		t.Fatal(err)
	}
}

func TestRawFileConflict(t *testing.T) {
	dir := t.TempDir()
	opts := recognitionOptions{path: filepath.Join(dir, "会议.txt")}
	rawPath := filepath.Join(dir, "会议.raw.txt")
	if err := os.WriteFile(rawPath, []byte("existing"), 0600); err != nil {
		t.Fatal(err)
	}
	correct := func(context.Context, deepseek.Input) (deepseek.Result, error) { panic("unexpected request") }
	err := opts.writeCaptions(t.Context(), &cobra.Command{}, output.NewTerminal(io.Discard, io.Discard, false), captionAI{correct: correct}, nil)
	if !errors.Is(err, os.ErrExist) {
		t.Fatal(err)
	}
	if _, err := os.Stat(opts.path); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("unexpected leftover: %v", err)
	}
	if data, err := os.ReadFile(rawPath); err != nil || string(data) != "existing" {
		t.Fatalf("raw file changed: %q %v", data, err)
	}
}

func TestSessionHistory(t *testing.T) {
	// Wait for each result so this test covers committed corrections as
	// well as a failed request. More turns than the network queue limit.
	for range 2 {
		ack := make(chan struct{}, 1)
		inputs := []string{"读所和写锁", "区别呢", "还有呢", "怎么实现的", "继续", "然后呢"}
		var outputs []string
		run := func(ctx context.Context, emit func(pipeline.Event) error) error {
			for _, text := range inputs {
				if err := emit(sentence(text)); err != nil {
					return err
				}
				select {
				case <-ack:
				case <-ctx.Done():
					return ctx.Err()
				}
			}
			return nil
		}
		correct := func(_ context.Context, in deepseek.Input) (deepseek.Result, error) {
			i := len(in.History)
			if i >= len(inputs) || in.Text != inputs[i] {
				t.Errorf("unexpected history for %s: %+v", in.Text, in.History)
			}
			for j, turn := range in.History {
				if turn.Raw != inputs[j] {
					t.Errorf("raw[%d]=%s", j, turn.Raw)
				}
				want := turn.Raw
				switch j {
				case 0:
					want = "读锁和写锁"
				case 2:
					want = ""
				}
				if turn.Corrected != want {
					t.Errorf("correction[%d]=%s, want %s", j, turn.Corrected, want)
				}
			}
			switch i {
			case 0:
				return deepseek.Result{Text: "读锁和写锁"}, nil
			case 1:
				return deepseek.Result{Text: in.Text, Completion: "读锁和写锁有什么区别？"}, nil
			case 2:
				return deepseek.Result{}, context.DeadlineExceeded
			}
			return deepseek.Result{Text: in.Text}, nil
		}
		err := correctCaptions(t.Context(), run, captionAI{correct: correct}, func(pipeline.Event) error { return nil }, func(e pipeline.Event, _ int, cause error) error {
			outputs = append(outputs, e.Result.Text)
			ack <- struct{}{}
			return nil
		})
		if err != nil || len(outputs) != len(inputs) || outputs[1] != "区别呢 【上下文补全】读锁和写锁有什么区别？" || outputs[2] != "还有呢" {
			t.Fatal(outputs, err)
		}
	}
}
