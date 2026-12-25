package output

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"github.com/haonox/SinkCast/internal/asr"
	"github.com/haonox/SinkCast/internal/pipeline"
)

func TestRedirectedCaptions(t *testing.T) {
	for _, partial := range []bool{false, true} {
		var out, status bytes.Buffer
		term := NewTerminal(&out, &status, partial)
		for _, event := range []pipeline.Event{
			{At: time.Second, Result: asr.Result{Text: "临时"}},
			{At: time.Hour + 2*time.Minute + 3*time.Second, Result: asr.Result{Text: "定稿", Final: true}},
			{Skipped: 2 * time.Second},
			{Result: asr.Result{Final: true}},
		} {
			if err := term.WriteEvent(event); err != nil {
				t.Fatal(err)
			}
		}
		want := "[01:02:03] 定稿\n"
		if partial {
			want = "[00:00:01] (partial) 临时\n" + want
		}
		if out.String() != want || !strings.Contains(status.String(), "skipped 2.00s") {
			t.Fatalf("out=%q, status=%q", out.String(), status.String())
		}
	}
}

func TestInteractiveCaptions(t *testing.T) {
	var out bytes.Buffer
	term := NewTerminal(&out, &out, true)
	term.columns = func() int { return 80 }
	for _, r := range []asr.Result{{Text: "最"}, {Text: "最后"}, {Text: "最后一句", Final: true}} {
		if err := term.WriteEvent(pipeline.Event{Result: r}); err != nil {
			t.Fatal(err)
		}
	}
	s := out.String()
	if strings.Count(s, "\r\x1b[2K") != 2 || strings.Count(s, "\n") != 1 || !strings.HasSuffix(s, "[00:00:00] 最后一句\n") {
		t.Fatalf("unexpected redraw %q", s)
	}
}

func TestPreview(t *testing.T) {
	if got := preview("[00:00:01] ", "一二三四五六", 20); got != "[00:00:01] …四五六" {
		t.Errorf("long line: %q", got)
	}
	if got := preview("[00:00:01] ", "你好", 8); got != "你好" {
		t.Errorf("narrow terminal: %q", got)
	}
	if got := preview("", "你好", 1); got != "" {
		t.Errorf("one column: %q", got)
	}
}

func TestCorrectionKeepsNewerPreview(t *testing.T) {
	var out, raw, final bytes.Buffer
	term := NewTerminal(&out, &out, true)
	term.columns = func() int { return 80 }
	term.Originals = &raw
	term.Finals = &final
	first := pipeline.Event{At: time.Second, Result: asr.Result{Text: "事物", Final: true}}
	if err := term.WriteLocal(first); err != nil {
		t.Fatal(err)
	}
	if err := term.WriteLocal(pipeline.Event{At: 2 * time.Second, Result: asr.Result{Text: "下一句"}}); err != nil {
		t.Fatal(err)
	}
	first.Result.Text = "事务"
	if err := term.WriteCorrection(first, 0); err != nil {
		t.Fatal(err)
	}
	if raw.String() != "[00:00:01] 事物\n" || final.String() != "[00:00:01] 事务\n" || !strings.HasSuffix(out.String(), "\r\x1b[2K[00:00:01] 事务\n[00:00:02] 下一句") {
		t.Fatal(out.String())
	}
}

func TestAnswerPreservesPreviewAndTranscript(t *testing.T) {
	var out, final, raw bytes.Buffer
	term := NewTerminal(&out, &out, true)
	term.columns = func() int { return 80 }
	term.ShowTimestamps = false
	term.Finals = &final
	term.Originals = &raw
	if err := term.WriteCorrection(pipeline.Event{Result: asr.Result{Text: "为什么？", Final: true}}, 1); err != nil {
		t.Fatal(err)
	}
	if err := term.WriteLocal(pipeline.Event{Result: asr.Result{Text: "下一句"}}); err != nil {
		t.Fatal(err)
	}
	if err := term.WriteAnswer(time.Second, 1, "我会先看执行计划。", false); err != nil {
		t.Fatal(err)
	}
	if out.String() != "【问题 1】为什么？\n下一句\r\x1b[2K【参考回答 1】我会先看执行计划。\n下一句" || raw.Len() != 0 || final.String() != "为什么？\n" {
		t.Fatal(out.String(), raw.String(), final.String())
	}
}
