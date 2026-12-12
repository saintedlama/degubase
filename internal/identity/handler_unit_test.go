package identity

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"golang.org/x/crypto/bcrypt"

	httplib "github.com/saintedlama/degubase/internal/infrastructure/http"
	"github.com/saintedlama/degubase/internal/models"
)

type fakeIdentityStore struct {
	listWorkspaces        func() ([]models.Workspace, error)
	createWorkspace       func() (*models.Workspace, error)
	getWorkspace          func(id int64) (*models.Workspace, error)
	getWorkspaceByCode    func(code string) (*models.Workspace, error)
	updateWorkspace       func() (*models.Workspace, error)
	deleteWorkspace       func(id int64) error
	countUsers            func() (int64, error)
	createUser            func() (*models.User, error)
	getUserByUsername     func(string) (*models.User, error)
	getUserByID           func(int64) (*models.User, error)
	getUserPasswordHash   func(string) (string, error)
	listUsers             func() ([]models.User, error)
	deleteUser            func(int64) error
	createWorkspaceToken  func() (*models.WorkspaceToken, error)
	listWorkspaceTokens   func(int64) ([]models.WorkspaceToken, error)
	getWorkspaceTokenHash func(string) (*models.WorkspaceToken, error)
	deleteWorkspaceToken  func(int64) error

	gotCreatedBy *int64
}

func (f *fakeIdentityStore) ListWorkspaces(context.Context) ([]models.Workspace, error) {
	if f.listWorkspaces != nil {
		return f.listWorkspaces()
	}
	return nil, nil
}

func (f *fakeIdentityStore) CreateWorkspace(context.Context, string, string, string) (*models.Workspace, error) {
	if f.createWorkspace != nil {
		return f.createWorkspace()
	}
	return &models.Workspace{ID: 1, Code: "WS"}, nil
}

func (f *fakeIdentityStore) GetWorkspace(_ context.Context, id int64) (*models.Workspace, error) {
	if f.getWorkspace != nil {
		return f.getWorkspace(id)
	}
	return nil, nil
}

func (f *fakeIdentityStore) GetWorkspaceByCode(_ context.Context, code string) (*models.Workspace, error) {
	if f.getWorkspaceByCode != nil {
		return f.getWorkspaceByCode(code)
	}
	return nil, nil
}

func (f *fakeIdentityStore) UpdateWorkspace(context.Context, int64, string, string, *bool) (*models.Workspace, error) {
	if f.updateWorkspace != nil {
		return f.updateWorkspace()
	}
	return &models.Workspace{ID: 1}, nil
}

func (f *fakeIdentityStore) DeleteWorkspace(_ context.Context, id int64) error {
	if f.deleteWorkspace != nil {
		return f.deleteWorkspace(id)
	}
	return nil
}

func (f *fakeIdentityStore) CountUsers(context.Context) (int64, error) {
	if f.countUsers != nil {
		return f.countUsers()
	}
	return 0, nil
}

func (f *fakeIdentityStore) CreateUser(_ context.Context, username, _, _ string, isAdmin bool) (*models.User, error) {
	if f.createUser != nil {
		return f.createUser()
	}
	return &models.User{ID: 1, Username: username, IsAdmin: isAdmin}, nil
}

func (f *fakeIdentityStore) GetUserByUsername(_ context.Context, username string) (*models.User, error) {
	if f.getUserByUsername != nil {
		return f.getUserByUsername(username)
	}
	return nil, nil
}

func (f *fakeIdentityStore) GetUserByID(_ context.Context, id int64) (*models.User, error) {
	if f.getUserByID != nil {
		return f.getUserByID(id)
	}
	return nil, nil
}

func (f *fakeIdentityStore) GetUserPasswordHashByUsername(_ context.Context, username string) (string, error) {
	if f.getUserPasswordHash != nil {
		return f.getUserPasswordHash(username)
	}
	return "", nil
}

func (f *fakeIdentityStore) ListUsers(context.Context) ([]models.User, error) {
	if f.listUsers != nil {
		return f.listUsers()
	}
	return nil, nil
}

func (f *fakeIdentityStore) DeleteUser(_ context.Context, id int64) error {
	if f.deleteUser != nil {
		return f.deleteUser(id)
	}
	return nil
}

