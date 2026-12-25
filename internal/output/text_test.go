package output

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/haonox/SinkCast/internal/asr"
	"github.com/haonox/SinkCast/internal/pipeline"
)

func TestCreateTextExclusive(t *testing.T) {
	path := filepath.Join(t.TempDir(), "新目录", "会议 记录.txt")
	f, err := CreateText(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if info, err := f.Stat(); err != nil || info.Mode().Perm()&0077 != 0 {
		t.Fatalf("unexpected file permissions: %v, %v", info, err)
	}
	if _, err := f.WriteString("原文"); err != nil {
		t.Fatal(err)
	}
	link := path + ".link"
	if err := os.Symlink(path, link); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{path, link} {
		if _, err := CreateText(name); !errors.Is(err, os.ErrExist) {
			t.Errorf("expected an existing-file error for %q, got %v", name, err)
		}
	}
	if data, err := os.ReadFile(path); err != nil || string(data) != "原文" {
		t.Fatalf("original file changed: %q, %v", data, err)
	}
}

func TestFinalsNeverContainPreviewOrStatus(t *testing.T) {
	var console, status, file bytes.Buffer
	term := NewTerminal(&console, &status, true)
	term.Finals = &file
	term.columns = func() int { return 22 }
	for _, event := range []pipeline.Event{
		{Result: asr.Result{Text: "草稿"}},
		{At: 5 * time.Second, Result: asr.Result{Text: "这句话在窄终端里也要完整保存", Final: true}},
		{At: 7 * time.Second, Skipped: 2 * time.Second},
		{At: 8 * time.Second, Result: asr.Result{Final: true}},
	} {
		if err := term.WriteEvent(event); err != nil {
			t.Fatal(err)
		}
	}
	if got, want := file.String(), "[00:00:05] 这句话在窄终端里也要完整保存\n"; got != want {
		t.Fatalf("file: %q, want %q", got, want)
	}
	if !strings.Contains(console.String(), "草稿") || !strings.Contains(status.String(), "skipped") {
		t.Fatalf("console=%q status=%q", console.String(), status.String())
	}
}

func TestTranscriptWriteFailure(t *testing.T) {
	f, err := CreateText(filepath.Join(t.TempDir(), "session.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	term := NewTerminal(io.Discard, io.Discard, true)
	term.Finals = f
	err = term.WriteEvent(pipeline.Event{Result: asr.Result{Text: "定稿", Final: true}})
	if !errors.Is(err, os.ErrClosed) {
		t.Fatalf("write error lost: %v", err)
	}
}
