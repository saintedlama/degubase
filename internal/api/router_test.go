package api

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/saintedlama/degubase/internal/automation"
	"github.com/saintedlama/degubase/internal/infrastructure/store"
	"github.com/saintedlama/degubase/internal/jobs"
	"github.com/saintedlama/degubase/internal/records"
	"github.com/saintedlama/degubase/internal/snapshots"
)

func TestServiceDesc(t *testing.T) {
	handler := serviceDesc(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))

	w := httptest.NewRecorder()
	handler.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/health", nil))

	if got, want := w.Header().Get("Link"), `</api/docs/swagger.json>; rel="service-desc"`; got != want {
		t.Errorf("Link = %q, want %q", got, want)
	}
}

func TestAPIDocsLanding(t *testing.T) {
	w := httptest.NewRecorder()
	apiDocsLanding(w, httptest.NewRequest(http.MethodGet, "/api/docs", nil))

	if w.Code != http.StatusOK {
		t.Errorf("status = %d, want 200", w.Code)
	}
	if got := w.Header().Get("Content-Type"); got != "text/html; charset=utf-8" {
		t.Errorf("Content-Type = %q, want text/html", got)
	}
	if !strings.Contains(w.Body.String(), "DeguBase API") {
		t.Errorf("body does not contain docs title: %q", w.Body.String())
	}
}

func TestSPAHandler(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "index.html"), []byte("INDEX"), 0o600); err != nil {
		t.Fatalf("write index.html: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "app.js"), []byte("ASSET"), 0o600); err != nil {
		t.Fatalf("write app.js: %v", err)
	}
	handler := spaHandler(dir)

	tests := []struct {
		name     string
		path     string
		wantCode int
		wantBody string
	}{
		{"root serves index", "/", http.StatusOK, "INDEX"},
		{"existing asset", "/app.js", http.StatusOK, "ASSET"},
		{"unknown path falls back to index", "/missing/page", http.StatusOK, "INDEX"},
		{"api path is not handled by the spa", "/api/nope", http.StatusNotFound, ""},
		{"path traversal is rejected", "/../../secret", http.StatusBadRequest, ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := httptest.NewRecorder()
			handler.ServeHTTP(w, httptest.NewRequest(http.MethodGet, tt.path, nil))

			if w.Code != tt.wantCode {
				t.Fatalf("status = %d, want %d", w.Code, tt.wantCode)
			}
			if tt.wantBody != "" && w.Body.String() != tt.wantBody {
				t.Errorf("body = %q, want %q", w.Body.String(), tt.wantBody)
			}
		})
	}
}

func TestSPAHandlerPWAHeaders(t *testing.T) {
	dir := t.TempDir()
	assetsDir := filepath.Join(dir, "assets")
	if err := os.MkdirAll(assetsDir, 0o755); err != nil {
		t.Fatalf("mkdir assets: %v", err)
	}
	files := map[string]string{
		"index.html":          "INDEX",
		"site.webmanifest":    `{"name":"DeguBase"}`,
		"sw.js":               "// sw",
		"assets/app-12345.js": "JS",
		"assets/logo.svg":     "<svg/>",
	}
	for rel, content := range files {
		if err := os.WriteFile(filepath.Join(dir, filepath.FromSlash(rel)), []byte(content), 0o600); err != nil {
			t.Fatalf("write %s: %v", rel, err)
		}
	}

	handler := spaHandler(dir)

	cases := []struct {
		path            string
		wantCode        int
		wantCache       string
		wantContentType string
	}{
		{"/", http.StatusOK, "no-cache", ""},
		{"/index.html", http.StatusMovedPermanently, "no-cache", ""},
		{"/missing/route", http.StatusOK, "no-cache", ""},
		{"/sw.js", http.StatusOK, "no-cache", ""},
		{"/site.webmanifest", http.StatusOK, "no-cache", "application/manifest+json; charset=utf-8"},
		{"/assets/app-12345.js", http.StatusOK, "public, max-age=31536000, immutable", ""},
		{"/assets/logo.svg", http.StatusOK, "", ""},
	}

	for _, tc := range cases {
		t.Run(tc.path, func(t *testing.T) {
			w := httptest.NewRecorder()
			handler.ServeHTTP(w, httptest.NewRequest(http.MethodGet, tc.path, nil))
			if w.Code != tc.wantCode {
				t.Fatalf("status = %d, want %d", w.Code, tc.wantCode)
			}
			if got := w.Header().Get("Cache-Control"); got != tc.wantCache {
				t.Errorf("Cache-Control = %q, want %q", got, tc.wantCache)
			}
			if tc.wantContentType != "" {
				if got := w.Header().Get("Content-Type"); got != tc.wantContentType {
					t.Errorf("Content-Type = %q, want %q", got, tc.wantContentType)
				}
			}
		})
	}
}

