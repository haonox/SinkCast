package deepseek

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"
)

func chatResponse(w http.ResponseWriter, content string) {
	fmt.Fprintf(w, `{"choices":[{"finish_reason":"stop","message":{"content":%q}}]}`, content)
}

func TestAnswerPayloadIsolation(t *testing.T) {
	profile := Profile{Resume: "维护订单服务", Job: "后端岗位"}
	history := []Turn{{Raw: "你做过哪些系统"}}
	c := mockClient(t, func(w http.ResponseWriter, r *http.Request) {
		var payload struct{ Messages []struct{ Content string } }
		if json.NewDecoder(r.Body).Decode(&payload) != nil || len(payload.Messages) != 2 {
			t.Error("bad request")
			return
		}
		system, input := payload.Messages[0].Content, payload.Messages[1].Content
		if strings.Contains(system, profile.Resume) || strings.Contains(system, profile.Job) {
			t.Error("user material in system prompt")
		}
		if strings.Contains(system, classifyPrompt) {
			if strings.Contains(input, profile.Resume) || strings.Contains(input, profile.Job) {
				t.Error("materials sent on correction")
			}
			chatResponse(w, `{"text":"具体做了什么？","question_type":"personal"}`)
			return
		}
		var got struct {
			Profile
			Question
		}
		if system != answerPrompt || json.Unmarshal([]byte(input), &got) != nil || got.Profile != profile || got.Text != "具体做了什么？" || len(got.History) != 1 || got.History[0] != history[0] {
			t.Error("incorrect answer request")
		}
		chatResponse(w, `{"answer":"我负责维护订单服务。","evidence":["维护订单服务"]}`)
	})
	out, err := c.Correct(t.Context(), Input{Text: "具体做了什么", Classify: true, History: history})
	if err != nil || out.QuestionType != "personal" {
		t.Fatal(out, err)
	}
	answer, err := c.Answer(t.Context(), profile, Question{Text: out.Text, Type: out.QuestionType, History: history})
	if err != nil || answer != "我负责维护订单服务。" {
		t.Fatal(answer, err)
	}
}

func TestAnswerGuards(t *testing.T) {
	profile := Profile{Resume: "优化了接口，延迟降低 20%", Job: "需带过 10 人团队"}
	for _, tc := range []struct {
		kind, body string
		evidence   bool
	}{
		{"personal", `{"answer":"我带过 10 人团队。","evidence":["需带过 10 人团队"]}`, true},
		{"personal", `{"answer":"我把延迟降低了 50%。","evidence":["优化了接口，延迟降低 20%"]}`, true},
		{"personal", `{"answer":"我有开发经验。"}`, true},
		{"general", `{"answer":"我带过 10 人团队。"}`, true},
		{"personal", `{"answer":"我负责 20 个项目。","evidence":["20"]}`, true},
		{"personal", `{"answer":""}`, true},
		{"general", `{"answer":"首句\n第二句"}`, false},
		{"general", `{"answer":"\u001b[2K"}`, false},
		{"general", `{"answer":"` + strings.Repeat("好", 121) + `"}`, false},
		{"general", `{}`, false},
	} {
		c := mockClient(t, func(w http.ResponseWriter, r *http.Request) { chatResponse(w, tc.body) })
		answer, err := c.Answer(t.Context(), profile, Question{Text: "说一下", Type: tc.kind})
		if answer != "" || err == nil || errors.Is(err, ErrNoEvidence) != tc.evidence {
			t.Errorf("%q, %v", answer, err)
		}
	}
	c := mockClient(t, func(w http.ResponseWriter, r *http.Request) { t.Error("unexpected API request") })
	if _, err := c.Answer(t.Context(), Profile{}, Question{Type: "personal"}); !errors.Is(err, ErrNoEvidence) {
		t.Fatal(err)
	}
	if text, err := c.Answer(t.Context(), profile, Question{Type: "skip"}); text != "" || err != nil {
		t.Fatal(text, err)
	}
}
