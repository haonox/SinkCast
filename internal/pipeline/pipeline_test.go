package pipeline

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/haonox/SinkCast/internal/asr"
	"github.com/haonox/SinkCast/internal/audio"
)

type sourceFunc func(context.Context, func(audio.Frame) error) error

func (f sourceFunc) Capture(ctx context.Context, push func(audio.Frame) error) error {
	return f(ctx, push)
}

type fakeDecoder struct {
	accept             func([]float32) asr.Result
	finishes, restarts int
}

func (d *fakeDecoder) Accept(samples []float32) asr.Result { return d.accept(samples) }
func (d *fakeDecoder) Finish() asr.Result {
	d.finishes++
	return asr.Result{Text: "末句", Final: true}
}
func (d *fakeDecoder) Restart() { d.restarts++ }

func TestCancellationDrainsCompleteFrames(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	source := sourceFunc(func(ctx context.Context, push func(audio.Frame) error) error {
		for _, sample := range []int16{-32768, 0, 32767} {
			if err := push(audio.Frame{sample}); err != nil {
				return err
			}
		}
		cancel()
		return ctx.Err()
	})
	var samples []float32
	decoder := &fakeDecoder{accept: func(buf []float32) asr.Result {
		if len(buf) != 320 {
			t.Fatalf("got %d samples", len(buf))
		}
		samples = append(samples, buf[0])
		switch len(samples) {
		case 1:
			return asr.Result{Text: "临时"}
		case 2:
			return asr.Result{Text: "定稿", Final: true}
		}
		return asr.Result{}
	}}
	var events []Event
	err := Run(ctx, source, decoder, func(event Event) error {
		events = append(events, event)
		return nil
	})
	if !errors.Is(err, context.Canceled) || !reflect.DeepEqual(samples, []float32{-1, 0, 32767.0 / 32768}) {
		t.Fatalf("got samples %v, err %v", samples, err)
	}
	want := []Event{
		{At: 20 * time.Millisecond, Result: asr.Result{Text: "临时"}},
		{At: 40 * time.Millisecond, Result: asr.Result{Text: "定稿"}},
		{At: 60 * time.Millisecond, Result: asr.Result{Text: "定稿末句", Final: true}},
	}
	if !reflect.DeepEqual(events, want) || decoder.finishes != 1 {
		t.Fatalf("events %+v", events)
	}
}

func TestInterviewPauseKeepsAudioClock(t *testing.T) {
	// Feed the decoder directly so five minutes of complete frames can run
	// without a wall-clock delay or triggering the capture backlog limit.
	const pause = 5 * time.Minute
	frames := make(chan packet, bufferFrames)
	go func() {
		defer close(frames)
		for at := audio.FrameDuration; at <= pause; at += audio.FrameDuration {
			frames <- packet{at: at}
		}
		frames <- packet{frame: audio.Frame{1}, at: pause + audio.FrameDuration}
	}()
	d := &fakeDecoder{accept: func(samples []float32) asr.Result {
		if samples[0] != 0 {
			return asr.Result{Text: "为什么"}
		}
		return asr.Result{}
	}}
	var events []Event
	err := decode(frames, d, func(event Event) error {
		events = append(events, event)
		return nil
	})
	want := []Event{
		{At: pause + audio.FrameDuration, Result: asr.Result{Text: "为什么"}},
		{At: pause + audio.FrameDuration, Result: asr.Result{Text: "末句", Final: true}},
	}
	if err != nil || !reflect.DeepEqual(events, want) || d.restarts != 0 {
		t.Fatalf("after pause: events %+v, restarts %d, err %v", events, d.restarts, err)
	}
}

func TestOverloadSkipsOldAudioAndRestarts(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	started, filled := make(chan struct{}), make(chan struct{})
	source := sourceFunc(func(ctx context.Context, push func(audio.Frame) error) error {
		defer close(filled)
		if err := push(audio.Frame{1}); err != nil {
			return err
		}
		select {
		case <-started:
		case <-ctx.Done():
			return ctx.Err()
		}
		for range bufferFrames {
			if err := push(audio.Frame{2}); err != nil {
				return err
			}
		}
		return push(audio.Frame{3})
	})
	var seen []float32
	d := &fakeDecoder{accept: func(samples []float32) asr.Result {
		seen = append(seen, samples[0]*32768)
		if len(seen) == 1 {
			close(started)
			select {
			case <-filled:
			case <-ctx.Done():
				t.Fatal("capture blocked on a full queue")
			}
		}
		return asr.Result{}
	}}
	var events []Event
	err := Run(ctx, source, d, func(e Event) error { events = append(events, e); return nil })
	if err != nil || !reflect.DeepEqual(seen, []float32{1, 3}) || d.restarts != 1 || d.finishes != 2 {
		t.Fatalf("seen %v, restarts %d, finishes %d, err %v", seen, d.restarts, d.finishes, err)
	}
	if len(events) != 3 || events[0].At != audio.FrameDuration || events[1].Skipped != 2*time.Second ||
		events[2].At != 2*time.Second+2*audio.FrameDuration {
		t.Fatalf("incorrect gap handling: %+v", events)
	}
}

func TestCaptureFailureFlushesPendingSpeech(t *testing.T) {
	failure := errors.New("source disconnected")
	source := sourceFunc(func(ctx context.Context, push func(audio.Frame) error) error {
		if err := push(audio.Frame{}); err != nil {
			return err
		}
		return failure
	})
	d := &fakeDecoder{accept: func([]float32) asr.Result { return asr.Result{Text: "末"} }}
	var last asr.Result
	err := Run(t.Context(), source, d, func(e Event) error { last = e.Result; return nil })
	if !errors.Is(err, failure) || !last.Final || last.Text != "末句" {
		t.Fatalf("got %+v, %v", last, err)
	}
}

func TestOutputFailureJoinsCapture(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	stopped := false
	source := sourceFunc(func(ctx context.Context, push func(audio.Frame) error) error {
		defer func() { stopped = true }()
		if err := push(audio.Frame{}); err != nil {
			return err
		}
		<-ctx.Done()
		return ctx.Err()
	})
	d := &fakeDecoder{accept: func([]float32) asr.Result { return asr.Result{Text: "字"} }}
	failure := errors.New("output closed")
	err := Run(ctx, source, d, func(Event) error { return failure })
	if !errors.Is(err, failure) || !stopped || ctx.Err() != nil {
		t.Fatalf("stopped=%v, err=%v", stopped, err)
	}
}