func newRouterTestServer(t *testing.T, disableAuth bool, uiDir string, withAdminRoutes bool) *httptest.Server {
	t.Helper()
	st, err := store.New(":memory:")
	if err != nil {
		t.Fatalf("store.New: %v", err)
	}
	t.Cleanup(func() { _ = st.DB().Close() })

	var snap *snapshots.Handler
	var jobsHandler *jobs.Handler
	if withAdminRoutes {
		snap = &snapshots.Handler{
			DB:           st.DB(),
			DBPath:       filepath.Join(t.TempDir(), "degubase.db"),
			SnapshotDir:  t.TempDir(),
			MaxSnapshots: 1,
			Shutdown:     func() {},
		}
		jobsHandler = &jobs.Handler{Store: jobs.NewSQLite(st.DB())}
	}

	router := NewRouter(st.DB(), nil, records.UploadConfig{}, uiDir, []byte("router-test-secret"), disableAuth, snap, jobsHandler, automation.HTTPPolicy{})
	srv := httptest.NewServer(router)
	t.Cleanup(srv.Close)
	return srv
}

func doRequest(t *testing.T, method, url string, body any, cookie *http.Cookie) (int, []byte, []*http.Cookie) {
	t.Helper()

	var reader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			t.Fatalf("marshal body: %v", err)
		}
		reader = bytes.NewReader(raw)
	}

	req, err := http.NewRequest(method, url, reader)
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if cookie != nil {
		req.AddCookie(cookie)
	}

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("%s %s: %v", method, url, err)
	}
	defer resp.Body.Close()

	data, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read response body: %v", err)
	}
	return resp.StatusCode, data, resp.Cookies()
}

func TestNewRouterAuthDisabled(t *testing.T) {
	uiDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(uiDir, "index.html"), []byte("INDEX"), 0o600); err != nil {
		t.Fatalf("write index.html: %v", err)
	}
	srv := newRouterTestServer(t, true, uiDir, true)

	tests := []struct {
		name     string
		method   string
		path     string
		body     any
		wantCode int
	}{
		{"health", http.MethodGet, "/api/health", nil, http.StatusOK},
		{"docs landing", http.MethodGet, "/api/doc", nil, http.StatusOK},
		{"docs alias", http.MethodGet, "/api/docs", nil, http.StatusOK},
		{"setup status", http.MethodGet, "/api/auth/setup", nil, http.StatusOK},
		{"current user", http.MethodGet, "/api/auth/me", nil, http.StatusOK},
		{"login disabled", http.MethodPost, "/api/auth/login", map[string]string{"username": "a", "password": "b"}, http.StatusNotFound},
		{"logout disabled", http.MethodPost, "/api/auth/logout", nil, http.StatusNotFound},
		{"list workspaces", http.MethodGet, "/api/workspaces", nil, http.StatusOK},
		{"create workspace", http.MethodPost, "/api/workspaces", map[string]string{"name": "Engineering"}, http.StatusCreated},
		{"get workspace", http.MethodGet, "/api/workspaces/ENGI", nil, http.StatusOK},
		{"missing workspace", http.MethodGet, "/api/workspaces/NOPE", nil, http.StatusNotFound},
		{"missing table", http.MethodGet, "/api/workspaces/ENGI/tables/NOPE", nil, http.StatusNotFound},
		{"admin jobs", http.MethodGet, "/api/admin/jobs", nil, http.StatusOK},
		{"admin snapshots", http.MethodGet, "/api/admin/snapshots", nil, http.StatusOK},
		{"admin users disabled", http.MethodGet, "/api/admin/users", nil, http.StatusNotFound},
		{"spa index", http.MethodGet, "/", nil, http.StatusOK},
		{"spa api guard", http.MethodGet, "/api/does-not-exist", nil, http.StatusNotFound},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			code, body, _ := doRequest(t, tt.method, srv.URL+tt.path, tt.body, nil)
			if code != tt.wantCode {
				t.Fatalf("%s %s: status = %d, want %d (body %s)", tt.method, tt.path, code, tt.wantCode, body)
			}
		})
	}
}