func (f *fakeIdentityStore) CreateWorkspaceToken(_ context.Context, _ int64, _ string, _, _ string, createdBy *int64) (*models.WorkspaceToken, error) {
	f.gotCreatedBy = createdBy
	if f.createWorkspaceToken != nil {
		return f.createWorkspaceToken()
	}
	return &models.WorkspaceToken{ID: 1}, nil
}

func (f *fakeIdentityStore) ListWorkspaceTokens(_ context.Context, workspaceID int64) ([]models.WorkspaceToken, error) {
	if f.listWorkspaceTokens != nil {
		return f.listWorkspaceTokens(workspaceID)
	}
	return nil, nil
}

func (f *fakeIdentityStore) GetWorkspaceTokenByHash(_ context.Context, hash string) (*models.WorkspaceToken, error) {
	if f.getWorkspaceTokenHash != nil {
		return f.getWorkspaceTokenHash(hash)
	}
	return nil, nil
}

func (f *fakeIdentityStore) DeleteWorkspaceToken(_ context.Context, id int64) error {
	if f.deleteWorkspaceToken != nil {
		return f.deleteWorkspaceToken(id)
	}
	return nil
}

func identityRequest(method, target, body string, ws *models.Workspace) *http.Request {
	var req *http.Request
	if body == "" {
		req = httptest.NewRequest(method, target, nil)
	} else {
		req = httptest.NewRequest(method, target, strings.NewReader(body))
	}
	if ws != nil {
		req = req.WithContext(context.WithValue(req.Context(), httplib.CtxWorkspace, ws))
	}
	return req
}

func identityWithParam(req *http.Request, key, value string) *http.Request {
	rctx := chi.NewRouteContext()
	rctx.URLParams.Add(key, value)
	return req.WithContext(context.WithValue(req.Context(), chi.RouteCtxKey, rctx))
}

func identityServe(h http.HandlerFunc, req *http.Request) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	h(w, req)
	return w
}

func TestWorkspaceHandlerListErrors(t *testing.T) {
	t.Run("store error", func(t *testing.T) {
		h := &WorkspaceHandler{Store: &fakeIdentityStore{listWorkspaces: func() ([]models.Workspace, error) {
			return nil, errors.New("list failed")
		}}}
		w := identityServe(h.List, identityRequest(http.MethodGet, "/api/workspaces", "", nil))
		if w.Code != http.StatusInternalServerError {
			t.Fatalf("status = %d, want 500", w.Code)
		}
	})

	t.Run("nil list renders empty array", func(t *testing.T) {
		h := &WorkspaceHandler{Store: &fakeIdentityStore{}}
		w := identityServe(h.List, identityRequest(http.MethodGet, "/api/workspaces", "", nil))
		if w.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200", w.Code)
		}
		if strings.TrimSpace(w.Body.String()) != "[]" {
			t.Errorf("body = %q, want []", w.Body.String())
		}
	})
}

func TestWorkspaceHandlerCreateErrors(t *testing.T) {
	tests := []struct {
		name   string
		store  *fakeIdentityStore
		body   string
		status int
	}{
		{"invalid json", &fakeIdentityStore{}, "{", http.StatusBadRequest},
		{"missing name", &fakeIdentityStore{}, `{"code":"X"}`, http.StatusBadRequest},
		{"store error", &fakeIdentityStore{createWorkspace: func() (*models.Workspace, error) {
			return nil, errors.New("create failed")
		}}, `{"name":"x"}`, http.StatusInternalServerError},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := &WorkspaceHandler{Store: tt.store}
			w := identityServe(h.Create, identityRequest(http.MethodPost, "/api/workspaces", tt.body, nil))
			if w.Code != tt.status {
				t.Fatalf("status = %d, want %d", w.Code, tt.status)
			}
		})
	}
}

