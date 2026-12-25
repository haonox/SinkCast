package pipeline

import (
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/haonox/SinkCast/internal/asr"
)

const (
	questionPause   = 1200 * time.Millisecond
	statementPause  = 1600 * time.Millisecond
	unfinishedPause = 2500 * time.Millisecond
	maxPause        = 3 * time.Second
	soundThreshold  = 0.0025 // approximately -52 dBFS
)

// turn keeps stable ASR segments separate from the replaceable preview.
// All deadlines use captured audio time, even if decoding falls behind.
type turn struct {
	stable    string
	preview   string
	lastSound time.Duration
	endpoint  time.Duration
	pause     time.Duration
}

func (t *turn) update(at time.Duration, rms float64, r asr.Result, emit func(Event) error) error {
	// Energy is only a timing hint. Even very quiet frames reach the decoder.
	if rms >= soundThreshold {
		t.lastSound = at
	}
	unchanged := r.Final && r.Text != "" && r.Text == t.preview
	if r.Final {
		t.preview = ""
		if r.Text != "" {
			t.stable = join(t.stable, r.Text)
			t.endpoint = at
			t.pause = pauseFor(t.stable)
			if t.lastSound == 0 {
				// No reliable acoustic timestamp for very quiet speech.
				t.lastSound = at
			}
		}
	} else if r.Text != "" {
		t.preview = r.Text
	}
	// A new preview means the speaker has continued. Wait for its stable
	// text even if the previous segment is already several seconds old.
	if t.stable != "" && t.preview == "" &&
		(at-t.lastSound >= t.pause || at-t.endpoint >= maxPause) {
		return t.flush(at, "", emit)
	}
	if !unchanged && (r.Text != "" || r.Final) {
		// An empty endpoint only clears the terminal's pending preview.
		result := asr.Result{Text: join(t.stable, t.preview)}
		result.Final = result.Text == "" && r.Final
		return emit(Event{At: at, Result: result})
	}
	return nil
}

// On shutdown or a capture gap, append the decoder's tail exactly once.
// A question mark before a short follow-up is also an explicit boundary.
func (t *turn) flush(at time.Duration, tail string, emit func(Event) error) error {
	text := join(t.stable, tail)
	*t = turn{}
	send := func(s string) error {
		return emit(Event{At: at, Result: asr.Result{Text: s, Final: true}})
	}
	if i := strings.LastIndexAny(strings.TrimRight(text, "?？"), "?？"); i >= 0 {
		_, width := utf8.DecodeRuneInString(text[i:])
		next := strings.TrimSpace(text[i+width:])
		if shortQuestion(normalize(next)) {
			if err := send(text[:i+width]); err != nil {
				return err
			}
			text = next
		}
	}
	return send(text)
}

func join(prefix, text string) string {
	if prefix == "" {
		return text
	}
	if text == "" {
		return prefix
	}
	a, _ := utf8.DecodeLastRuneInString(prefix)
	b, _ := utf8.DecodeRuneInString(text)
	if unicode.Is(unicode.Latin, a) && unicode.Is(unicode.Latin, b) {
		return prefix + " " + text
	}
	return prefix + text
}

func normalize(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) || unicode.IsPunct(r) {
			return -1
		}
		return r
	}, s)
}

func shortQuestion(text string) bool {
	switch text {
	case "为什么", "然后呢", "还有呢", "比如呢", "怎么做", "具体一点", "怎么实现的", "什么意思", "举个例子":
		return true
	}
	return false
}

func pauseFor(text string) time.Duration {
	s := normalize(text)
	if shortQuestion(s) || strings.HasSuffix(text, "？") || strings.HasSuffix(text, "?") {
		return questionPause
	}
	for _, suffix := range []string{"我想问一下", "我想问问", "请问", "比如说", "那假如说", "你刚才提到了", "那么对于这个问题", "如果这个时候"} {
		if strings.HasSuffix(s, suffix) {
			return maxPause
		}
	}
	for _, suffix := range []string{"吗", "呢", "么", "有什么区别", "怎么办", "是不是"} {
		if strings.HasSuffix(s, suffix) {
			return questionPause
		}
	}
	for _, suffix := range []string{"的情况下", "的时候", "的话", "比如", "然后", "因为", "所以", "但是", "以及", "还有", "我们现在有一个", "刚才提到的"} {
		if strings.HasSuffix(s, suffix) {
			return unfinishedPause
		}
	}
	for _, word := range []string{"如何", "怎么", "为什么", "什么", "哪些", "多少", "是否", "能否", "能不能", "有没有", "可以不可以"} {
		if strings.Contains(s, word) {
			return questionPause
		}
	}
	for _, prefix := range []string{"如果", "那如果", "假如", "假设", "比如", "假定", "当", "我想问", "你刚才提到"} {
		if strings.HasPrefix(s, prefix) {
			return unfinishedPause
		}
	}
	if strings.HasSuffix(text, "，") || strings.HasSuffix(text, ",") {
		return unfinishedPause
	}
	return statementPause
}
