package background

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestSessionLifecycle(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CACHE_HOME", dir)
	t.Setenv("LocalAppData", dir)
	root, err := sessionDir()
	if err != nil || root != filepath.Join(dir, "sinkcast") {
		t.Fatal(root, err)
	}
	if err := os.WriteFile(filepath.Join(root, "stop"), nil, 0600); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	started := make(chan struct{})
	done := make(chan error, 1)
	go func() {
		done <- runSession(ctx, func(ctx context.Context) error {
			close(started)
			<-ctx.Done()
			return ctx.Err()
		})
	}()
	select {
	case <-started:
	case err := <-done:
		t.Fatal(err)
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	if active, err := Running(); err != nil || !active {
		t.Fatal(active, err)
	}
	if err := runSession(ctx, func(context.Context) error { t.Fatal("two sessions"); return nil }); err == nil {
		t.Fatal("duplicate session")
	}
	if err := Stop(ctx); err != nil {
		t.Fatal(err)
	}
	if err := <-done; !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if active, err := Running(); err != nil || active {
		t.Fatal(active, err)
	}
	if err := Stop(ctx); err != nil {
		t.Fatal(err)
	}
	if err := runSession(ctx, func(context.Context) error { return nil }); err != nil {
		t.Fatal(err)
	}
}
