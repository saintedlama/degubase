package mcp

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	httplib "github.com/saintedlama/degubase/internal/infrastructure/http"
	"github.com/saintedlama/degubase/internal/models"
)

func withWorkspace(r *http.Request, ws *models.Workspace) *http.Request {
	return r.WithContext(context.WithValue(r.Context(), httplib.CtxWorkspace, ws))
}

func addSession(h *Handler, id string, buffer int) chan []byte {
	ch := make(chan []byte, buffer)
	h.mu.Lock()
	h.sessions[id] = &session{ch: ch}
	h.mu.Unlock()
	return ch
}

func TestNewSessionID(t *testing.T) {
	first := newSessionID()
	second := newSessionID()

	if len(first) != 32 {
		t.Errorf("session id length = %d, want 32", len(first))
	}
	if first == second {
		t.Error("two session ids are identical")
	}
	for _, r := range first {
		if !strings.ContainsRune("0123456789abcdef", r) {
			t.Errorf("session id contains non-hex character %q", r)
			break
		}
	}
}

func TestSafeArgs(t *testing.T) {
	if got := string(safeArgs(nil)); got != "{}" {
		t.Errorf("safeArgs(nil) = %q, want {}", got)
	}
	if got := string(safeArgs(json.RawMessage(`{"a":1}`))); got != `{"a":1}` {
		t.Errorf("safeArgs = %q, want passthrough", got)
	}
}

func TestSSEDisabledWorkspace(t *testing.T) {
	env := newEnv(t)
	ws := *env.ws
	ws.MCPEnabled = false

	w := httptest.NewRecorder()
	env.h.SSE(w, withWorkspace(httptest.NewRequest(http.MethodGet, "/sse", nil), &ws))

	if w.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want 403", w.Code)
	}
}

type flushlessWriter struct {
	header http.Header
	buf    bytes.Buffer
	status int
}

func (w *flushlessWriter) Header() http.Header {
	if w.header == nil {
		w.header = make(http.Header)
	}
	return w.header
}

func (w *flushlessWriter) Write(p []byte) (int, error) { return w.buf.Write(p) }
func (w *flushlessWriter) WriteHeader(status int)      { w.status = status }

func TestSSEWithoutFlusher(t *testing.T) {
	env := newEnv(t)
	env.ws.MCPEnabled = true

	w := &flushlessWriter{}
	env.h.SSE(w, withWorkspace(httptest.NewRequest(http.MethodGet, "/sse", nil), env.ws))

	if w.status != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500", w.status)
	}
}

func TestMessageErrors(t *testing.T) {
	env := newEnv(t)
	env.ws.MCPEnabled = true

	t.Run("mcp disabled", func(t *testing.T) {
		ws := *env.ws
		ws.MCPEnabled = false
		req := withWorkspace(httptest.NewRequest(http.MethodPost, "/message", strings.NewReader(`{}`)), &ws)
		w := httptest.NewRecorder()
		env.h.Message(w, req)

		if w.Code != http.StatusForbidden {
			t.Fatalf("status = %d, want 403", w.Code)
		}
	})

	t.Run("unknown session", func(t *testing.T) {
		req := withWorkspace(httptest.NewRequest(http.MethodPost, "/message?sessionId=nope", strings.NewReader(`{}`)), env.ws)
		w := httptest.NewRecorder()
		env.h.Message(w, req)

		if w.Code != http.StatusGone {
			t.Fatalf("status = %d, want 410", w.Code)
		}
	})

	t.Run("invalid json", func(t *testing.T) {
		addSession(env.h, "invalid-json", 1)
		req := withWorkspace(httptest.NewRequest(http.MethodPost, "/message?sessionId=invalid-json", strings.NewReader("{")), env.ws)
		w := httptest.NewRecorder()
		env.h.Message(w, req)

		if w.Code != http.StatusBadRequest {
			t.Fatalf("status = %d, want 400", w.Code)
		}
	})

	t.Run("notification", func(t *testing.T) {
		ch := addSession(env.h, "notification", 1)
		body := `{"jsonrpc":"2.0","method":"notifications/initialized"}`
		req := withWorkspace(httptest.NewRequest(http.MethodPost, "/message?sessionId=notification", strings.NewReader(body)), env.ws)
		w := httptest.NewRecorder()
		env.h.Message(w, req)

		if w.Code != http.StatusAccepted {
			t.Fatalf("status = %d, want 202", w.Code)
		}
		if len(ch) != 0 {
			t.Error("notification queued a response")
		}
	})

	t.Run("session buffer full", func(t *testing.T) {
		addSession(env.h, "full", 0)
		body := `{"jsonrpc":"2.0","id":1,"method":"ping"}`
		req := withWorkspace(httptest.NewRequest(http.MethodPost, "/message?sessionId=full", strings.NewReader(body)), env.ws)
		w := httptest.NewRecorder()
		env.h.Message(w, req)

		if w.Code != http.StatusServiceUnavailable {
			t.Fatalf("status = %d, want 503", w.Code)
		}
	})

	t.Run("dispatches and queues response", func(t *testing.T) {
		ch := addSession(env.h, "success", 1)
		body := `{"jsonrpc":"2.0","id":1,"method":"ping"}`
		req := withWorkspace(httptest.NewRequest(http.MethodPost, "/message?sessionId=success", strings.NewReader(body)), env.ws)
		w := httptest.NewRecorder()
		env.h.Message(w, req)

		if w.Code != http.StatusAccepted {
			t.Fatalf("status = %d, want 202", w.Code)
		}
		if len(ch) != 1 {
			t.Fatalf("queued responses = %d, want 1", len(ch))
		}
		var resp jsonRPCResponse
		if err := json.Unmarshal(<-ch, &resp); err != nil {
			t.Fatalf("decode response: %v", err)
		}
		if resp.Error != nil {
			t.Fatalf("unexpected error response: %+v", resp.Error)
		}
	})
}

