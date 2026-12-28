package audio

import (
	"context"
	"errors"
	"os"
	"strconv"
	"testing"
	"time"
)

func TestLoopbackSilenceAndResume(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()
	frames := make(chan Frame, 1)
	frames <- Frame{123}
	ticks := make(chan time.Time, 5)
	start := time.Now()
	var received []int16
	stop := errors.New("consumer finished")
	err := deliverLoopback(ctx, frames, nil, ticks, start, func(frame Frame) error {
		received = append(received, frame[0])
		switch len(received) {
		case 1:
			for i := 1; i <= 4; i++ {
				ticks <- start.Add(time.Duration(i) * FrameDuration)
			}
		case 2:
			if len(ticks) != 0 {
				t.Error("padded silence before the jitter allowance elapsed")
			}
			frames <- Frame{-123}
		case 3:
			return stop
		}
		return nil
	})
	if err != stop || len(received) != 3 || received[0] != 123 || received[1] != 0 || received[2] != -123 {
		t.Fatalf("received %v, err %v", received, err)
	}
}

func TestLoopbackStop(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	unexpected := func(Frame) error { t.Fatal("unexpected data"); return nil }
	if err := deliverLoopback(ctx, nil, nil, nil, time.Now(), unexpected); err != context.Canceled {
		t.Fatal(err)
	}
	failed := make(chan error, 1)
	disconnect := errors.New("device disconnected")
	failed <- disconnect
	if err := deliverLoopback(t.Context(), nil, failed, nil, time.Now(), unexpected); err != disconnect {
		t.Fatal(err)
	}
}

// Opt in only on a test endpoint. Play a signal there while the test runs.
func TestWindowsPlayback(t *testing.T) {
	raw := os.Getenv("SINKCAST_TEST_LOOPBACK")
	if raw == "" {
		t.Skip("set SINKCAST_TEST_LOOPBACK to the playback index (-1 for default)")
	}
	index, err := strconv.Atoi(raw)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	d, err := Discover(ctx)
	if err != nil {
		t.Fatal(err)
	}
	sink, err := d.Output(index)
	if err != nil {
		t.Fatal(err)
	}
	loud := 0
	err = sink.Capture(ctx, func(f Frame) error {
		if f.RMS() > 0.001 {
			loud++
		}
		if loud == 5 {
			cancel()
		}
		return nil
	})
	if !errors.Is(err, context.Canceled) || loud < 5 {
		t.Fatalf("signal frames=%d, err=%v", loud, err)
	}
}