func TestNewRouterAuthEnabled(t *testing.T) {
	srv := newRouterTestServer(t, false, "", false)

	if code, _, _ := doRequest(t, http.MethodGet, srv.URL+"/api/workspaces", nil, nil); code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated request status = %d, want 401", code)
	}

	code, body, _ := doRequest(t, http.MethodGet, srv.URL+"/api/auth/setup", nil, nil)
	if code != http.StatusOK || !strings.Contains(string(body), `"setup_required":true`) {
		t.Fatalf("setup status = %d %s, want 200 with setup_required=true", code, body)
	}

	code, body, cookies := doRequest(t, http.MethodPost, srv.URL+"/api/auth/login",
		map[string]string{"username": "admin", "password": "secret"}, nil)
	if code != http.StatusOK {
		t.Fatalf("login status = %d, want 200 (body %s)", code, body)
	}
	if len(cookies) != 1 {
		t.Fatalf("login returned %d cookies, want 1", len(cookies))
	}
	adminCookie := cookies[0]

	var user struct {
		ID       int64  `json:"id"`
		Username string `json:"username"`
		IsAdmin  bool   `json:"is_admin"`
	}
	if err := json.Unmarshal(body, &user); err != nil {
		t.Fatalf("decode login response: %v", err)
	}
	if user.Username != "admin" || !user.IsAdmin {
		t.Errorf("login user = %+v, want admin", user)
	}

	tests := []struct {
		name     string
		method   string
		path     string
		body     any
		cookie   *http.Cookie
		wantCode int
	}{
		{"current user", http.MethodGet, "/api/auth/me", nil, adminCookie, http.StatusOK},
		{"list workspaces", http.MethodGet, "/api/workspaces", nil, adminCookie, http.StatusOK},
		{"create workspace", http.MethodPost, "/api/workspaces", map[string]string{"name": "Engineering"}, adminCookie, http.StatusCreated},
		{"list admin users", http.MethodGet, "/api/admin/users", nil, adminCookie, http.StatusOK},
		{"list tokens", http.MethodGet, "/api/workspaces/ENGI/tokens", nil, adminCookie, http.StatusOK},
		{"logout", http.MethodPost, "/api/auth/logout", nil, adminCookie, http.StatusNoContent},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			code, body, _ := doRequest(t, tt.method, srv.URL+tt.path, tt.body, tt.cookie)
			if code != tt.wantCode {
				t.Fatalf("%s %s: status = %d, want %d (body %s)", tt.method, tt.path, code, tt.wantCode, body)
			}
		})
	}

	// Create an API token scoped to ENGI and check the workspace boundary.
	code, body, _ = doRequest(t, http.MethodPost, srv.URL+"/api/workspaces/ENGI/tokens",
		map[string]string{"name": "agent"}, adminCookie)
	if code != http.StatusCreated {
		t.Fatalf("create token status = %d, want 201 (body %s)", code, body)
	}
	var tokenResponse struct {
		Token string `json:"token"`
	}
	if err := json.Unmarshal(body, &tokenResponse); err != nil {
		t.Fatalf("decode token response: %v", err)
	}

	code, _, _ = doRequest(t, http.MethodPost, srv.URL+"/api/workspaces",
		map[string]string{"name": "Other"}, adminCookie)
	if code != http.StatusCreated {
		t.Fatalf("create second workspace status = %d, want 201", code)
	}

	for _, tt := range []struct {
		name     string
		path     string
		wantCode int
	}{
		{"token can read its workspace", "/api/workspaces/ENGI", http.StatusOK},
		{"token cannot read another workspace", "/api/workspaces/OTHE", http.StatusForbidden},
	} {
		t.Run(tt.name, func(t *testing.T) {
			req, err := http.NewRequest(http.MethodGet, srv.URL+tt.path, nil)
			if err != nil {
				t.Fatalf("new request: %v", err)
			}
			req.Header.Set("Authorization", "Bearer "+tokenResponse.Token)
			resp, err := http.DefaultClient.Do(req)
			if err != nil {
				t.Fatalf("do request: %v", err)
			}
			defer resp.Body.Close()

			if resp.StatusCode != tt.wantCode {
				t.Fatalf("status = %d, want %d", resp.StatusCode, tt.wantCode)
			}
		})
	}

	// Create a non-admin user and verify the admin gate.
	code, body, _ = doRequest(t, http.MethodPost, srv.URL+"/api/admin/users",
		map[string]any{"username": "bob", "name": "Bob", "password": "bob-pass", "is_admin": false}, adminCookie)
	if code != http.StatusCreated {
		t.Fatalf("create user status = %d, want 201 (body %s)", code, body)
	}
	var bob struct {
		ID int64 `json:"id"`
	}
	if err := json.Unmarshal(body, &bob); err != nil {
		t.Fatalf("decode user response: %v", err)
	}

	code, _, bobCookies := doRequest(t, http.MethodPost, srv.URL+"/api/auth/login",
		map[string]string{"username": "bob", "password": "bob-pass"}, nil)
	if code != http.StatusOK {
		t.Fatalf("bob login status = %d, want 200", code)
	}
	if code, _, _ := doRequest(t, http.MethodGet, srv.URL+"/api/admin/users", nil, bobCookies[0]); code != http.StatusForbidden {
		t.Errorf("non-admin admin route status = %d, want 403", code)
	}

	userPath := "/api/admin/users/" + strconv.FormatInt(bob.ID, 10)
	if code, _, _ := doRequest(t, http.MethodDelete, srv.URL+userPath, nil, adminCookie); code != http.StatusNoContent {
		t.Errorf("delete user status = %d, want 204", code)
	}
}
