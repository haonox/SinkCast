// Package pipeline connects live PCM capture to one streaming recognizer.
package pipeline

import (
	"context"
	"time"

	"github.com/haonox/SinkCast/internal/asr"
	"github.com/haonox/SinkCast/internal/audio"
)

const bufferFrames = int(2 * time.Second / audio.FrameDuration)

type Source interface {
	Capture(context.Context, func(audio.Frame) error) error
}

type Decoder interface {
	Accept([]float32) asr.Result
	Finish() asr.Result
	Restart()
}

// Event marks either a recognition update or an audio gap. At is elapsed
// audio time, including any frames skipped before this event.
type Event struct {
	At      time.Duration
	Result  asr.Result
	Skipped time.Duration
}

type packet struct {
	frame audio.Frame
	at    time.Duration
}

// Run owns capture until it returns. Cancellation stops capture first, then
// drains queued frames and finalizes the last utterance. Only the caller's
// goroutine touches the decoder or calls emit.
func Run(ctx context.Context, source Source, decoder Decoder, emit func(Event) error) error {
	ctx, cancel := context.WithCancel(ctx)
	frames := make(chan packet, bufferFrames)
	done := make(chan error, 1)
	go func() {
		done <- capture(ctx, source, frames)
		close(frames)
	}()

	err := decode(frames, decoder, emit)
	cancel()
	captureErr := <-done
	if err != nil {
		return err
	}
	return captureErr
}

func capture(ctx context.Context, source Source, frames chan packet) error {
	var at time.Duration
	return source.Capture(ctx, func(frame audio.Frame) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		at += audio.FrameDuration
		p := packet{frame: frame, at: at}
		select {
		case frames <- p:
			return nil
		default:
			// Drop a stale batch rather than repeatedly splitting a sentence
			// at every frame when the decoder falls behind.
			discardBacklog(frames)
			frames <- p // Only this goroutine produces frames.
			return nil
		}
	})
}

func discardBacklog(frames <-chan packet) {
	for {
		select {
		case <-frames:
		default:
			return
		}
	}
}

func decode(frames <-chan packet, decoder Decoder, emit func(Event) error) error {
	var at time.Duration
	var current turn
	var samples [audio.FrameSamples]float32
	for p := range frames {
		if skipped := p.at - at - audio.FrameDuration; skipped > 0 {
			if at > 0 {
				if err := current.flush(at, decoder.Finish().Text, emit); err != nil {
					return err
				}
				decoder.Restart()
			}
			if err := emit(Event{At: p.at - audio.FrameDuration, Skipped: skipped}); err != nil {
				return err
			}
		}
		at = p.at
		for i, sample := range p.frame {
			samples[i] = float32(sample) / 32768
		}
		result := decoder.Accept(samples[:])
		if err := current.update(at, p.frame.RMS(), result, emit); err != nil {
			return err
		}
	}
	if at > 0 {
		if err := current.flush(at, decoder.Finish().Text, emit); err != nil {
			return err
		}
	}
	return nil
}
