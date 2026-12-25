package deepseek

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestCredentials(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Setenv("DEEPSEEK_API_KEY", "")
	if _, err := FromEnv(); err == nil {
		t.Fatal("accepted missing key")
	}
	if err := os.WriteFile(".env", []byte("DEEPSEEK_API_KEY='example'\n"), 0600); err != nil {
		t.Fatal(err)
	}
	c, err := FromEnv()
	if err != nil || c.key != "example" {
		t.Fatal("missing .env credential")
	}
	t.Setenv("DEEPSEEK_API_KEY", "from-env")
	c, err = FromEnv()
	if err != nil || c.key != "from-env" {
		t.Fatal("ignored environment")
	}
}

func mockClient(t *testing.T, handler http.HandlerFunc) *Client {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	t.Setenv("DEEPSEEK_API_KEY", "example")
	c, err := FromEnv()
	if err != nil {
		t.Fatal(err)
	}
	c.endpoint = server.URL
	return c
}

func response(finish, text string) string {
	content, _ := json.Marshal(Result{Text: text})
	return fmt.Sprintf(`{"choices":[{"finish_reason":%q,"message":{"content":%q}}]}`, finish, content)
}

func TestRetryAndCorrect(t *testing.T) {
	var calls atomic.Int32
	c := mockClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" || r.Header.Get("Authorization") != "Bearer example" || r.Header.Get("Content-Type") != "application/json" {
			t.Error("bad request")
		}
		var req struct {
			Model    string
			Messages []struct{ Role, Content string }
			Thinking struct{ Type string }
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Model != "deepseek-flash" || req.Thinking.Type != "disabled" || len(req.Messages) != 2 ||
			req.Messages[0].Role != "system" || req.Messages[1].Role != "user" || req.Messages[1].Content != `{"text":"狗语言"}` {
			t.Error("wrong payload")
		}
		if calls.Add(1) == 1 {
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		fmt.Fprint(w, response("stop", "Go 语言"))
	})
	text, err := c.Correct(t.Context(), Input{Text: "狗语言"})
	if err != nil || text.Text != "Go 语言" || calls.Load() != 2 {
		t.Fatalf("%q %v", text, err)
	}
}

func TestRejectInvalidResults(t *testing.T) {
	for _, tc := range []struct {
		code  int
		body  string
		calls int32
	}{
		{401, "example", 1}, {503, "example", 2}, {200, "example", 1}, {200, "{}", 1},
		{200, response("length", "中途截断"), 1}, {200, response("stop", " "), 1},
		{200, response("stop", "问题\n回答"), 1}, {200, response("stop", "\x1b[2K"), 1},
		{200, response("stop", strings.Repeat("回答", 20)), 1},
	} {
		var calls atomic.Int32
		c := mockClient(t, func(w http.ResponseWriter, r *http.Request) {
			calls.Add(1)
			w.WriteHeader(tc.code)
			fmt.Fprint(w, tc.body)
		})
		out, err := c.Correct(t.Context(), Input{Text: "为什么"})
		if err == nil || out != (Result{}) || strings.Contains(err.Error(), "example") || calls.Load() != tc.calls {
			t.Errorf("unexpected result for %d: %q, %v, attempts=%d", tc.code, out, err, calls.Load())
		}
	}
}

func TestDeadline(t *testing.T) {
	c := mockClient(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.(http.Flusher).Flush()
		select {
		case <-r.Context().Done():
		case <-time.After(time.Second):
		}
	})
	ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
	defer cancel()
	if _, err := c.Correct(ctx, Input{Text: "为什么"}); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatal(err)
	}
}

func TestPreserveNumbers(t *testing.T) {
	for _, out := range []string{"延迟 5 秒还是 2 秒", "延迟 2 秒还是 0.5 秒", "延迟 0.5 秒"} {
		if validCorrection("延迟0.5秒还是2秒", out) {
			t.Errorf("changed numbers accepted: %s", out)
		}
	}
	if !validCorrection("延迟0.5秒还是2秒", "延迟 0.5 秒还是 2 秒？") {
		t.Fatal("rejected punctuation")
	}
}

