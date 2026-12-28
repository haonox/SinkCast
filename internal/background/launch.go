package background

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
)

const workerEnv = "SINKCAST_BACKGROUND_CHILD"

func IsWorker() bool { return os.Getenv(workerEnv) == "1" }

// Only startup messages cross the anonymous pipe. The child never inherits
// terminal handles. The launcher owns the session until it acknowledges Ready.
type message struct {
	URL   string
	QR    string
	Ready bool
	Error string
}

func Launch(ctx context.Context, args []string, show func(string, string)) error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	child := exec.Command(exe, args...)
	child.SysProcAttr = detached()
	child.Env = append(os.Environ(), workerEnv+"=1")
	ack, err := child.StdinPipe()
	if err != nil {
		return err
	}
	defer ack.Close()
	events, err := child.StdoutPipe()
	if err != nil {
		return err
	}
	defer events.Close()
	if err := child.Start(); err != nil {
		return err
	}
	released := false
	defer func() {
		if !released {
			ack.Close()
			events.Close()
			child.Wait()
		}
	}()
	// Closing the acknowledgement pipe also cancels a child waiting for a scan.
	stop := context.AfterFunc(ctx, func() { ack.Close() })
	defer stop()
	decoder := json.NewDecoder(events)
	for {
		var m message
		err := decoder.Decode(&m)
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if err != nil {
			return fmt.Errorf("后台程序在配对完成前已退出: %w", err)
		}
		switch {
		case m.Error != "":
			return errors.New(m.Error)
		case m.URL != "":
			show(m.URL, m.QR)
		case m.Ready:
			if _, err := ack.Write([]byte{1}); err != nil {
				return err
			}
			released = true
			return child.Process.Release()
		default:
			return errors.New("unexpected background startup message")
		}
	}
}

type Handshake struct {
	out     *json.Encoder
	ack     chan struct{}
	started bool
}

func (h *Handshake) Pair(url, qr string) error {
	return h.out.Encode(message{URL: url, QR: qr})
}

func (h *Handshake) Ready(ctx context.Context) error {
	if err := h.out.Encode(message{Ready: true}); err != nil {
		return err
	}
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-h.ack:
		h.started = true
		return nil
	}
}

func Worker(ctx context.Context, run func(context.Context, *Handshake) error) error {
	os.Unsetenv(workerEnv)
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	h := &Handshake{out: json.NewEncoder(os.Stdout), ack: make(chan struct{})}
	go func() {
		var ack [1]byte
		if _, err := io.ReadFull(os.Stdin, ack[:]); err != nil || ack[0] != 1 {
			cancel()
			return
		}
		close(h.ack)
	}()
	err := runSession(ctx, func(ctx context.Context) error { return run(ctx, h) })
	if !h.started {
		text := "后台启动已取消"
		if err != nil && !errors.Is(err, context.Canceled) {
			text = err.Error()
		}
		h.out.Encode(message{Error: text})
	}
	return err
}
