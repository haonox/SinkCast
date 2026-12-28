package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Use a local pactl stand-in so CLI tests never query the user's audio session.
func fakePactl(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("PATH", dir)
	const script = `#!/bin/sh
[ "$LC_ALL" = C ] || exit 2
case "$*" in
  info)
    if [ "$SCENARIO" = offline ]; then
      echo "Connection refused" >&2
      exit 1
    fi
    printf 'Server Name: pulseaudio\nDefault Sink: usb\n' ;;
  "list sinks")
    printf 'Sink #5\n\tName: usb\n\tDescription: 耳机\n\tState: IDLE\n\tSample Specification: s16le 2ch 44100Hz\n\tMonitor Source: usb.monitor\n' ;;
  "list short sources")
    if [ "$SCENARIO" = online ]; then
      printf '6\tusb.monitor\tPulseAudio\n'
    fi ;;
  *) exit 2 ;;
esac
`
	if err := os.WriteFile(filepath.Join(dir, "pactl"), []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestDevices(t *testing.T) {
	fakePactl(t)
	t.Setenv("SCENARIO", "online")
	got, err := execute("devices")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"Audio server: pulseaudio", "[5] 耳机 (default)", "usb.monitor", "IDLE", "44100 Hz, 2 ch, s16le"} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in %q", want, got)
		}
	}

	t.Setenv("SCENARIO", "no-monitor")
	got, err = execute("devices")
	if err == nil || !strings.Contains(got, "unavailable") || !strings.Contains(got, "[5]") {
		t.Errorf("expected device list and monitor error, got %q, %v", got, err)
	}

	t.Setenv("SCENARIO", "offline")
	got, err = execute("devices")
	if err == nil || !strings.Contains(err.Error(), "Connection refused") || got != "" {
		t.Errorf("expected pactl error, got %q, %v", got, err)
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
