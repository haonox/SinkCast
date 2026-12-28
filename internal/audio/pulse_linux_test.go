package audio

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func fakeParec(t *testing.T, script string) {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("PATH", dir)
	if err := os.WriteFile(filepath.Join(dir, "parec"), []byte("#!/bin/sh\n"+script), 0o700); err != nil {
		t.Fatal(err)
	}
}

func TestCaptureStops(t *testing.T) {
	for _, tc := range []struct {
		name string
		stop error
	}{
		{"context canceled", nil},
		{"consumer stopped", io.EOF},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fakeParec(t, `
for flag in --device=playback.mirror --raw --rate=16000 --format=s16le --channels=1; do
    case " $* " in
        *" $flag "*) ;;
        *) echo "missing $flag" >&2; exit 1 ;;
    esac
done
/usr/bin/head -c 640 /dev/zero
exec /bin/sleep 10
`)
			ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
			defer cancel()
			calls := 0
			sink := Sink{Monitor: "playback.mirror"}
			err := sink.Capture(ctx, func(frame Frame) error {
				calls++
				if tc.stop == nil {
					cancel()
				}
				return tc.stop
			})
			want := tc.stop
			if want == nil {
				want = context.Canceled
			}
			if calls != 1 || !errors.Is(err, want) {
				t.Fatalf("calls=%d, error=%v, want %v", calls, err, want)
			}
		})
	}
}

func TestCaptureErrors(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	consume := func(Frame) error { t.Fatal("unexpected frame"); return nil }
	if err := (Sink{}).Capture(t.Context(), consume); err == nil || !strings.Contains(err.Error(), "monitor source") {
		t.Fatalf("missing monitor: %v", err)
	}
	sink := Sink{Monitor: "test.monitor"}
	if err := sink.Capture(t.Context(), consume); err == nil || !strings.Contains(err.Error(), "pulseaudio-utils") {
		t.Fatalf("missing parec: %v", err)
	}
	fakeParec(t, "echo 'No such entity' >&2; exit 1")
	if err := sink.Capture(t.Context(), consume); err == nil || !strings.Contains(err.Error(), "No such entity") {
		t.Fatalf("missing failure diagnostic: %v", err)
	}
	fakeParec(t, "printf x")
	if err := sink.Capture(t.Context(), consume); !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Fatalf("expected incomplete frame, got %v", err)
	}
}
