package cli

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/haonox/SinkCast/internal/deepseek"
	"github.com/haonox/SinkCast/internal/output"
	"github.com/haonox/SinkCast/internal/phone"
	"github.com/haonox/SinkCast/internal/pipeline"
	"github.com/spf13/cobra"
)

func TestWorkspace(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "workspace")
	first, err := loadWorkspace(dir)
	if err != nil || first != (deepseek.Profile{}) {
		t.Fatal(first, err)
	}
	for name, text := range map[string]string{"resume.md": "我的项目", "job.md": "开发岗位"} {
		path := filepath.Join(dir, name)
		info, err := os.Stat(path)
		if err != nil || runtime.GOOS != "windows" && info.Mode().Perm() != 0600 {
			t.Fatal(name, err)
		}
		f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0600)
		if err != nil {
			t.Fatal(err)
		}
		_, writeErr := fmt.Fprintln(f, text)
		if err := errors.Join(writeErr, f.Close()); err != nil {
			t.Fatal(err)
		}
	}
	p, err := loadWorkspace(dir)
	if err != nil || p.Resume != "我的项目" || p.Job != "开发岗位" {
		t.Fatal(p, err)
	}
	if err := os.WriteFile(filepath.Join(dir, "job.md"), []byte{0xff}, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := loadWorkspace(dir); err == nil {
		t.Fatal("invalid UTF-8 accepted")
	}
	if p.Job != "开发岗位" {
		t.Fatal("profile changed during session")
	}
}

func testViewer(t *testing.T) *phone.Server {
	t.Helper()
	viewer, err := phone.Listen("127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(viewer.Close)
	return viewer
}

type phoneItem struct {
	Number                   int
	Question, Answer, Notice string
}

// Read the same initial snapshot a phone gets when it joins mid-interview.
func phoneSnapshot(t *testing.T, viewer *phone.Server) []phoneItem {
	t.Helper()
	base, token, _ := strings.Cut(viewer.URL(), "#")
	req, err := http.NewRequestWithContext(t.Context(), "GET", base+"events", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+token)
	client := &http.Client{Timeout: 3 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	line, err := bufio.NewReader(resp.Body).ReadString('\n')
	if err != nil || resp.StatusCode != http.StatusOK {
		t.Fatal(resp.Status, err)
	}
	var items []phoneItem
	if err := json.Unmarshal([]byte(strings.TrimPrefix(line, "data: ")), &items); err != nil {
		t.Fatal(err)
	}
	return items
}

// Block the first answer until the second question is corrected. Verify that
// the answer history ends at the question, even with later turns in flight.
func TestOrderedAnswers(t *testing.T) {
	var console, status bytes.Buffer
	cmd := &cobra.Command{}
	cmd.SetErr(&status)
	dir := t.TempDir()
	opts := recognitionOptions{path: filepath.Join(dir, "meeting.txt"), verbose: true, viewer: testViewer(t)}
	ready := make(chan struct{})
	ai := captionAI{
		correct: func(ctx context.Context, in deepseek.Input) (deepseek.Result, error) {
			if !in.Classify {
				t.Error("classification disabled")
			}
			switch in.Text {
			case "锁":
				return deepseek.Result{Text: "读锁和写锁", QuestionType: "general"}, nil
			case "这两个呢":
				return deepseek.Result{Text: "这两个呢？", Completion: "这两个锁有何区别？", QuestionType: "general"}, nil
			case "错误":
				return deepseek.Result{}, context.DeadlineExceeded
			default:
				return deepseek.Result{Text: in.Text, QuestionType: "skip"}, nil
			}
		},
		answer: func(ctx context.Context, q deepseek.Question) (string, error) {
			switch q.Text {
			case "读锁和写锁":
				if len(q.History) != 0 {
					t.Error("future turn in history")
				}
				select {
				case <-ready:
					return "回答甲", nil
				case <-ctx.Done():
					return "", ctx.Err()
				}
			case "这两个呢？":
				if len(q.History) != 1 || q.History[0].Corrected != "读锁和写锁" || q.Completion != "这两个锁有何区别？" {
					t.Errorf("missing context %+v", q)
				}
				close(ready)
				return "回答乙", nil
			default:
				t.Error("unexpected question", q)
				return "", nil
			}
		},
	}
	err := opts.writeCaptions(t.Context(), cmd, output.NewTerminal(&console, &status, false), ai, func(ctx context.Context, emit func(pipeline.Event) error) error {
		for _, text := range []string{"锁", "这两个呢", "错误", "再见"} {
			if err := emit(sentence(text)); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	messages := []string{"【问题 1】读锁和写锁", "【问题 2】这两个呢？", "【参考回答 1】回答甲", "【参考回答 2】回答乙"}
	previous := -1
	for _, msg := range messages {
		pos := strings.Index(console.String(), msg)
		if pos <= previous {
			t.Fatal(console.String())
		}
		previous = pos
	}
	if !strings.Contains(status.String(), "answer_ok=2 answer_skipped=0") || strings.Contains(status.String(), "回答甲") {
		t.Fatal(status.String())
	}
	if items := phoneSnapshot(t, opts.viewer); len(items) != 2 ||
		items[0] != (phoneItem{Number: 1, Question: "读锁和写锁", Answer: "回答甲"}) ||
		items[1] != (phoneItem{Number: 2, Question: "这两个呢？ 【上下文补全】这两个锁有何区别？", Answer: "回答乙"}) {
		t.Fatal(items)
	}
	for file, want := range map[string]string{"meeting.raw.txt": "锁\n这两个呢\n错误\n再见\n", "meeting.txt": "读锁和写锁\n这两个呢？ 【上下文补全】这两个锁有何区别？\n错误\n再见\n"} {
		data, err := os.ReadFile(filepath.Join(dir, file))
		if err != nil || string(data) != want {
			t.Fatal(file, string(data), err)
		}
	}
}

func TestAnswerFailuresKeepQuestions(t *testing.T) {
	var console, status bytes.Buffer
	cmd := &cobra.Command{}
	cmd.SetErr(&status)
	ai := captionAI{
		correct: func(ctx context.Context, in deepseek.Input) (deepseek.Result, error) {
			return deepseek.Result{Text: in.Text, QuestionType: "personal"}, nil
		},
		answer: func(ctx context.Context, q deepseek.Question) (string, error) {
			if q.Text == "自我介绍" {
				return "", deepseek.ErrNoEvidence
			}
			return "", context.DeadlineExceeded
		},
	}
	opts := recognitionOptions{quiet: true, viewer: testViewer(t)}
	err := opts.writeCaptions(t.Context(), cmd, output.NewTerminal(&console, &status, false), ai, func(ctx context.Context, emit func(pipeline.Event) error) error {
		if err := emit(sentence("自我介绍")); err != nil {
			return err
		}
		return emit(sentence("业绩"))
	})
	if err != nil || !strings.Contains(console.String(), "【提示 1】简历依据不足") || !strings.Contains(console.String(), "【问题 2】业绩") ||
		strings.Contains(console.String(), "参考回答") || !strings.Contains(status.String(), "skipped answer #2") {
		t.Fatal(err, console.String(), status.String())
	}
	if items := phoneSnapshot(t, opts.viewer); len(items) != 2 ||
		items[0].Notice != "简历依据不足，请按真实经历回答。" || items[1].Notice != "本题暂无参考回答。" {
		t.Fatal(items)
	}
}