func TestWorkspaceHandlerUpdateErrors(t *testing.T) {
	ws := &models.Workspace{ID: 1, Code: "WS"}

	tests := []struct {
		name   string
		store  *fakeIdentityStore
		body   string
		status int
	}{
		{"invalid json", &fakeIdentityStore{}, "{", http.StatusBadRequest},
		{"missing name", &fakeIdentityStore{}, `{"context":"x"}`, http.StatusBadRequest},
		{"store error", &fakeIdentityStore{updateWorkspace: func() (*models.Workspace, error) {
			return nil, errors.New("update failed")
		}}, `{"name":"x"}`, http.StatusInternalServerError},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := &WorkspaceHandler{Store: tt.store}
			w := identityServe(h.Update, identityRequest(http.MethodPut, "/api/workspaces/WS", tt.body, ws))
			if w.Code != tt.status {
				t.Fatalf("status = %d, want %d", w.Code, tt.status)
			}
		})
	}
}

func TestWorkspaceHandlerDeleteError(t *testing.T) {
	ws := &models.Workspace{ID: 1, Code: "WS"}
	h := &WorkspaceHandler{Store: &fakeIdentityStore{deleteWorkspace: func(int64) error {
		return errors.New("delete failed")
	}}}

	w := identityServe(h.Delete, identityRequest(http.MethodDelete, "/api/workspaces/WS", "", ws))
	if w.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500", w.Code)
	}
}

func TestAuthHandlerSetupStatusStoreError(t *testing.T) {
	h := &AuthHandler{Store: &fakeIdentityStore{countUsers: func() (int64, error) {
		return 0, errors.New("count failed")
	}}}

	w := identityServe(h.SetupStatus, identityRequest(http.MethodGet, "/api/auth/setup", "", nil))
	if w.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500", w.Code)
	}
}

func TestAuthHandlerLoginErrors(t *testing.T) {
	hash, err := bcrypt.GenerateFromPassword([]byte("secret"), bcrypt.MinCost)
	if err != nil {
		t.Fatalf("bcrypt: %v", err)
	}

	tests := []struct {
		name   string
		store  *fakeIdentityStore
		body   string
		status int
	}{
		{
			name:   "invalid json",
			store:  &fakeIdentityStore{},
			body:   "{",
			status: http.StatusBadRequest,
		},
		{
			name: "count error",
			store: &fakeIdentityStore{countUsers: func() (int64, error) {
				return 0, errors.New("count failed")
			}},
			body:   `{"username":"a","password":"b"}`,
			status: http.StatusInternalServerError,
		},
		{
			name: "bootstrap user error",
			store: &fakeIdentityStore{createUser: func() (*models.User, error) {
				return nil, errors.New("create failed")
			}},
			body:   `{"username":"a","password":"b"}`,
			status: http.StatusInternalServerError,
		},
		{
			name: "hash lookup error",
			store: &fakeIdentityStore{
				countUsers: func() (int64, error) { return 1, nil },
				getUserPasswordHash: func(string) (string, error) {
					return "", errors.New("lookup failed")
				},
			},
			body:   `{"username":"a","password":"b"}`,
			status: http.StatusUnauthorized,
		},
		{
			name: "wrong password",
			store: &fakeIdentityStore{
				countUsers: func() (int64, error) { return 1, nil },
				getUserPasswordHash: func(string) (string, error) {
					return string(hash), nil
				},
			},
			body:   `{"username":"a","password":"wrong"}`,
			status: http.StatusUnauthorized,
		},
		{
			name: "user missing after hash check",
			store: &fakeIdentityStore{
				countUsers: func() (int64, error) { return 1, nil },
				getUserPasswordHash: func(string) (string, error) {
					return string(hash), nil
				},
				getUserByUsername: func(string) (*models.User, error) { return nil, nil },
			},
			body:   `{"username":"a","password":"secret"}`,
			status: http.StatusUnauthorized,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := &AuthHandler{Store: tt.store, JWTSecret: []byte("secret")}
			w := identityServe(h.Login, identityRequest(http.MethodPost, "/api/auth/login", tt.body, nil))
			if w.Code != tt.status {
				t.Fatalf("status = %d, want %d", w.Code, tt.status)
			}
		})
	}
}

