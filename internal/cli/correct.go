package cli

import (
	"context"
	"errors"
	"slices"
	"sync"
	"time"

	"github.com/haonox/SinkCast/internal/deepseek"
	"github.com/haonox/SinkCast/internal/pipeline"
)

const (
	correctionLimit = 4
	shutdownGrace   = 2 * time.Second
)

type captionRun func(context.Context, func(pipeline.Event) error) error
type correctFunc func(context.Context, deepseek.Input) (deepseek.Result, error)

type correction struct {
	result deepseek.Result
	err    error
}

type pendingCorrection struct {
	index  int
	event  pipeline.Event
	reply  chan correction
	cancel context.CancelFunc
}

// Keep rendering on one goroutine. Listen only to the oldest reply, even if
// other requests finish first. An idle audio stream never delays a reply.
func correctCaptions(ctx context.Context, run captionRun, ai captionAI,
	local func(pipeline.Event) error, final func(pipeline.Event, int, error) error) error {
	capture, stop := context.WithCancel(ctx)
	// Allow the decoder's last events through after SIGINT. Only an output
	// failure should abort the handoff while the decoder drains.
	workers, cancel := context.WithCancel(context.WithoutCancel(ctx))
	var group sync.WaitGroup
	events := make(chan pipeline.Event)
	done := make(chan error, 1)
	group.Go(func() {
		done <- run(capture, func(e pipeline.Event) error {
			select {
			case events <- e:
				return nil
			case <-workers.Done():
				return workers.Err()
			}
		})
	})
	defer func() {
		stop()
		cancel()
		group.Wait()
	}()

	// History belongs to this capture only. Assign positions on arrival,
	// so pending and failed corrections still have a place in later prompts.
	var history []deepseek.Turn
	var pending []pendingCorrection
	var answers answerQueue
	var captureErr error
	finish := func(reply correction) error {
		first := pending[0]
		pending = pending[1:]
		first.cancel()
		out := reply.result
		number := 0
		if reply.err == nil {
			if ai.answer != nil && (out.QuestionType == "general" || out.QuestionType == "personal") {
				answers.count++
				number = answers.count
			}
			history[first.index].Corrected = out.Text
			first.event.Result.Text = out.Text
			if out.Completion != "" {
				first.event.Result.Text += " 【上下文补全】" + out.Completion
			}
		}
		if err := final(first.event, number, reply.err); err != nil {
			return err
		}
		if number == 0 {
			return nil
		}
		return answers.submit(workers, &group, ai, first.event.At, out, history[:first.index])
	}
	slots := make(chan struct{}, correctionLimit)
	for done != nil || len(pending) > 0 || len(answers.pending) > 0 {
		var next <-chan correction
		if len(pending) > 0 {
			next = pending[0].reply
		}
		select {
		case captureErr = <-done:
			done = nil
			timer := time.AfterFunc(shutdownGrace, cancel)
			defer timer.Stop()
		case response := <-answers.next():
			answers.pending = answers.pending[1:]
			if err := ai.showAnswer(response); err != nil {
				return err
			}
		case result := <-next:
			if err := finish(result); err != nil {
				return err
			}
		case e := <-events:
			if err := local(e); err != nil {
				return err
			}
			if !e.Result.Final || e.Result.Text == "" {
				continue
			}
			if len(pending) == correctionLimit {
				var result correction
				select {
				case result = <-next:
				default:
					result.err = errors.New("correction queue full")
				}
				if err := finish(result); err != nil {
					return err
				}
			}
			job, abort := context.WithCancel(workers)
			reply := make(chan correction, 1)
			// Snapshot before launching the worker. The next entry may be
			// corrected while this request is still being serialized.
			in := deepseek.Input{Classify: ai.answer != nil, Text: e.Result.Text, History: slices.Clone(history)}
			pending = append(pending, pendingCorrection{len(history), e, reply, abort})
			history = append(history, deepseek.Turn{Raw: in.Text})
			group.Go(func() {
				select {
				case slots <- struct{}{}:
					defer func() { <-slots }()
				case <-job.Done():
					reply <- correction{err: job.Err()}
					return
				}
				result, err := ai.correct(job, in)
				reply <- correction{result, err}
			})
		}
	}
	return captureErr
}
