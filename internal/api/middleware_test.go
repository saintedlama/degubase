package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/golang-jwt/jwt/v5"

	"github.com/saintedlama/degubase/internal/identity"
	httplib "github.com/saintedlama/degubase/internal/infrastructure/http"
	"github.com/saintedlama/degubase/internal/infrastructure/store"
	"github.com/saintedlama/degubase/internal/models"
	"github.com/saintedlama/degubase/internal/records"
	"github.com/saintedlama/degubase/internal/schema"
)

type testStores struct {
	idents  identity.Store
	schemas schema.Store
	recs    records.Store
}

func newTestStores(t *testing.T) testStores {
	t.Helper()
	st, err := store.New(":memory:")
	if err != nil {
		t.Fatalf("store.New: %v", err)
	}
	t.Cleanup(func() { _ = st.DB().Close() })
	return testStores{
		idents:  identity.NewSQLite(st.DB()),
		schemas: schema.NewSQLite(st.DB()),
		recs:    records.NewSQLite(st.DB()),
	}
}

func closedTestStores(t *testing.T) testStores {
	t.Helper()
	st, err := store.New(":memory:")
	if err != nil {
		t.Fatalf("store.New: %v", err)
	}
	if err := st.DB().Close(); err != nil {
		t.Fatalf("close database: %v", err)
	}
	return testStores{
		idents:  identity.NewSQLite(st.DB()),
		schemas: schema.NewSQLite(st.DB()),
		recs:    records.NewSQLite(st.DB()),
	}
}

func requestWithRouteParams(r *http.Request, params map[string]string) *http.Request {
	rctx := chi.NewRouteContext()
	for k, v := range params {
		rctx.URLParams.Add(k, v)
	}
	return r.WithContext(context.WithValue(r.Context(), chi.RouteCtxKey, rctx))
}

func TestHashTokenAPI(t *testing.T) {
	const want = "2cf24dba5fb0a30e26e83b2ac5b9e29e1b161e5c1fa7425e73043362938b9824"
	if got := hashToken("hello"); got != want {
		t.Errorf("hashToken(\"hello\") = %q, want %q", got, want)
	}
}

func TestParseJWT(t *testing.T) {
	secret := []byte("test-secret")

	signed, err := httplib.SignJWT(secret, 7, true)
	if err != nil {
		t.Fatalf("SignJWT: %v", err)
	}

	claims, err := parseJWT(signed, secret)
	if err != nil {
		t.Fatalf("parseJWT: %v", err)
	}
	if claims.UserID != 7 || !claims.IsAdmin {
		t.Errorf("claims = %+v, want user 7 admin", claims)
	}

	if _, err := parseJWT(signed, []byte("wrong-secret")); err == nil {
		t.Error("parseJWT accepted a token signed with another secret")
	}
	if _, err := parseJWT("not-a-token", secret); err == nil {
		t.Error("parseJWT accepted malformed input")
	}

	unsigned, err := jwt.NewWithClaims(jwt.SigningMethodNone, &jwtClaims{UserID: 1}).
		SignedString(jwt.UnsafeAllowNoneSignatureType)
	if err != nil {
		t.Fatalf("sign none token: %v", err)
	}
	if _, err := parseJWT(unsigned, secret); err == nil {
		t.Error("parseJWT accepted an unsigned token")
	}
}

