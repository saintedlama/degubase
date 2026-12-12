package http

import (
	"encoding/json"
	"errors"
	nethttp "net/http"
	"net/http/httptest"
	"testing"
)

func TestRespond(t *testing.T) {
	w := httptest.NewRecorder()
	Respond(w, nethttp.StatusCreated, map[string]string{"id": "42"})

	if got := w.Code; got != nethttp.StatusCreated {
		t.Errorf("status = %d, want %d", got, nethttp.StatusCreated)
	}
	if got := w.Header().Get("Content-Type"); got != "application/json" {
		t.Errorf("Content-Type = %q, want %q", got, "application/json")
	}

	var body map[string]string
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	if got := body["id"]; got != "42" {
		t.Errorf("body id = %q, want %q", got, "42")
	}
}

func TestErrorResponses(t *testing.T) {
	tests := []struct {
		name   string
		handle func(nethttp.ResponseWriter)
		status int
		code   string
		msg    string
	}{
		{
			name:   "not found",
			handle: NotFound,
			status: nethttp.StatusNotFound,
			code:   "not_found",
			msg:    "not found",
		},
		{
			name:   "bad request",
			handle: func(w nethttp.ResponseWriter) { BadRequest(w, "invalid payload") },
			status: nethttp.StatusBadRequest,
			code:   "bad_request",
			msg:    "invalid payload",
		},
		{
			name:   "internal error",
			handle: func(w nethttp.ResponseWriter) { InternalErr(w, errors.New("boom")) },
			status: nethttp.StatusInternalServerError,
			code:   "internal_error",
			msg:    "boom",
		},
		{
			name:   "forbidden",
			handle: Forbidden,
			status: nethttp.StatusForbidden,
			code:   "forbidden",
			msg:    "forbidden",
		},
		{
			name:   "unauthorized",
			handle: Unauthorized,
			status: nethttp.StatusUnauthorized,
			code:   "unauthorized",
			msg:    "authentication required",
		},
		{
			name:   "custom respond err",
			handle: func(w nethttp.ResponseWriter) { RespondErr(w, nethttp.StatusTeapot, "teapot", "short and stout") },
			status: nethttp.StatusTeapot,
			code:   "teapot",
			msg:    "short and stout",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := httptest.NewRecorder()
			tt.handle(w)

			if got := w.Code; got != tt.status {
				t.Errorf("status = %d, want %d", got, tt.status)
			}
			if got := w.Header().Get("Content-Type"); got != "application/json" {
				t.Errorf("Content-Type = %q, want %q", got, "application/json")
			}

			var body ErrorResponse
			if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
				t.Fatalf("decode body: %v", err)
			}
			if body.Code != tt.code {
				t.Errorf("code = %q, want %q", body.Code, tt.code)
			}
			if body.Error != tt.msg {
				t.Errorf("error = %q, want %q", body.Error, tt.msg)
			}
		})
	}
}
