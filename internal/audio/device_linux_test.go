package audio

import (
	"context"
	"errors"
	"strings"
	"testing"
)

const info = "Server Name: PulseAudio (on PipeWire 1.6.2)\nDefault Sink: speakers\nDefault Source: mic\n"

const speakers = `Sink #60
	State: SUSPENDED
	Name: speakers
	Description: 声卡: 模拟立体声
	Sample Specification: s32le 2ch 48000Hz
	Monitor Source: playback.mirror
	Ports:
		Name: not-a-sink
`

const headset = `Sink #0
	State: RUNNING
	Name: headset
	Description: USB Headset
	Sample Specification: s16le 1ch 44100Hz
	Monitor Source: headset.monitor
`

func TestParseDevices(t *testing.T) {
	const sources = "61\tmic\tPipeWire\n62\tplayback.mirror\tPipeWire\n"
	d, err := parseDevices(info, headset+"\n"+speakers, sources)
	if err != nil {
		t.Fatal(err)
	}
	if d.Server != "PulseAudio (on PipeWire 1.6.2)" || len(d.Outputs) != 2 {
		t.Fatalf("unexpected devices: %+v", d)
	}
	if first := d.Outputs[0]; first.Index != 0 || first.Name != "headset" || first.Monitor != "" || first.SampleRate != 44100 || first.Channels != 1 {
		t.Errorf("unexpected non-default output: %+v", first)
	}
	got, err := d.DefaultOutput()
	if err != nil {
		t.Fatal(err)
	}
	want := Sink{
		Index: 60, Name: "speakers", Description: "声卡: 模拟立体声",
		State: "SUSPENDED", Monitor: "playback.mirror",
		Format: "s32le", Channels: 2, SampleRate: 48000,
	}
	if got != want {
		t.Errorf("got %+v, want %+v", got, want)
	}
}

func TestUnavailableDefault(t *testing.T) {
	for _, tc := range []struct{ name, server, sinks, want string }{
		{"no outputs", info, "", "no audio output"},
		{"unset default", "Server Name: pulseaudio", speakers, "no default"},
		{"removed default", info, headset, "not found"},
		{"missing monitor", info, speakers, "monitor source unavailable"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d, err := parseDevices(tc.server, tc.sinks, "0 mic\n1 headset.monitor\n")
			if err != nil {
				t.Fatal(err)
			}
			if _, err := d.DefaultOutput(); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("expected error containing %q, got %v", tc.want, err)
			}
		})
	}
}

func TestMalformedDeviceData(t *testing.T) {
	for _, tc := range []struct{ name, server, sinks string }{
		{"missing server", "", speakers},
		{"unexpected output", info, "not a sink list"},
		{"bad index", info, "Sink #oops"},
		{"incomplete sink", info, "Sink #1\n\tName: test"},
		{"bad sample spec", info, strings.Replace(speakers, "48000Hz", "invalid", 1)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := parseDevices(tc.server, tc.sinks, ""); err == nil {
				t.Fatal("expected error")
			}
		})
	}
}

func TestDiscoverMissingPactl(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	if _, err := Discover(t.Context()); err == nil || !strings.Contains(err.Error(), "pulseaudio-utils") {
		t.Fatalf("expected installation hint, got %v", err)
	}
}

func TestDiscoverCanceled(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := Discover(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("expected cancellation, got %v", err)
	}
}
