package cli

import (
	"bytes"
	"strings"
	"testing"

	"github.com/haonox/SinkCast/internal/audio"
)

func TestMeter(t *testing.T) {
	var out bytes.Buffer
	m := meter{out: &out, interactive: true}
	var loud audio.Frame
	for i := range loud {
		loud[i] = -16384
	}
	for i := range 50 {
		var frame audio.Frame
		if i < 6 {
			frame = loud
		}
		if err := m.add(frame); err != nil {
			t.Fatal(err)
		}
	}
	lines := strings.Split(out.String(), "\r")
	if len(lines) != 11 || lines[0] != "" || strings.Contains(out.String(), "\n") {
		t.Fatalf("expected ten in-place updates, got %q", out.String())
	}
	if !strings.Contains(lines[1], "-6.0 dBFS") || !strings.Contains(lines[2], "-13.0 dBFS") {
		t.Fatalf("unexpected 100 ms RMS: %q", lines[1:3])
	}
	if !strings.Contains(lines[10], "-Inf dBFS") || !strings.HasSuffix(lines[10], "50  00:00:01") {
		t.Fatalf("unexpected final reading: %q", lines[10])
	}
}