func TestAuthHandlerMeBranches(t *testing.T) {
	defaultUser := &models.User{ID: 3, Username: "system"}

	t.Run("default user when auth disabled", func(t *testing.T) {
		h := &AuthHandler{Store: &fakeIdentityStore{}, DisableAuth: true, DefaultUser: defaultUser}
		w := identityServe(h.Me, identityRequest(http.MethodGet, "/api/auth/me", "", nil))
		if w.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200", w.Code)
		}
	})

	t.Run("unauthorized without user", func(t *testing.T) {
		h := &AuthHandler{Store: &fakeIdentityStore{}}
		w := identityServe(h.Me, identityRequest(http.MethodGet, "/api/auth/me", "", nil))
		if w.Code != http.StatusUnauthorized {
			t.Fatalf("status = %d, want 401", w.Code)
		}
	})

	t.Run("unauthorized when user is gone", func(t *testing.T) {
		h := &AuthHandler{Store: &fakeIdentityStore{getUserByID: func(int64) (*models.User, error) {
			return nil, nil
		}}}
		req := identityRequest(http.MethodGet, "/api/auth/me", "", nil)
		req = req.WithContext(context.WithValue(req.Context(), httplib.CtxUser, &models.User{ID: 1}))
		w := identityServe(h.Me, req)
		if w.Code != http.StatusUnauthorized {
			t.Fatalf("status = %d, want 401", w.Code)
		}
	})
}

func TestAuthHandlerListUsersErrors(t *testing.T) {
	t.Run("disabled", func(t *testing.T) {
		h := &AuthHandler{Store: &fakeIdentityStore{}, DisableAuth: true}
		w := identityServe(h.ListUsers, identityRequest(http.MethodGet, "/api/admin/users", "", nil))
		if w.Code != http.StatusNotFound {
			t.Fatalf("status = %d, want 404", w.Code)
		}
	})

	t.Run("store error", func(t *testing.T) {
		h := &AuthHandler{Store: &fakeIdentityStore{listUsers: func() ([]models.User, error) {
			return nil, errors.New("list failed")
		}}}
		w := identityServe(h.ListUsers, identityRequest(http.MethodGet, "/api/admin/users", "", nil))
		if w.Code != http.StatusInternalServerError {
			t.Fatalf("status = %d, want 500", w.Code)
		}
	})

	t.Run("nil list renders empty array", func(t *testing.T) {
		h := &AuthHandler{Store: &fakeIdentityStore{}}
		w := identityServe(h.ListUsers, identityRequest(http.MethodGet, "/api/admin/users", "", nil))
		if w.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200", w.Code)
		}
		if strings.TrimSpace(w.Body.String()) != "[]" {
			t.Errorf("body = %q, want []", w.Body.String())
		}
	})
}

func TestAuthHandlerCreateUserErrors(t *testing.T) {
	tests := []struct {
		name   string
		h      *AuthHandler
		body   string
		status int
	}{
		{"disabled", &AuthHandler{Store: &fakeIdentityStore{}, DisableAuth: true}, `{"username":"a","password":"b"}`, http.StatusNotFound},
		{"invalid json", &AuthHandler{Store: &fakeIdentityStore{}}, "{", http.StatusBadRequest},
		{"missing password", &AuthHandler{Store: &fakeIdentityStore{}}, `{"username":"a"}`, http.StatusBadRequest},
		{"store error", &AuthHandler{Store: &fakeIdentityStore{createUser: func() (*models.User, error) {
			return nil, errors.New("create failed")
		}}}, `{"username":"a","password":"b"}`, http.StatusInternalServerError},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := identityServe(tt.h.CreateUser, identityRequest(http.MethodPost, "/api/admin/users", tt.body, nil))
			if w.Code != tt.status {
				t.Fatalf("status = %d, want %d", w.Code, tt.status)
			}
		})
	}
}

func TestAuthHandlerDeleteUserErrors(t *testing.T) {
	tests := []struct {
		name   string
		h      *AuthHandler
		target string
		status int
	}{
		{"disabled", &AuthHandler{Store: &fakeIdentityStore{}, DisableAuth: true}, "/api/admin/users/1", http.StatusNotFound},
		{"invalid id", &AuthHandler{Store: &fakeIdentityStore{}}, "/api/admin/users/abc", http.StatusBadRequest},
		{"store error", &AuthHandler{Store: &fakeIdentityStore{deleteUser: func(int64) error {
			return errors.New("delete failed")
		}}}, "/api/admin/users/1", http.StatusInternalServerError},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := identityWithParam(identityRequest(http.MethodDelete, tt.target, "", nil), "userID", strings.TrimPrefix(tt.target, "/api/admin/users/"))
			w := identityServe(tt.h.DeleteUser, req)
			if w.Code != tt.status {
				t.Fatalf("status = %d, want %d", w.Code, tt.status)
			}
		})
	}
}

