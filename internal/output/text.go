package output

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

// CreateText never truncates a transcript or follows an existing final symlink.
// Individual lines go straight to the file so they are readable during capture.
func CreateText(path string) (*os.File, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return nil, fmt.Errorf("create transcript directory: %w", err)
	}
	file, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if errors.Is(err, os.ErrExist) {
		return nil, fmt.Errorf("cannot save %q (%w), choose a new path with -o", path, os.ErrExist)
	}
	if err != nil {
		return nil, fmt.Errorf("create transcript: %w", err)
	}
	return file, nil
}
