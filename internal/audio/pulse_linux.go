package audio

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"strconv"
	"strings"
	"syscall"
)

// Capture streams complete frames from the sink's monitor until cancellation,
// a consumer error, or a recording failure. The consumer runs synchronously.
func (s Sink) Capture(ctx context.Context, consume func(Frame) error) error {
	if s.Monitor == "" {
		return errors.New("cannot capture without a monitor source")
	}
	childCtx, stop := context.WithCancel(ctx)
	defer stop()
	cmd := exec.CommandContext(childCtx, "parec",
		"--client-name=SinkCast", "--device="+s.Monitor,
		"--raw", "--format=s16le", "--channels=1", "--rate="+strconv.Itoa(SampleRate),
		"--latency-msec=20",
		"--property=node.dont-fallback=true", "--property=node.dont-reconnect=true",
	)
	// Handle terminal signals in the parent, then reap the child via Wait.
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	stream, err := cmd.StdoutPipe()
	if err != nil {
		return fmt.Errorf("open parec pipe: %w", err)
	}
	if err := cmd.Start(); err != nil {
		if errors.Is(err, exec.ErrNotFound) {
			return errors.New("parec not found, install pulseaudio-utils on Ubuntu")
		}
		return fmt.Errorf("start parec: %w", err)
	}

	var readErr error
	for {
		frame, err := readFrame(stream)
		if err != nil {
			readErr = err
			break
		}
		if err := consume(frame); err != nil {
			stop()
			_ = cmd.Wait()
			return err
		}
	}

	// On EOF let parec finish so its diagnostic is available.
	eof := errors.Is(readErr, io.EOF) || errors.Is(readErr, io.ErrUnexpectedEOF)
	if !eof {
		stop()
	}
	waitErr := cmd.Wait()
	switch {
	case ctx.Err() != nil:
		return ctx.Err()
	case !eof:
		return fmt.Errorf("read parec: %w", readErr)
	case waitErr != nil:
		if reason := strings.TrimSpace(stderr.String()); reason != "" {
			return fmt.Errorf("parec stopped (%w): %s", waitErr, reason)
		}
		return fmt.Errorf("parec stopped: %w", waitErr)
	default:
		return fmt.Errorf("parec stream ended unexpectedly: %w", readErr)
	}
}
