package audio

import (
	"encoding/binary"
	"io"
	"math"
	"time"
)

const (
	SampleRate    = 16000
	FrameDuration = 20 * time.Millisecond
	FrameSamples  = int(SampleRate * FrameDuration / time.Second)
	FrameBytes    = FrameSamples * 2
)

// Frame holds 20 ms of mono audio. Passing it by value gives each consumer
// its own samples, including when frames are queued for later processing.
type Frame [FrameSamples]int16

// RMS returns the root mean square amplitude relative to full scale.
func (f *Frame) RMS() float64 {
	var energy int64
	for _, sample := range f {
		energy += int64(sample) * int64(sample)
	}
	return math.Sqrt(float64(energy)/float64(len(f))) / 32768
}

// readFrame reassembles S16LE samples even when pipe reads split a sample.
func readFrame(r io.Reader) (Frame, error) {
	var buf [FrameBytes]byte
	if _, err := io.ReadFull(r, buf[:]); err != nil {
		return Frame{}, err
	}
	var frame Frame
	for i := range frame {
		frame[i] = int16(binary.LittleEndian.Uint16(buf[2*i:]))
	}
	return frame, nil
}
