package audio

import (
	"bytes"
	"errors"
	"io"
	"math"
	"testing"
	"testing/iotest"
)

func TestReadFrame(t *testing.T) {
	if FrameSamples != 320 || FrameBytes != 640 {
		t.Fatalf("unexpected frame dimensions: %d samples, %d bytes", FrameSamples, FrameBytes)
	}
	data := make([]byte, 2*FrameBytes+1)
	copy(data, []byte{0, 0x80, 0xff, 0x7f, 0xff, 0xff})
	data[FrameBytes-2] = 42
	data[FrameBytes] = 7
	r := iotest.OneByteReader(bytes.NewReader(data))
	first, err := readFrame(r)
	if err != nil || first != (Frame{0: -32768, 1: 32767, 2: -1, 319: 42}) {
		t.Fatalf("first frame decoded incorrectly: %v", err)
	}
	second, err := readFrame(r)
	if err != nil || second != (Frame{7}) {
		t.Fatalf("second frame decoded incorrectly: %v", err)
	}
	if _, err := readFrame(r); !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Fatalf("truncated frame: got %v", err)
	}
	if _, err := readFrame(r); !errors.Is(err, io.EOF) {
		t.Fatalf("end of stream: got %v", err)
	}
}

func TestFrameRMS(t *testing.T) {
	var frame Frame
	if frame.RMS() != 0 {
		t.Fatal("silence should have zero RMS")
	}
	for i := range frame {
		frame[i] = -32768
	}
	if frame.RMS() != 1 {
		t.Fatal("full-scale RMS should equal one")
	}
	for i := range frame {
		if i%2 == 0 {
			frame[i] = 0
		}
	}
	if math.Abs(frame.RMS()-math.Sqrt(0.5)) > 1e-10 {
		t.Fatalf("unexpected RMS: %v", frame.RMS())
	}
}
