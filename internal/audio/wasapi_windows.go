package audio

// #include <stdlib.h>
import "C"

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"runtime"
	"slices"
	"time"

	"github.com/gen2brain/malgo"
)

// Keep COM initialization and teardown on the same OS thread. Restrict the
// backend to WASAPI: a missing playback device must never select a microphone.
func withWASAPI(ctx context.Context, run func(malgo.Context) error) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	audio, err := malgo.InitContext([]malgo.Backend{malgo.BackendWasapi}, malgo.ContextConfig{}, nil)
	if err != nil {
		return fmt.Errorf("initialize WASAPI: %w", err)
	}
	defer audio.Free()
	defer audio.Uninit()
	return run(audio.Context)
}

func Discover(ctx context.Context) (Devices, error) {
	d := Devices{Server: "Windows WASAPI"}
	err := withWASAPI(ctx, func(audio malgo.Context) error {
		outputs, err := audio.Devices(malgo.Playback)
		if err != nil {
			return fmt.Errorf("enumerate playback devices: %w", err)
		}
		// Enumeration order is not guaranteed across devices and start.
		slices.SortFunc(outputs, func(a, b malgo.DeviceInfo) int {
			return bytes.Compare(a.ID[:], b.ID[:])
		})
		for i, output := range outputs {
			if err := ctx.Err(); err != nil {
				return err
			}
			sink := Sink{
				Index: i, Name: fmt.Sprintf("wasapi:%d", i), Description: output.Name(),
				State: "ACTIVE", Monitor: "WASAPI loopback - " + output.Name(),
				endpointID: output.ID.String(),
			}
			if output.IsDefault != 0 {
				d.DefaultSink = sink.Name
			}
			if detail, err := audio.DeviceInfo(malgo.Playback, output.ID, malgo.Shared); err == nil && len(detail.Formats) > 0 {
				f := detail.Formats[0]
				sink.SampleRate = int(f.SampleRate)
				sink.Channels = int(f.Channels)
				sink.Format = map[malgo.FormatType]string{
					malgo.FormatU8: "u8", malgo.FormatS16: "s16le", malgo.FormatS24: "s24le",
					malgo.FormatS32: "s32le", malgo.FormatF32: "float32le",
				}[f.Format]
			}
			d.Outputs = append(d.Outputs, sink)
		}
		return nil
	})
	return d, err
}

// Capture pins the selected render endpoint even if the system default changes.
func (s Sink) Capture(ctx context.Context, consume func(Frame) error) error {
	if s.endpointID == "" || s.Monitor == "" {
		return errors.New("missing WASAPI playback endpoint")
	}
	id, err := malgo.ParseDeviceID(s.endpointID)
	if err != nil {
		return fmt.Errorf("invalid playback endpoint: %w", err)
	}
	return withWASAPI(ctx, func(audio malgo.Context) error {
		cfg := malgo.DefaultDeviceConfig(malgo.Loopback)
		cfg.Capture.DeviceID = id.Pointer()
		defer C.free(cfg.Capture.DeviceID)
		cfg.Capture.Format = malgo.FormatS16
		cfg.Capture.Channels = 1
		cfg.SampleRate = SampleRate
		cfg.PeriodSizeInFrames = uint32(FrameSamples)
		cfg.Wasapi.NoAutoStreamRouting = 1
		// Let miniaudio convert the native mix format, including 44.1/48 kHz stereo.
		cfg.Wasapi.NoAutoConvertSRC = 1
		frames := make(chan Frame, 25)
		failed := make(chan error, 1)
		fail := func(err error) {
			select {
			case failed <- err:
			default:
			}
		}
		cb := malgo.DeviceCallbacks{
			Data: func(_, pcm []byte, _ uint32) {
				// Fixed-size callback. Copy before returning ownership to the audio engine.
				if len(pcm) != FrameBytes {
					fail(fmt.Errorf("unexpected WASAPI callback: %d bytes", len(pcm)))
					return
				}
				var frame Frame
				for i := range frame {
					frame[i] = int16(binary.LittleEndian.Uint16(pcm[i*2:]))
				}
				select {
				case frames <- frame:
				default:
					fail(errors.New("WASAPI capture queue full"))
				}
			},
			Stop: func() { fail(errors.New("WASAPI stopped, check the playback device and restart SinkCast")) },
		}
		device, err := malgo.InitDevice(audio, cfg, cb)
		if err != nil {
			return fmt.Errorf("open loopback for %s: %w", s.Description, err)
		}
		defer device.Uninit()
		if err := device.Start(); err != nil {
			return fmt.Errorf("start WASAPI loopback: %w", err)
		}
		ticker := time.NewTicker(FrameDuration)
		defer ticker.Stop()
		return deliverLoopback(ctx, frames, failed, ticker.C, time.Now(), consume)
	})
}

// When no application is playing, WASAPI may stop delivering buffers. Keep
// the recognizer's silence clock moving, allowing two frames of scheduling jitter.
func deliverLoopback(ctx context.Context, frames <-chan Frame, failed <-chan error, ticks <-chan time.Time, clock time.Time, consume func(Frame) error) error {
	for {
		var frame Frame
		select {
		case <-ctx.Done():
			return ctx.Err()
		case err := <-failed:
			return err
		case frame = <-frames:
		case now := <-ticks:
			if now.Sub(clock) < 3*FrameDuration {
				continue
			}
			select {
			case frame = <-frames:
			default:
			}
		}
		if err := consume(frame); err != nil {
			return err
		}
		clock = clock.Add(FrameDuration)
	}
}