func TestRequireAuth(t *testing.T) {
	s := newTestStores(t)
	secret := []byte("test-secret")

	jwtToken, err := httplib.SignJWT(secret, 5, true)
	if err != nil {
		t.Fatalf("SignJWT: %v", err)
	}
	otherSecretToken, err := httplib.SignJWT([]byte("other-secret"), 5, false)
	if err != nil {
		t.Fatalf("SignJWT: %v", err)
	}

	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		u := httplib.UserFromCtx(r)
		if u == nil {
			t.Error("user missing from context")
			http.Error(w, "missing user", http.StatusInternalServerError)
			return
		}
		fmt.Fprintf(w, "%d:%t", u.ID, u.IsAdmin)
	})
	handler := requireAuth(s.idents, secret)(next)

	tests := []struct {
		name     string
		setup    func(*http.Request)
		wantCode int
		wantBody string
	}{
		{
			name: "bearer jwt",
			setup: func(r *http.Request) {
				r.Header.Set("Authorization", "Bearer "+jwtToken)
			},
			wantCode: http.StatusOK,
			wantBody: "5:true",
		},
		{
			name: "cookie jwt",
			setup: func(r *http.Request) {
				r.AddCookie(&http.Cookie{Name: authCookie, Value: jwtToken})
			},
			wantCode: http.StatusOK,
			wantBody: "5:true",
		},
		{
			name:     "no credentials",
			setup:    func(*http.Request) {},
			wantCode: http.StatusUnauthorized,
		},
		{
			name: "invalid bearer jwt",
			setup: func(r *http.Request) {
				r.Header.Set("Authorization", "Bearer not-a-token")
			},
			wantCode: http.StatusUnauthorized,
		},
		{
			name: "unknown api token",
			setup: func(r *http.Request) {
				r.Header.Set("Authorization", "Bearer degu_unknown")
			},
			wantCode: http.StatusUnauthorized,
		},
		{
			name: "invalid cookie",
			setup: func(r *http.Request) {
				r.AddCookie(&http.Cookie{Name: authCookie, Value: "not-a-token"})
			},
			wantCode: http.StatusUnauthorized,
		},
		{
			name: "cookie signed with another secret",
			setup: func(r *http.Request) {
				r.AddCookie(&http.Cookie{Name: authCookie, Value: otherSecretToken})
			},
			wantCode: http.StatusUnauthorized,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/", nil)
			tt.setup(req)
			w := httptest.NewRecorder()
			handler.ServeHTTP(w, req)

			if w.Code != tt.wantCode {
				t.Fatalf("status = %d, want %d (body %q)", w.Code, tt.wantCode, w.Body.String())
			}
			if tt.wantBody != "" && w.Body.String() != tt.wantBody {
				t.Errorf("body = %q, want %q", w.Body.String(), tt.wantBody)
			}
		})
	}
}

func TestRequireAuthWorkspaceTokenSetsWorkspaceID(t *testing.T) {
	s := newTestStores(t)
	secret := []byte("test-secret")

	ws, err := s.idents.CreateWorkspace(context.Background(), "Workspace", "", "WS")
	if err != nil {
		t.Fatalf("CreateWorkspace: %v", err)
	}
	apiToken, hash, err := httplib.GenerateAPIToken()
	if err != nil {
		t.Fatalf("GenerateAPIToken: %v", err)
	}
	if _, err := s.idents.CreateWorkspaceToken(context.Background(), ws.ID, "t", hash, apiToken[:13], nil); err != nil {
		t.Fatalf("CreateWorkspaceToken: %v", err)
	}

	handler := requireAuth(s.idents, secret)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id, ok := httplib.TokenWsIDFromCtx(r)
		if !ok {
			t.Error("token workspace id missing from context")
		}
		fmt.Fprintf(w, "%d", id)
	}))

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("Authorization", "Bearer "+apiToken)
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", w.Code)
	}
	if want := fmt.Sprintf("%d", ws.ID); w.Body.String() != want {
		t.Errorf("workspace id = %q, want %q", w.Body.String(), want)
	}
}

func TestRequireAdmin(t *testing.T) {
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, "ok")
	})

	tests := []struct {
		name     string
		user     *models.User
		wantCode int
	}{
		{"missing user", nil, http.StatusForbidden},
		{"non admin", &models.User{ID: 1}, http.StatusForbidden},
		{"admin", &models.User{ID: 2, IsAdmin: true}, http.StatusOK},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/", nil)
			if tt.user != nil {
				req = req.WithContext(context.WithValue(req.Context(), httplib.CtxUser, tt.user))
			}
			w := httptest.NewRecorder()
			requireAdmin(next).ServeHTTP(w, req)

			if w.Code != tt.wantCode {
				t.Errorf("status = %d, want %d", w.Code, tt.wantCode)
			}
		})
	}
}

