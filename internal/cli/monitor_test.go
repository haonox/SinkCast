package cli

import (
	"bytes"
	"os"
	"path/filepath"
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

func TestMonitorCommand(t *testing.T) {
	dir := fakePactl(t)
	t.Setenv("SCENARIO", "online")
	script := `#!/bin/sh
case " $* " in
    *" --device=usb.monitor "*) ;;
    *) exit 1 ;;
esac
exec /usr/bin/head -c 3200 /dev/zero
`
	if err := os.WriteFile(filepath.Join(dir, "parec"), []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	got, err := execute("monitor")
	if err == nil || !strings.Contains(err.Error(), "stream ended unexpectedly") {
		t.Fatalf("expected an interrupted stream, got %v", err)
	}
	if !strings.Contains(got, "Monitor: usb.monitor") || !strings.Contains(got, "-Inf dBFS") || strings.Contains(got, "\r") {
		t.Fatalf("unexpected redirected output: %q", got)
	}

	t.Setenv("SCENARIO", "no-monitor")
	got, err = execute("monitor")
	if err == nil || !strings.Contains(err.Error(), "monitor source unavailable") || got != "" {
		t.Fatalf("expected no capture, got %q, %v", got, err)
	}
}
