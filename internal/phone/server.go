// Package phone serves a read-only, in-memory view of one interview.
package phone

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	_ "embed"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"slices"
	"sync"
	"time"

	qrcode "github.com/skip2/go-qrcode"
)

//go:embed index.html
var page []byte

const historyLimit = 30

type entry struct {
	Number   int    `json:"number"`
	At       int    `json:"at"`
	Question string `json:"question"`
	Answer   string `json:"answer,omitempty"`
	Notice   string `json:"notice,omitempty"`
}

// Server holds only the fields rendered on the phone. Network writes happen
// in HTTP handlers, never on the transcription goroutine.
type Server struct {
	http      *http.Server
	token     string
	url       string
	mu        sync.Mutex
	items     []entry
	changed   chan struct{}
	done      chan struct{}
	closeOnce sync.Once
	paired    chan struct{}
	pairOnce  sync.Once
}

type networkKind int

const (
	ignored networkKind = iota
	wired
	wifi
)

// Prefer a physical Wi-Fi interface to Ethernet. A bridge or VPN must be
// explicitly selected to avoid advertising an unreachable Docker address.
func autoAddress() (string, error) {
	ifaces, err := net.Interfaces()
	if err != nil {
		return "", err
	}
	var ethernet string
	for _, iface := range ifaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&(net.FlagLoopback|net.FlagPointToPoint) != 0 {
			continue
		}
		kind := interfaceKind(iface)
		if kind == ignored {
			continue
		}
		addrs, err := iface.Addrs()
		if err != nil {
			continue
		}
		for _, addr := range addrs {
			p, err := netip.ParsePrefix(addr.String())
			if err != nil || !p.Addr().Is4() || !p.Addr().IsPrivate() {
				continue
			}
			host := net.JoinHostPort(p.Addr().String(), "0")
			switch {
			case kind == wifi:
				return host, nil
			case ethernet == "" && kind == wired:
				ethernet = host
			}
		}
	}
	if ethernet != "" {
		return ethernet, nil
	}
	return "", errors.New("no private Wi-Fi or Ethernet IPv4 address found, use --phone-addr IP:PORT")
}

func Listen(address string) (*Server, error) {
	if address == "" {
		auto, err := autoAddress()
		if err != nil {
			return nil, err
		}
		address = auto
	}
	addr, err := netip.ParseAddrPort(address)
	if err != nil || !addr.Addr().Is4() || (!addr.Addr().IsPrivate() && !addr.Addr().IsLoopback()) {
		return nil, errors.New("--phone-addr requires a private or loopback IPv4 address and port")
	}
	ln, err := net.Listen("tcp4", addr.String())
	if err != nil {
		return nil, err
	}
	key := make([]byte, 16)
	rand.Read(key)
	s := &Server{token: base64.RawURLEncoding.EncodeToString(key), changed: make(chan struct{}), done: make(chan struct{}), paired: make(chan struct{})}
	s.url = "http://" + ln.Addr().String() + "/#" + s.token
	s.http = &http.Server{Handler: s, ReadHeaderTimeout: 5 * time.Second, IdleTimeout: 30 * time.Second, MaxHeaderBytes: 8192}
	go s.http.Serve(ln)
	return s, nil
}

func (s *Server) URL() string { return s.url }

// Paired closes after the first authenticated event stream flushes its snapshot.
func (s *Server) Paired() <-chan struct{} { return s.paired }

// QR uses black on white even on a light terminal. The plain link is always
// available when the terminal is narrow or does not support block glyphs.
func (s *Server) QR() string {
	code, err := qrcode.New(s.url, qrcode.Medium)
	if err != nil {
		return ""
	}
	return "\x1b[97;40m" + code.ToSmallString(false) + "\x1b[0m"
}

func (s *Server) Close() {
	s.closeOnce.Do(func() {
		close(s.done)
		ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
		defer cancel()
		if s.http.Shutdown(ctx) != nil {
			s.http.Close()
		}
	})
}

func (s *Server) notify() {
	close(s.changed)
	s.changed = make(chan struct{})
}

func (s *Server) Question(number int, at time.Duration, text string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.items) == historyLimit {
		s.items = slices.Delete(s.items, 0, 1)
	}
	s.items = append(s.items, entry{Number: number, At: int(at / time.Second), Question: text})
	s.notify()
}

func (s *Server) Answer(number int, text, notice string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := len(s.items) - 1; i >= 0; i-- {
		if s.items[i].Number == number {
			s.items[i].Answer = text
			s.items[i].Notice = notice
			s.notify()
			return
		}
	}
}

func (s *Server) snapshot() ([]entry, <-chan struct{}) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]entry{}, s.items...), s.changed
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	h := w.Header()
	h.Set("Cache-Control", "no-store")
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Content-Security-Policy", "default-src 'none'; script-src 'unsafe-inline'; style-src 'unsafe-inline'; connect-src 'self'; frame-ancestors 'none'; base-uri 'none'; form-action 'none'")
	if r.Method != http.MethodGet {
		http.Error(w, "GET only", http.StatusMethodNotAllowed)
		return
	}
	switch r.URL.Path {
	case "/":
		h.Set("Content-Type", "text/html; charset=utf-8")
		w.Write(page)
	case "/events":
		if subtle.ConstantTimeCompare([]byte(r.Header.Get("Authorization")), []byte("Bearer "+s.token)) != 1 {
			http.Error(w, "Unauthorized", http.StatusUnauthorized)
			return
		}
		s.events(w, r)
	default:
		http.NotFound(w, r)
	}
}

// Send a complete bounded snapshot on connection and after changes. A slow
// reader may skip intermediate states but always catches up in one message.
func (s *Server) events(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/event-stream")
	ctl := http.NewResponseController(w)
	send := func(line string) bool {
		ctl.SetWriteDeadline(time.Now().Add(5 * time.Second))
		if _, err := fmt.Fprint(w, line+"\n\n"); err != nil {
			return false
		}
		if ctl.Flush() != nil {
			return false
		}
		ctl.SetWriteDeadline(time.Time{})
		return true
	}
	tick := time.NewTicker(10 * time.Second)
	defer tick.Stop()
	var changed <-chan struct{}
	for {
		if changed == nil {
			items, wait := s.snapshot()
			changed = wait
			data, _ := json.Marshal(items)
			if !send("data: " + string(data)) {
				return
			}
			s.pairOnce.Do(func() { close(s.paired) })
		}
		select {
		case <-r.Context().Done():
			return
		case <-s.done:
			send("data: end")
			return
		case <-changed:
			changed = nil
		case <-tick.C:
			if !send(": heartbeat") {
				return
			}
		}
	}
}