func TestWithWorkspace(t *testing.T) {
	s := newTestStores(t)
	ws, err := s.idents.CreateWorkspace(context.Background(), "Workspace", "", "WS")
	if err != nil {
		t.Fatalf("CreateWorkspace: %v", err)
	}

	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got := httplib.WorkspaceFromCtx(r)
		if got == nil {
			t.Error("workspace missing from context")
			return
		}
		fmt.Fprint(w, got.Code)
	})
	handler := withWorkspace(s.idents)(next)

	t.Run("found", func(t *testing.T) {
		req := requestWithRouteParams(httptest.NewRequest(http.MethodGet, "/", nil), map[string]string{"wsCode": "WS"})
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, req)

		if w.Code != http.StatusOK || w.Body.String() != "WS" {
			t.Errorf("status/body = %d/%q, want 200/WS", w.Code, w.Body.String())
		}
	})

	t.Run("not found", func(t *testing.T) {
		req := requestWithRouteParams(httptest.NewRequest(http.MethodGet, "/", nil), map[string]string{"wsCode": "NOPE"})
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, req)

		if w.Code != http.StatusNotFound {
			t.Errorf("status = %d, want 404", w.Code)
		}
	})

	t.Run("token scoped to another workspace", func(t *testing.T) {
		req := requestWithRouteParams(httptest.NewRequest(http.MethodGet, "/", nil), map[string]string{"wsCode": "WS"})
		req = req.WithContext(context.WithValue(req.Context(), httplib.CtxTokenWsID, ws.ID+1))
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, req)

		if w.Code != http.StatusForbidden {
			t.Errorf("status = %d, want 403", w.Code)
		}
	})

	t.Run("store error", func(t *testing.T) {
		closed := closedTestStores(t)
		req := requestWithRouteParams(httptest.NewRequest(http.MethodGet, "/", nil), map[string]string{"wsCode": "WS"})
		w := httptest.NewRecorder()
		withWorkspace(closed.idents)(next).ServeHTTP(w, req)

		if w.Code != http.StatusInternalServerError {
			t.Errorf("status = %d, want 500", w.Code)
		}
	})
}

func TestWithTable(t *testing.T) {
	s := newTestStores(t)
	ws, err := s.idents.CreateWorkspace(context.Background(), "Workspace", "", "WS")
	if err != nil {
		t.Fatalf("CreateWorkspace: %v", err)
	}
	if _, err := s.schemas.CreateTable(context.Background(), ws.ID, "Tasks", "", "", "TASKS"); err != nil {
		t.Fatalf("CreateTable: %v", err)
	}

	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		tbl := httplib.TableFromCtx(r)
		if tbl == nil {
			t.Error("table missing from context")
			return
		}
		fmt.Fprint(w, tbl.Code)
	})
	handler := withTable(s.schemas)(next)

	withWorkspaceCtx := func(r *http.Request) *http.Request {
		return r.WithContext(context.WithValue(r.Context(), httplib.CtxWorkspace, ws))
	}

	t.Run("found", func(t *testing.T) {
		req := withWorkspaceCtx(requestWithRouteParams(httptest.NewRequest(http.MethodGet, "/", nil), map[string]string{"tableCode": "TASKS"}))
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, req)

		if w.Code != http.StatusOK || w.Body.String() != "TASKS" {
			t.Errorf("status/body = %d/%q, want 200/TASKS", w.Code, w.Body.String())
		}
	})

	t.Run("not found", func(t *testing.T) {
		req := withWorkspaceCtx(requestWithRouteParams(httptest.NewRequest(http.MethodGet, "/", nil), map[string]string{"tableCode": "NOPE"}))
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, req)

		if w.Code != http.StatusNotFound {
			t.Errorf("status = %d, want 404", w.Code)
		}
	})

	t.Run("store error", func(t *testing.T) {
		closed := closedTestStores(t)
		req := withWorkspaceCtx(requestWithRouteParams(httptest.NewRequest(http.MethodGet, "/", nil), map[string]string{"tableCode": "TASKS"}))
		w := httptest.NewRecorder()
		withTable(closed.schemas)(next).ServeHTTP(w, req)

		if w.Code != http.StatusInternalServerError {
			t.Errorf("status = %d, want 500", w.Code)
		}
	})
}