// Billable integration test, exclusively with synthetic questions.
func TestInterviewContext(t *testing.T) {
	if os.Getenv("SINKCAST_TEST_CONTEXT") != "1" {
		t.Skip("run make test-context")
	}
	t.Chdir("../..")
	c, err := FromEnv()
	if err != nil {
		t.Fatal(err)
	}
	var history []Turn
	for _, question := range []string{"请介绍一下 Redis 持久化中的 RDB 和 AOF。", "那这两种方式有什么区别", "咱们换个话题，讲讲你们的发布流程。", "如果发布过程中发现严重故障", "你们会怎么回滚"} {
		out, err := c.Correct(t.Context(), Input{Text: question, History: history})
		if err != nil {
			t.Fatal(err)
		}
		t.Logf("text=%s completion=%s", out.Text, out.Completion)
		if len(history) == 1 {
			if !strings.Contains(out.Completion, "RDB") || !strings.Contains(out.Completion, "AOF") || strings.Contains(out.Text, "RDB") {
				t.Errorf("missing or misplaced context: %+v", out)
			}
		} else if len(history) == 4 {
			if !strings.Contains(out.Completion, "严重故障") || !strings.Contains(out.Completion, "回滚") {
				t.Errorf("missing conditional: %+v", out)
			}
		} else if out.Completion != "" {
			t.Errorf("unnecessary expansion: %+v", out)
		}
		history = append(history, Turn{Raw: question, Corrected: out.Text})
	}
}

func TestFullHistoryAndEvidence(t *testing.T) {
	history := make([]Turn, 128)
	for i := range history {
		history[i] = Turn{Raw: fmt.Sprintf("问题 %d", i)}
	}
	history[0] = Turn{Raw: "读所和写锁", Corrected: "读锁和写锁"}
	in := Input{Text: "那这两种呢", History: history}
	c := mockClient(t, func(w http.ResponseWriter, r *http.Request) {
		var payload struct{ Messages []struct{ Content string } }
		var got Input
		if json.NewDecoder(r.Body).Decode(&payload) != nil || len(payload.Messages) != 2 ||
			json.Unmarshal([]byte(payload.Messages[1].Content), &got) != nil ||
			got.Text != in.Text || !slices.Equal(got.History, history) {
			t.Error("history was truncated or reordered")
		}
		fmt.Fprint(w, `{"choices":[{"finish_reason":"stop","message":{"content":"{\"text\":\"那这两种呢\",\"completion\":\"读锁和写锁呢？\",\"evidence\":\"读锁和写锁\"}"}}]}`)
	})
	out, err := c.Correct(t.Context(), in)
	if err != nil || out.Text != in.Text || out.Completion != "读锁和写锁呢？" {
		t.Fatalf("%+v %v", out, err)
	}
	for _, tc := range []struct{ expanded, quote string }{
		{"Redis 和 MySQL 呢？", "Redis"},
		{"不相干的问题？", "读锁和写锁"},
		{"读锁和写锁增加 30 个呢？", "读锁和写锁"},
		{"读锁和写锁\n呢？", "读锁和写锁"},
		{"读锁和写锁的答案。", "读锁和写锁"},
		{"读锁和写锁呢？", ""},
	} {
		if got := in.completion(in.Text, tc.expanded, tc.quote); got != "" {
			t.Errorf("accepted %q", got)
		}
	}
}

func TestRecheckOmission(t *testing.T) {
	const raw = "你们如何定位并修复线上问题"
	for _, recoverable := range []bool{true, false} {
		var calls atomic.Int32
		c := mockClient(t, func(w http.ResponseWriter, r *http.Request) {
			var payload struct{ Messages []struct{ Content string } }
			if json.NewDecoder(r.Body).Decode(&payload) != nil || len(payload.Messages) != 2 {
				t.Error("missing messages")
				return
			}
			second := calls.Add(1) == 2
			if strings.Contains(payload.Messages[0].Content, reviewPrompt) != second || strings.Contains(payload.Messages[1].Content, `"review_fragment":"并修复"`) != second {
				t.Error("unexpected review mode")
			}
			text := "你们如何定位线上问题？"
			if second && recoverable {
				text = raw + "？"
			}
			fmt.Fprint(w, response("stop", text))
		})
		out, err := c.Correct(t.Context(), Input{Text: raw})
		if calls.Load() != 2 || (recoverable && (err != nil || out.Text != raw+"？")) || (!recoverable && !errors.Is(err, ErrPossibleOmission)) {
			t.Fatalf("%d %+v %v", calls.Load(), out, err)
		}
	}
	if possibleOmission("使用 C P U 占用率，进行判断。", "使用CPU占用率进行判断") != "" {
		t.Error("formatting is not an omission")
	}
}
