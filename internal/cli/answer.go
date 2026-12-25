package cli

import (
	"context"
	"errors"
	"slices"
	"sync"
	"time"

	"github.com/haonox/SinkCast/internal/deepseek"
)

// The answer queue has its own limit so a slow response cannot occupy
// correction slots. Only the rendering goroutine consumes its results.
const answerLimit = 3

type answerFunc func(context.Context, deepseek.Question) (string, error)

type answerResult struct {
	number int
	at     time.Duration
	text   string
	err    error
}

type captionAI struct {
	correct    correctFunc
	answer     answerFunc
	showAnswer func(answerResult) error
}

type answerQueue struct {
	pending []<-chan answerResult
	count   int
}

func (q *answerQueue) next() <-chan answerResult {
	if len(q.pending) == 0 {
		return nil
	}
	return q.pending[0]
}

func (q *answerQueue) submit(ctx context.Context, group *sync.WaitGroup, ai captionAI, at time.Duration, out deepseek.Result, previous []deepseek.Turn) error {
	result := answerResult{number: q.count, at: at}
	if len(q.pending) >= answerLimit {
		result.err = errors.New("answer queue full")
		return ai.showAnswer(result)
	}
	question := deepseek.Question{
		Text: out.Text, Completion: out.Completion, Type: out.QuestionType,
		History: slices.Clone(previous),
	}
	reply := make(chan answerResult, 1)
	q.pending = append(q.pending, reply)
	group.Go(func() {
		result.text, result.err = ai.answer(ctx, question)
		reply <- result
	})
	return nil
}