func TestTokenHandlerListStoreError(t *testing.T) {
	h := &TokenHandler{Store: &fakeIdentityStore{listWorkspaceTokens: func(int64) ([]models.WorkspaceToken, error) {
		return nil, errors.New("list failed")
	}}}
	ws := &models.Workspace{ID: 1}
	w := identityServe(h.List, identityRequest(http.MethodGet, "/api/workspaces/WS/tokens", "", ws))
	if w.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500", w.Code)
	}
}

func TestTokenHandlerCreateErrors(t *testing.T) {
	ws := &models.Workspace{ID: 1}

	tests := []struct {
		name   string
		store  *fakeIdentityStore
		body   string
		status int
	}{
		{"invalid json", &fakeIdentityStore{}, "{", http.StatusBadRequest},
		{"missing name", &fakeIdentityStore{}, `{}`, http.StatusBadRequest},
		{"store error", &fakeIdentityStore{createWorkspaceToken: func() (*models.WorkspaceToken, error) {
			return nil, errors.New("create failed")
		}}, `{"name":"token"}`, http.StatusInternalServerError},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := &TokenHandler{Store: tt.store}
			w := identityServe(h.Create, identityRequest(http.MethodPost, "/api/workspaces/WS/tokens", tt.body, ws))
			if w.Code != tt.status {
				t.Fatalf("status = %d, want %d", w.Code, tt.status)
			}
		})
	}
}

func TestTokenHandlerCreateRecordsCreatingUser(t *testing.T) {
	store := &fakeIdentityStore{createWorkspaceToken: func() (*models.WorkspaceToken, error) {
		return &models.WorkspaceToken{ID: 5, WorkspaceID: 1, Name: "token", Prefix: "degu_"}, nil
	}}
	h := &TokenHandler{Store: store}
	ws := &models.Workspace{ID: 1}

	req := identityRequest(http.MethodPost, "/api/workspaces/WS/tokens", `{"name":"token"}`, ws)
	req = req.WithContext(context.WithValue(req.Context(), httplib.CtxUser, &models.User{ID: 9}))
	w := identityServe(h.Create, req)

	if w.Code != http.StatusCreated {
		t.Fatalf("status = %d, want 201", w.Code)
	}
	if store.gotCreatedBy == nil || *store.gotCreatedBy != 9 {
		t.Errorf("createdBy = %v, want 9", store.gotCreatedBy)
	}
	if !strings.Contains(w.Body.String(), `"token":"degu_`) {
		t.Errorf("body does not contain generated token: %s", w.Body.String())
	}
}

func TestTokenHandlerCreateWithoutUser(t *testing.T) {
	store := &fakeIdentityStore{}
	h := &TokenHandler{Store: store}
	ws := &models.Workspace{ID: 1}

	w := identityServe(h.Create, identityRequest(http.MethodPost, "/api/workspaces/WS/tokens", `{"name":"token"}`, ws))
	if w.Code != http.StatusCreated {
		t.Fatalf("status = %d, want 201", w.Code)
	}
	if store.gotCreatedBy != nil {
		t.Errorf("createdBy = %v, want nil", store.gotCreatedBy)
	}
}

func TestTokenHandlerDeleteErrors(t *testing.T) {
	tests := []struct {
		name   string
		store  *fakeIdentityStore
		target string
		status int
	}{
		{"invalid id", &fakeIdentityStore{}, "abc", http.StatusBadRequest},
		{"store error", &fakeIdentityStore{deleteWorkspaceToken: func(int64) error {
			return errors.New("delete failed")
		}}, "1", http.StatusInternalServerError},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := identityWithParam(identityRequest(http.MethodDelete, "/api/workspaces/WS/tokens/"+tt.target, "", nil), "tokenID", tt.target)
			w := identityServe((&TokenHandler{Store: tt.store}).Delete, req)
			if w.Code != tt.status {
				t.Fatalf("status = %d, want %d", w.Code, tt.status)
			}
		})
	}
}
