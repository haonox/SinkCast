// Package deepseek corrects interview questions and generates optional reference answers.
package deepseek

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/joho/godotenv"
)

type Client struct {
	key, endpoint string
	http          *http.Client
}

// FromEnv is called only for --ai. Never expose parser errors containing .env lines.
func FromEnv() (*Client, error) {
	const name = "DEEPSEEK_API_KEY"
	key := strings.TrimSpace(os.Getenv(name))
	if key == "" {
		values, err := godotenv.Read(".env")
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return nil, errors.New("cannot read or parse .env")
		}
		key = strings.TrimSpace(values[name])
	}
	if key == "" {
		return nil, errors.New("--ai requires DEEPSEEK_API_KEY in the environment or .env")
	}
	return &Client{
		key: key, endpoint: "https://api.deepseek.com/chat/completions",
		http: &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }},
	}, nil
}

func (c *Client) Correct(ctx context.Context, in Input) (Result, error) {
	ctx, cancel := context.WithTimeout(ctx, 6*time.Second)
	defer cancel()
	instructions := prompt
	if in.Classify {
		instructions += "\n" + classifyPrompt
	}
	data := struct {
		Input
		Review string `json:"review_fragment,omitempty"`
	}{Input: in}
	for attempt := 0; ; attempt++ {
		var out struct {
			Result
			Evidence string `json:"evidence"`
		}
		retry, err := c.complete(ctx, instructions, data, 2048, &out)
		if ctx.Err() != nil {
			return Result{}, ctx.Err()
		}
		if err == nil {
			if !validCorrection(in.Text, out.Text) {
				return Result{}, errors.New("invalid DeepSeek correction")
			}
			out.Text = strings.TrimSpace(out.Text)
			fragment := possibleOmission(in.Text, out.Text)
			if fragment == "" {
				out.Completion = in.completion(out.Text, out.Completion, out.Evidence)
				return out.Result, nil
			}
			if attempt > 0 {
				return Result{}, ErrPossibleOmission
			}
			data.Review = fragment
			instructions += "\n" + reviewPrompt
			continue
		}
		if !retry || attempt > 0 {
			return Result{}, err
		}
		select {
		case <-ctx.Done():
			return Result{}, ctx.Err()
		case <-time.After(250 * time.Millisecond):
		}
	}
}

// complete handles the shared JSON transport. Only transient failures are retryable.
func (c *Client) complete(ctx context.Context, instructions string, payload any, maxTokens int, out any) (bool, error) {
	input, err := json.Marshal(payload)
	if err != nil {
		return false, err
	}
	body, err := json.Marshal(map[string]any{
		"model":           "deepseek-flash",
		"thinking":        map[string]string{"type": "disabled"},
		"response_format": map[string]string{"type": "json_object"},
		"max_tokens":      maxTokens,
		"temperature":     0,
		"messages": []map[string]string{
			{"role": "system", "content": instructions},
			{"role": "user", "content": string(input)},
		},
	})
	if err != nil {
		return false, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.endpoint, bytes.NewReader(body))
	if err != nil {
		return false, errors.New("invalid DeepSeek request")
	}
	req.Header.Set("Authorization", "Bearer "+c.key)
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.http.Do(req)
	if err != nil {
		return true, errors.New("DeepSeek connection failed")
	}
	defer resp.Body.Close()
	if code := resp.StatusCode; code != http.StatusOK {
		return code == 429 || code >= 500, fmt.Errorf("DeepSeek HTTP %d", code)
	}
	const limit = 64 << 10
	data, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil {
		return true, errors.New("DeepSeek read failed")
	}
	var response struct {
		Choices []struct {
			Finish  string `json:"finish_reason"`
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}
	if len(data) > limit || !utf8.Valid(data) || json.Unmarshal(data, &response) != nil || len(response.Choices) != 1 {
		return false, errors.New("invalid DeepSeek response")
	}
	choice := response.Choices[0]
	if choice.Finish != "stop" || json.Unmarshal([]byte(choice.Message.Content), out) != nil {
		return false, errors.New("invalid DeepSeek response")
	}
	return false, nil
}

// ErrPossibleOmission tells the caller to keep the original utterance.
var ErrPossibleOmission = errors.New("possible omission in DeepSeek correction")

// Locate the changed region for a single recheck. A contraction of at least
// three letters and 10% of the input can indicate a missing phrase.
func possibleOmission(raw, corrected string) string {
	letters := func(s string) []rune {
		return []rune(strings.Map(func(r rune) rune {
			if unicode.IsLetter(r) || unicode.IsDigit(r) {
				return unicode.ToLower(r)
			}
			return -1
		}, s))
	}
	a, b := letters(raw), letters(corrected)
	missing := len(a) - len(b)
	if missing < 3 || missing*10 < len(a) {
		return ""
	}
	for len(b) > 0 && a[0] == b[0] {
		a, b = a[1:], b[1:]
	}
	for len(b) > 0 && a[len(a)-1] == b[len(b)-1] {
		a, b = a[:len(a)-1], b[:len(b)-1]
	}
	return string(a)
}

var numbers = regexp.MustCompile(`[0-9]+(?:[.][0-9]+)?`)

func singleLine(text string) bool {
	return strings.TrimSpace(text) != "" && strings.IndexFunc(text, func(r rune) bool {
		return unicode.IsControl(r) || unicode.In(r, unicode.Cf, unicode.Zl, unicode.Zp)
	}) < 0
}

// Check explicit numbers and reject obvious expansions or omissions.
func validCorrection(original, text string) bool {
	if !singleLine(text) {
		return false
	}
	n, m := utf8.RuneCountInString(original), utf8.RuneCountInString(text)
	if m > 2*n+4 || 3*m < n {
		return false
	}
	return slices.Equal(numbers.FindAllString(original, -1), numbers.FindAllString(text, -1))
}
