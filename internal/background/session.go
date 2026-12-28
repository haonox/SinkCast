// Package background manages one detached phone session per user.
package background

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

// The OS releases the lock even on a crash. Keep the lock file in place so
// concurrent launches always lock the same file. No transcripts, URLs or keys
// are stored here, and stop never sends a signal to a possibly reused PID.
func sessionDir() (string, error) {
	root, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}
	dir := filepath.Join(root, "sinkcast")
	return dir, os.MkdirAll(dir, 0700)
}

func acquire(dir string) (*os.File, error) {
	f, err := os.OpenFile(filepath.Join(dir, "background.lock"), os.O_RDWR|os.O_CREATE, 0600)
	if err != nil {
		return nil, err
	}
	ok, err := tryLock(f)
	if !ok {
		f.Close()
		return nil, err
	}
	return f, nil
}

func Running() (bool, error) {
	dir, err := sessionDir()
	if err != nil {
		return false, err
	}
	f, err := acquire(dir)
	if err != nil {
		return false, err
	}
	if f == nil {
		return true, nil
	}
	return false, f.Close()
}

func Stop(ctx context.Context) error {
	dir, err := sessionDir()
	if err != nil {
		return err
	}
	running, err := Running()
	if err != nil || !running {
		return err
	}
	request, err := os.OpenFile(filepath.Join(dir, "stop"), os.O_CREATE|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	if err := request.Close(); err != nil {
		return err
	}
	timeout := time.NewTimer(15 * time.Second)
	defer timeout.Stop()
	tick := time.NewTicker(100 * time.Millisecond)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-timeout.C:
			return errors.New("后台程序仍在退出，请用 sinkcast status 查看状态")
		case <-tick.C:
			running, err := Running()
			if err != nil || !running {
				return err
			}
		}
	}
}

func runSession(ctx context.Context, run func(context.Context) error) error {
	dir, err := sessionDir()
	if err != nil {
		return err
	}
	lock, err := acquire(dir)
	if err != nil {
		return err
	}
	if lock == nil {
		return errors.New("已有后台会话，请先运行 sinkcast stop")
	}
	defer lock.Close()
	request := filepath.Join(dir, "stop")
	if err := os.Remove(request); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("clear stale stop request: %w", err)
	}
	ctx, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() {
		defer close(done)
		tick := time.NewTicker(400 * time.Millisecond)
		defer tick.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-tick.C:
				if _, err := os.Stat(request); !errors.Is(err, os.ErrNotExist) {
					cancel()
					return
				}
			}
		}
	}()
	defer func() {
		cancel()
		<-done
		os.Remove(request)
	}()
	return run(ctx)
}
