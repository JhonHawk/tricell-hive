package viewer

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"slices"
	"strings"
	"testing"
)

// newShutdownEnv is newSrvEnv's server with a Shutdown callback that counts
// its calls.
func newShutdownEnv(t *testing.T) (*srvEnv, *int) {
	t.Helper()
	s := newSrvEnv(t)
	calls := 0
	srv, err := NewServer(ServerOptions{Store: s.store, Token: testToken, Port: testPort, Version: "test", Shutdown: func() { calls++ }})
	if err != nil {
		t.Fatal(err)
	}
	s.srv = srv
	return s, &calls
}

// authorized is a request with the server token and no Origin.
func authorized(body io.Reader) reqOpts { return reqOpts{token: testToken, body: body} }

func shutdownBody(pid int) *strings.Reader {
	return strings.NewReader(fmt.Sprintf(`{"pid":%d}`, pid))
}

func TestServerShutdownNeedsTheTokenNoOriginAndItsOwnPid(t *testing.T) {
	s, calls := newShutdownEnv(t)
	own := os.Getpid()
	for _, c := range []struct {
		name   string
		method string
		opts   reqOpts
		want   int
	}{
		{"no token", http.MethodPost, reqOpts{body: shutdownBody(own)}, http.StatusForbidden},
		{"foreign token", http.MethodPost, reqOpts{token: testToken + "-foreign", body: shutdownBody(own)}, http.StatusForbidden},
		{"the viewer's own Origin", http.MethodPost, reqOpts{token: testToken, origin: "http://" + testHost, body: shutdownBody(own)}, http.StatusForbidden},
		{"a foreign Origin", http.MethodPost, reqOpts{token: testToken, origin: "http://evil.example", body: shutdownBody(own)}, http.StatusForbidden},
		{"a foreign Host", http.MethodPost, reqOpts{token: testToken, host: "evil.example:41234", body: shutdownBody(own)}, http.StatusForbidden},
		{"GET", http.MethodGet, authorized(nil), http.StatusMethodNotAllowed},
		{"invalid JSON", http.MethodPost, reqOpts{token: testToken, body: strings.NewReader(`{"pid":`)}, http.StatusBadRequest},
		{"an unknown field", http.MethodPost, reqOpts{token: testToken, body: strings.NewReader(fmt.Sprintf(`{"pid":%d,"force":true}`, own))}, http.StatusBadRequest},
		{"no pid", http.MethodPost, reqOpts{token: testToken, body: strings.NewReader(`{}`)}, http.StatusBadRequest},
		{"trailing data", http.MethodPost, reqOpts{token: testToken, body: strings.NewReader(fmt.Sprintf(`{"pid":%d}{}`, own))}, http.StatusBadRequest},
		{"a trailing closing brace", http.MethodPost, reqOpts{token: testToken, body: strings.NewReader(fmt.Sprintf(`{"pid":%d}}`, own))}, http.StatusBadRequest},
		{"a trailing closing bracket", http.MethodPost, reqOpts{token: testToken, body: strings.NewReader(fmt.Sprintf(`{"pid":%d}]`, own))}, http.StatusBadRequest},
		{"an oversized body", http.MethodPost, reqOpts{token: testToken, body: strings.NewReader(fmt.Sprintf(`{"pid":%d}`, own) + strings.Repeat(" ", 2048))}, http.StatusBadRequest},
		{"another pid", http.MethodPost, reqOpts{token: testToken, body: shutdownBody(own + 1)}, http.StatusConflict},
	} {
		w := s.do(c.method, "/api/shutdown", c.opts)
		if w.Code != c.want {
			t.Errorf("%s: status %d, want %d", c.name, w.Code, c.want)
		}
		if strings.Contains(w.Body.String(), testToken) {
			t.Errorf("%s: the answer echoes the token", c.name)
		}
	}
	if *calls != 0 {
		t.Fatalf("a refused request shut the server down (%d calls)", *calls)
	}

	w := s.do(http.MethodPost, "/api/shutdown", reqOpts{token: testToken, body: shutdownBody(own)})
	if w.Code != http.StatusAccepted {
		t.Fatalf("authorized shutdown = %d: %s", w.Code, w.Body.String())
	}
	var got struct {
		PID      int    `json:"pid"`
		StateDir string `json:"state_dir"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got.PID != own || got.StateDir != s.state || strings.Contains(w.Body.String(), testToken) {
		t.Fatalf("authorized shutdown answered %s", w.Body.String())
	}
	if *calls != 1 {
		t.Fatalf("authorized shutdown called the callback %d times", *calls)
	}
	if w := s.do(http.MethodPost, "/api/shutdown", reqOpts{token: testToken, body: shutdownBody(own)}); w.Code != http.StatusAccepted || *calls != 1 {
		t.Fatalf("a repeated shutdown = %d with %d calls, want 202 and one call", w.Code, *calls)
	}
}

func TestServerAnnouncesShutdownOnlyWithACallback(t *testing.T) {
	capabilities := func(s *srvEnv) []string {
		t.Helper()
		w := s.do(http.MethodGet, "/api/health", authorized(nil))
		var h struct {
			Capabilities []string `json:"capabilities"`
		}
		if err := json.Unmarshal(w.Body.Bytes(), &h); err != nil {
			t.Fatal(err)
		}
		return h.Capabilities
	}
	with, _ := newShutdownEnv(t)
	if got := capabilities(with); !slices.Contains(got, "shutdown") {
		t.Fatalf("capabilities with a callback = %v, want shutdown", got)
	}
	without := newSrvEnv(t)
	if got := capabilities(without); slices.Contains(got, "shutdown") {
		t.Fatalf("capabilities without a callback = %v", got)
	}
	if w := without.do(http.MethodPost, "/api/shutdown", reqOpts{token: testToken, body: shutdownBody(os.Getpid())}); w.Code != http.StatusNotFound {
		t.Fatalf("shutdown on a server without a callback = %d, want 404", w.Code)
	}
}
