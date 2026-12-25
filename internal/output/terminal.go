// Package output renders recognition events independently of audio capture.
package output

import (
	"fmt"
	"io"
	"os"
	"time"

	"golang.org/x/term"

	"github.com/haonox/SinkCast/internal/pipeline"
)

type Terminal struct {
	// Optional transcript writers receive only clean, complete lines.
	// Originals is used for local text before asynchronous correction.
	Finals, Originals io.Writer
	ShowTimestamps    bool
	out, status       io.Writer
	columns           func() int
	showPartial       bool
	pending           string
}

// NewTerminal updates a single preview line on a terminal. Redirected output
// stays line-oriented and contains no control sequences.
func NewTerminal(out, status io.Writer, showPartial bool) *Terminal {
	t := &Terminal{out: out, status: status, showPartial: showPartial, ShowTimestamps: true}
	if file, ok := out.(*os.File); ok && term.IsTerminal(int(file.Fd())) {
		t.columns = func() int {
			width, _, err := term.GetSize(int(file.Fd()))
			if err != nil || width <= 0 {
				return 80
			}
			return width
		}
	}
	return t
}

func (t *Terminal) stamp(at time.Duration) string {
	if !t.ShowTimestamps {
		return ""
	}
	s := int64(at / time.Second)
	return fmt.Sprintf("[%02d:%02d:%02d] ", s/3600, s/60%60, s%60)
}

type captionKind int

const (
	normal captionKind = iota
	local
	corrected
)

func (t *Terminal) WriteEvent(e pipeline.Event) error {
	return t.render(e, normal, "")
}

// WriteLocal saves raw finals immediately, before the network request starts.
func (t *Terminal) WriteLocal(e pipeline.Event) error {
	return t.render(e, local, "")
}

// WriteCorrection inserts a delayed final above any newer partial caption.
func (t *Terminal) WriteCorrection(e pipeline.Event, number int) error {
	label := ""
	if number > 0 {
		label = fmt.Sprintf("【问题 %d】", number)
	}
	return t.render(e, corrected, label)
}

// WriteAnswer only writes to stdout, preserving transcripts and newer previews.
func (t *Terminal) WriteAnswer(at time.Duration, number int, text string, notice bool) error {
	label := "参考回答"
	if notice {
		label = "提示"
	}
	clear := ""
	if t.pending != "" {
		clear = "\r\x1b[2K"
	}
	_, err := fmt.Fprintf(t.out, "%s%s【%s %d】%s\n%s", clear, t.stamp(at), label, number, text, t.pending)
	return err
}

func (t *Terminal) render(event pipeline.Event, kind captionKind, label string) error {
	if event.Skipped > 0 {
		_, err := fmt.Fprintf(t.status, "sinkcast: fell behind, skipped %.2fs of audio\n", event.Skipped.Seconds())
		return err
	}
	result := event.Result
	if !result.Final && !t.showPartial {
		return nil
	}
	line := ""
	if t.pending != "" {
		line = "\r\x1b[2K"
		if kind != corrected {
			t.pending = ""
		}
	}
	if result.Text != "" {
		stamp := t.stamp(event.At)
		switch {
		case result.Final:
			file := t.Finals
			if kind == local {
				file = t.Originals
			}
			if file != nil {
				if _, err := io.WriteString(file, stamp+result.Text+"\n"); err != nil {
					return fmt.Errorf("write transcript: %w", err)
				}
			}
			if kind != local {
				line += stamp + label + result.Text + "\n"
			} else if t.showPartial {
				line += stamp + "(local) " + result.Text + "\n"
			}
		case t.columns == nil:
			line += stamp + "(partial) " + result.Text + "\n"
		default:
			t.pending = preview(stamp, result.Text, t.columns())
		}
	}
	line += t.pending
	if line == "" {
		return nil
	}
	_, err := io.WriteString(t.out, line)
	return err
}

// Reserve two columns per Chinese character and leave the last column free
// to avoid wrapping a preview. Final lines are always printed in full.
func preview(stamp, text string, width int) string {
	if width < len(stamp)+8 {
		stamp = ""
	}
	limit := max(0, (width-len(stamp)-1)/2)
	runes := []rune(text)
	if len(runes) <= limit {
		return stamp + text
	}
	if limit < 2 {
		return ""
	}
	return stamp + "…" + string(runes[len(runes)-limit+1:])
}
