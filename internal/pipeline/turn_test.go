package pipeline

import (
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/haonox/SinkCast/internal/asr"
)

func TestPauseFor(t *testing.T) {
	for text, want := range map[string]time.Duration{
		"那假如说……": maxPause, "我想问一下，": maxPause, "你刚才提到了": maxPause,
		"比如说我们现在有一个": unfinishedPause, "在高并发的情况下": unfinishedPause,
		"如果数据库的负载并不高":  unfinishedPause,
		"好的，今天的面试就到这里": statementPause,
		"为什么":          questionPause, "然后呢": questionPause, "具体一点": questionPause,
		"请问你是怎么实现的": questionPause, "如果数据库负载并不高，你会如何排查性能问题": questionPause,
	} {
		if got := pauseFor(text); got != want {
			t.Errorf("%q: got %v, want %v", text, got, want)
		}
	}
}

func TestAudioClockAndContinuation(t *testing.T) {
	var state turn
	var events []Event
	emit := func(e Event) error { events = append(events, e); return nil }
	update := func(ms int, rms float64, text string, final bool) {
		t.Helper()
		if err := state.update(time.Duration(ms)*time.Millisecond, rms, asr.Result{Text: text, Final: final}, emit); err != nil {
			t.Fatal(err)
		}
	}
	update(1000, 0.1, "我想问", false)
	update(2200, 0, "我想问一下", true)
	update(3980, 0, "", false)
	// Speech resumes before the original deadline, with a later ASR preview.
	update(4000, 0.05, "", false)
	update(4700, 0.01, "怎么", false)
	update(5000, 0.05, "怎么做", false)
	update(6000, 0, "怎么做", true)
	update(6180, 0, "", false)
	update(6200, 0, "", false)
	update(120000, 0, "", false)
	var got []string
	for _, e := range events {
		if e.Result.Final && e.At != 6200*time.Millisecond {
			t.Fatalf("early or duplicate final: %+v", e)
		}
		got = append(got, e.Result.Text)
	}
	want := []string{"我想问", "我想问一下", "我想问一下怎么", "我想问一下怎么做", "我想问一下怎么做"}
	if !reflect.DeepEqual(got, want) || !events[len(events)-1].Result.Final {
		t.Fatal(events)
	}
}

func TestPendingFlush(t *testing.T) {
	for _, tc := range []struct {
		head, tail string
		want       []string
	}{
		{"我想问一下", "", []string{"我想问一下"}},
		{"已经关", "闭了", []string{"已经关闭了"}},
		{"使用 Go", "Channel", []string{"使用 Go Channel"}},
		{"你是如何解决的？", "为什么？", []string{"你是如何解决的？", "为什么？"}},
	} {
		state := turn{stable: tc.head, preview: "临时"}
		var got []string
		err := state.flush(time.Second, tc.tail, func(e Event) error {
			if !e.Result.Final {
				t.Fatal(e)
			}
			got = append(got, e.Result.Text)
			return nil
		})
		if err != nil || !reflect.DeepEqual(got, tc.want) || state != (turn{}) {
			t.Fatal(got, err, state)
		}
	}
}

func TestBufferDoesNotCrossGap(t *testing.T) {
	frames := make(chan packet, 2)
	frames <- packet{at: 20 * time.Millisecond}
	frames <- packet{at: time.Second}
	close(frames)
	d := &fakeDecoder{accept: func([]float32) asr.Result { return asr.Result{Text: "如果", Final: true} }}
	var got []string
	err := decode(frames, d, func(e Event) error {
		if e.Skipped != 0 {
			got = append(got, "gap")
		}
		if e.Result.Final {
			got = append(got, e.Result.Text)
		}
		return nil
	})
	if err != nil || !reflect.DeepEqual(got, []string{"如果末句", "gap", "如果末句"}) {
		t.Fatal(got, err)
	}
}

func TestNoiseCannotDelayIndefinitely(t *testing.T) {
	var state turn
	failure := errors.New("write failed")
	emit := func(e Event) error {
		if e.Result.Final {
			return failure
		}
		return nil
	}
	if err := state.update(time.Second, .02, asr.Result{Text: "如果", Final: true}, emit); err != nil {
		t.Fatal(err)
	}
	if err := state.update(time.Second+maxPause, .02, asr.Result{}, emit); err != failure {
		t.Fatal(err)
	}
}