func TestEnsureDefaultUser(t *testing.T) {
	ctx := context.Background()

	t.Run("creates system user on empty store", func(t *testing.T) {
		s := newTestStores(t)
		u := ensureDefaultUser(s.idents)
		if u == nil {
			t.Fatal("ensureDefaultUser returned nil")
		}
		if u.Username != "system" || u.Name != "System" || u.IsAdmin {
			t.Errorf("user = %+v, want non-admin system user", u)
		}

		again := ensureDefaultUser(s.idents)
		if again == nil || again.ID != u.ID {
			t.Errorf("second call = %+v, want existing user %d", again, u.ID)
		}
	})

	t.Run("returns nil when other users exist", func(t *testing.T) {
		s := newTestStores(t)
		if _, err := s.idents.CreateUser(ctx, "alice", "Alice", "hash", true); err != nil {
			t.Fatalf("CreateUser: %v", err)
		}
		if u := ensureDefaultUser(s.idents); u != nil {
			t.Errorf("ensureDefaultUser = %+v, want nil", u)
		}
	})

	t.Run("returns nil on store error", func(t *testing.T) {
		s := closedTestStores(t)
		if u := ensureDefaultUser(s.idents); u != nil {
			t.Errorf("ensureDefaultUser = %+v, want nil", u)
		}
	})
}

func TestWithDefaultUser(t *testing.T) {
	user := &models.User{ID: 9, Username: "system"}
	handler := withDefaultUser(user)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := httplib.UserFromCtx(r); got != user {
			t.Errorf("user = %+v, want %+v", got, user)
		}
	}))

	w := httptest.NewRecorder()
	handler.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/", nil))
}

func TestRowMutatorAdapter(t *testing.T) {
	ctx := context.Background()
	s := newTestStores(t)

	ws, err := s.idents.CreateWorkspace(ctx, "Workspace", "", "WS")
	if err != nil {
		t.Fatalf("CreateWorkspace: %v", err)
	}
	tbl, err := s.schemas.CreateTable(ctx, ws.ID, "Tasks", "", "", "TASKS")
	if err != nil {
		t.Fatalf("CreateTable: %v", err)
	}
	if _, err := s.schemas.CreateColumn(ctx, tbl.ID, "Name", models.ColumnTypeText, nil); err != nil {
		t.Fatalf("CreateColumn: %v", err)
	}

	adapter := rowMutatorAdapter{s: s.recs, cols: s.schemas}

	row, err := adapter.CreateRow(ctx, tbl.ID, json.RawMessage(`{"name":"alpha"}`))
	if err != nil {
		t.Fatalf("CreateRow: %v", err)
	}
	if row == nil || row.TableID != tbl.ID {
		t.Fatalf("created row = %+v, want row for table %d", row, tbl.ID)
	}

	got, err := adapter.GetRow(ctx, row.ID)
	if err != nil || got == nil || got.ID != row.ID {
		t.Fatalf("GetRow = (%+v, %v), want row %d", got, err, row.ID)
	}

	updated, err := adapter.UpdateRow(ctx, row.ID, json.RawMessage(`{"name":"beta"}`))
	if err != nil {
		t.Fatalf("UpdateRow: %v", err)
	}
	if updated == nil || updated.ID != row.ID {
		t.Fatalf("updated row = %+v, want row %d", updated, row.ID)
	}

	missing, err := adapter.UpdateRow(ctx, 99999, json.RawMessage(`{"name":"x"}`))
	if err != nil {
		t.Fatalf("UpdateRow missing row: %v", err)
	}
	if missing != nil {
		t.Errorf("UpdateRow missing row = %+v, want nil", missing)
	}

	closed := closedTestStores(t)
	createWithoutColumns := rowMutatorAdapter{s: closed.recs, cols: closed.schemas}
	if _, err := createWithoutColumns.CreateRow(ctx, tbl.ID, json.RawMessage(`{"name":"x"}`)); err == nil {
		t.Error("CreateRow succeeded without a column store, want error")
	}

	updateWithoutColumns := rowMutatorAdapter{s: s.recs, cols: closed.schemas}
	if _, err := updateWithoutColumns.UpdateRow(ctx, row.ID, json.RawMessage(`{"name":"x"}`)); err == nil {
		t.Error("UpdateRow succeeded without a column store, want error")
	}
}
