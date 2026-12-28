package phone

import (
	"bufio"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"
)

func startViewer(t *testing.T) (*Server, string, string) {
	t.Helper()
	s, err := Listen("127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	u, err := url.Parse(s.URL())
	if err != nil || u.Fragment == "" || u.RawQuery != "" {
		t.Fatal("invalid pairing link")
	}
	return s, u.Scheme + "://" + u.Host, u.Fragment
}

func request(t *testing.T, method, target, key string, status int) *http.Response {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), method, target, nil)
	if err != nil {
		t.Fatal(err)
	}
	if key != "" {
		req.Header.Set("Authorization", "Bearer "+key)
	}
	client := &http.Client{Timeout: 4 * time.Second}
	res, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { res.Body.Close() })
	if res.StatusCode != status || res.Header.Get("Cache-Control") != "no-store" {
		t.Fatalf("unexpected HTTP response: %s, %v", res.Status, res.Header)
	}
	return res
}

func TestPairing(t *testing.T) {
	s, base, key := startViewer(t)
	_, _, other := startViewer(t)
	s.Question(1, 0, "private question")
	if key == other || s.QR() == "" {
		t.Fatal("expected unique keys and a QR code")
	}
	page := request(t, "GET", base+"/", "", 200)
	body, err := io.ReadAll(page.Body)
	if err != nil || strings.Contains(string(body), key) || strings.Contains(string(body), "private question") {
		t.Fatal("pairing page should be public and contain no interview data")
	}
	request(t, "GET", base+"/events", "", 401)
	request(t, "GET", base+"/events?token="+key, "", 401)
	request(t, "GET", base+"/events", other, 401)
	request(t, "POST", base+"/events", key, 405)
	request(t, "GET", base+"/workspace/resume.md", key, 404)
}

func readData(t *testing.T, reader *bufio.Reader) string {
	t.Helper()
	for {
		line, err := reader.ReadString('\n')
		if err != nil {
			t.Fatal(err)
		}
		if data, ok := strings.CutPrefix(line, "data: "); ok {
			return strings.TrimSpace(data)
		}
	}
}

func readSnapshot(t *testing.T, reader *bufio.Reader) []entry {
	t.Helper()
	var items []entry
	if err := json.Unmarshal([]byte(readData(t, reader)), &items); err != nil || items == nil {
		t.Fatalf("invalid snapshot: %v", err)
	}
	return items
}

func TestLiveUpdatesAndStop(t *testing.T) {
	s, base, key := startViewer(t)
	res := request(t, "GET", base+"/events", key, 200)
	r := bufio.NewReader(res.Body)
	if res.Header.Get("Content-Type") != "text/event-stream" || len(readSnapshot(t, r)) != 0 {
		t.Fatal("expected empty initial stream")
	}
	const first = "你好\n请介绍一下自己"
	s.Question(1, 1500*time.Millisecond, first)
	if items := readSnapshot(t, r); len(items) != 1 || items[0] != (entry{Number: 1, At: 1, Question: first}) {
		t.Fatalf("wrong pending question: %+v", items)
	}
	s.Question(2, 3*time.Second, "再谈谈项目")
	readSnapshot(t, r)
	s.Answer(1, "第一题的回答", "")
	if items := readSnapshot(t, r); len(items) != 2 || items[0].Answer != "第一题的回答" || items[1].Answer != "" {
		t.Fatalf("incorrect pairing: %+v", items)
	}
	s.Answer(2, "", "依据不足")
	if items := readSnapshot(t, r); items[1].Notice != "依据不足" {
		t.Fatalf("missing notice: %+v", items)
	}
	s.Close()
	if data := readData(t, r); data != "end" {
		t.Fatalf("unexpected last event: %q", data)
	}
}

func TestReconnectAndHistoryLimit(t *testing.T) {
	s, base, key := startViewer(t)
	res := request(t, "GET", base+"/events", key, 200)
	res.Body.Close()
	for n := 1; n <= historyLimit+1; n++ {
		s.Question(n, 0, "提问")
	}
	s.Answer(1, "过期的回答", "")
	s.Answer(historyLimit+1, "最新回答", "")
	reconnected := request(t, "GET", base+"/events", key, 200)
	items := readSnapshot(t, bufio.NewReader(reconnected.Body))
	if len(items) != historyLimit || items[0].Number != 2 || items[0].Answer != "" || items[historyLimit-1].Answer != "最新回答" {
		t.Fatalf("wrong history: %+v", items)
	}
}

func TestInvalidAddress(t *testing.T) {
	for _, addr := range []string{":0", "0.0.0.0:0", "8.8.8.8:80", "127.0.0.1", "[::]:0"} {
		if s, err := Listen(addr); err == nil {
			s.Close()
			t.Fatalf("unexpected listener on %s", addr)
		}
	}
}

func TestPairingRequiresAuthenticatedSnapshot(t *testing.T) {
	s, base, key := startViewer(t)
	request(t, "GET", base+"/", "", 200)
	request(t, "GET", base+"/events", "wrong", 401)
	select {
	case <-s.Paired():
		t.Fatal("unverified browser paired")
	default:
	}
	res := request(t, "GET", base+"/events", key, 200)
	readSnapshot(t, bufio.NewReader(res.Body))
	select {
	case <-s.Paired():
	case <-time.After(2 * time.Second):
		t.Fatal("authenticated browser did not pair")
	}
	res.Body.Close()
	again := request(t, "GET", base+"/events", key, 200)
	readSnapshot(t, bufio.NewReader(again.Body))
}