func readSSEEvent(t *testing.T, reader *bufio.Reader) (event, data string) {
	t.Helper()
	for {
		line, err := reader.ReadString('\n')
		if err != nil {
			t.Fatalf("read sse stream: %v", err)
		}
		line = strings.TrimRight(line, "\r\n")
		switch {
		case strings.HasPrefix(line, "event: "):
			event = strings.TrimPrefix(line, "event: ")
		case strings.HasPrefix(line, "data: "):
			return event, strings.TrimPrefix(line, "data: ")
		}
	}
}

func TestSSEStreamRoundTrip(t *testing.T) {
	env := newEnv(t)
	env.ws.MCPEnabled = true

	mux := http.NewServeMux()
	mux.HandleFunc("/sse", func(w http.ResponseWriter, r *http.Request) {
		env.h.SSE(w, withWorkspace(r, env.ws))
	})
	mux.HandleFunc("/message", func(w http.ResponseWriter, r *http.Request) {
		env.h.Message(w, withWorkspace(r, env.ws))
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	resp, err := http.Get(srv.URL + "/sse")
	if err != nil {
		t.Fatalf("GET /sse: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("sse status = %d, want 200", resp.StatusCode)
	}
	if ct := resp.Header.Get("Content-Type"); ct != "text/event-stream" {
		t.Errorf("Content-Type = %q, want text/event-stream", ct)
	}

	reader := bufio.NewReader(resp.Body)
	event, endpoint := readSSEEvent(t, reader)
	if event != "endpoint" {
		t.Fatalf("first event = %q, want endpoint", event)
	}
	parsed, err := url.Parse(endpoint)
	if err != nil {
		t.Fatalf("parse endpoint URL: %v", err)
	}
	sessionID := parsed.Query().Get("sessionId")
	if sessionID == "" {
		t.Fatalf("endpoint %q has no sessionId", endpoint)
	}

	body := `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`
	msgResp, err := http.Post(srv.URL+"/message?sessionId="+sessionID, "application/json", strings.NewReader(body))
	if err != nil {
		t.Fatalf("POST /message: %v", err)
	}
	msgResp.Body.Close()
	if msgResp.StatusCode != http.StatusAccepted {
		t.Fatalf("message status = %d, want 202", msgResp.StatusCode)
	}

	event, data := readSSEEvent(t, reader)
	if event != "message" {
		t.Fatalf("second event = %q, want message", event)
	}
	var rpcResp jsonRPCResponse
	if err := json.Unmarshal([]byte(data), &rpcResp); err != nil {
		t.Fatalf("decode message event: %v", err)
	}
	result, ok := rpcResp.Result.(map[string]any)
	if !ok {
		t.Fatalf("result type = %T, want object", rpcResp.Result)
	}
	tools, ok := result["tools"].([]any)
	if !ok || len(tools) != 23 {
		t.Fatalf("tools = %v, want 23 manifests", result["tools"])
	}

	// Closing the stream cancels the request context and removes the session.
	resp.Body.Close()
	deadline := time.Now().Add(2 * time.Second)
	for {
		env.h.mu.Lock()
		n := len(env.h.sessions)
		env.h.mu.Unlock()
		if n == 0 {
			break
		}
		if time.Now().After(deadline) {
			t.Errorf("session was not cleaned up, %d remaining", n)
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
}
