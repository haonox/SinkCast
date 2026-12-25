// Package audio discovers system playback devices and their monitor sources.
package audio

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strconv"
	"strings"
)

// Devices is a snapshot of the current PulseAudio or PipeWire-Pulse session.
type Devices struct {
	Server      string
	DefaultSink string
	Outputs     []Sink
}

type Sink struct {
	Index       int
	Name        string
	Description string
	State       string
	Monitor     string // Empty if the associated source is unavailable.
	Format      string
	Channels    int
	SampleRate  int
}

// DefaultOutput never falls back to the first output or the default microphone.
func (d Devices) DefaultOutput() (Sink, error) {
	if len(d.Outputs) == 0 {
		return Sink{}, errors.New("no audio output devices found")
	}
	if d.DefaultSink == "" {
		return Sink{}, errors.New("no default audio output configured")
	}
	for _, sink := range d.Outputs {
		if sink.Name == d.DefaultSink {
			if sink.Monitor == "" {
				return Sink{}, fmt.Errorf("monitor source unavailable for default sink %q", sink.Name)
			}
			return sink, nil
		}
	}
	return Sink{}, fmt.Errorf("default sink %q not found, refresh the device list", d.DefaultSink)
}

// Discover lists outputs even if the default sink cannot currently be monitored.
func Discover(ctx context.Context) (Devices, error) {
	info, err := pactl(ctx, "info")
	if err != nil {
		return Devices{}, err
	}
	sinks, err := pactl(ctx, "list", "sinks")
	if err != nil {
		return Devices{}, err
	}
	sources, err := pactl(ctx, "list", "short", "sources")
	if err != nil {
		return Devices{}, err
	}
	return parseDevices(info, sinks, sources)
}

func pactl(ctx context.Context, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, "pactl", args...)
	// Keep field labels stable. pactl 17 JSON can lose non-ASCII descriptions.
	cmd.Env = append(cmd.Environ(), "LC_ALL=C")
	out, err := cmd.Output()
	if err == nil {
		return string(out), nil
	}
	if ctx.Err() != nil {
		return "", ctx.Err()
	}
	if errors.Is(err, exec.ErrNotFound) {
		return "", errors.New("pactl not found, install pulseaudio-utils on Ubuntu")
	}
	var exit *exec.ExitError
	if errors.As(err, &exit) && len(exit.Stderr) > 0 {
		return "", fmt.Errorf("pactl %s failed: %s", strings.Join(args, " "), strings.TrimSpace(string(exit.Stderr)))
	}
	return "", fmt.Errorf("pactl %s: %w", strings.Join(args, " "), err)
}

func parseDevices(info, sinks, sources string) (Devices, error) {
	var d Devices
	for line := range strings.Lines(info) {
		key, value, _ := strings.Cut(line, ":")
		switch key {
		case "Server Name":
			d.Server = strings.TrimSpace(value)
		case "Default Sink":
			d.DefaultSink = strings.TrimSpace(value)
		}
	}
	if d.Server == "" {
		return Devices{}, errors.New("missing server name in pactl info")
	}

	available := make(map[string]bool)
	for line := range strings.Lines(sources) {
		if fields := strings.Fields(line); len(fields) >= 2 {
			available[fields[1]] = true
		}
	}

	var sink *Sink
	for line := range strings.Lines(sinks) {
		if id, ok := strings.CutPrefix(line, "Sink #"); ok {
			index, err := strconv.Atoi(strings.TrimSpace(id))
			if err != nil || index < 0 {
				return Devices{}, fmt.Errorf("invalid pactl sink index %q", strings.TrimSpace(id))
			}
			d.Outputs = append(d.Outputs, Sink{Index: index})
			sink = &d.Outputs[len(d.Outputs)-1]
			continue
		}
		// Only read top-level sink fields, skipping nested port properties.
		if sink == nil || !strings.HasPrefix(line, "\t") || strings.HasPrefix(line, "\t\t") {
			continue
		}
		key, value, _ := strings.Cut(line[1:], ":")
		value = strings.TrimSpace(value)
		switch key {
		case "Name":
			sink.Name = value
		case "Description":
			sink.Description = value
		case "State":
			sink.State = value
		case "Monitor Source":
			if available[value] {
				sink.Monitor = value
			}
		case "Sample Specification":
			n, err := fmt.Sscanf(value, "%s %dch %dHz", &sink.Format, &sink.Channels, &sink.SampleRate)
			if err != nil || n != 3 || sink.Channels <= 0 || sink.SampleRate <= 0 {
				return Devices{}, fmt.Errorf("invalid sample specification for sink #%d: %q", sink.Index, value)
			}
		}
	}
	if len(d.Outputs) == 0 && strings.TrimSpace(sinks) != "" {
		return Devices{}, errors.New("unrecognized pactl list sinks output")
	}
	for _, output := range d.Outputs {
		if output.Name == "" || output.SampleRate == 0 {
			return Devices{}, fmt.Errorf("incomplete pactl data for sink #%d", output.Index)
		}
	}
	return d, nil
}
