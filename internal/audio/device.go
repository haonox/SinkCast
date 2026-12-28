// Package audio discovers system playback devices and their monitor sources.
package audio

import (
	"errors"
	"fmt"
)

// Devices is a snapshot of active playback endpoints.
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
	endpointID  string // Opaque WASAPI ID, independent of the display index.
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

// Output resolves an explicit index without falling back to another device.
func (d Devices) Output(index int) (Sink, error) {
	if index == -1 {
		return d.DefaultOutput()
	}
	for _, sink := range d.Outputs {
		if sink.Index == index {
			if sink.Monitor == "" {
				return Sink{}, fmt.Errorf("monitor source unavailable for output #%d", index)
			}
			return sink, nil
		}
	}
	return Sink{}, fmt.Errorf("output #%d not found, run 'sinkcast devices' to list outputs", index)
}
