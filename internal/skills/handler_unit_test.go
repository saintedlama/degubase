package skills

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"

	httplib "github.com/saintedlama/degubase/internal/infrastructure/http"
	"github.com/saintedlama/degubase/internal/models"
)

type stubStore struct {
	list   func(workspaceID int64) ([]models.Skill, error)
	create func() (*models.Skill, error)
	get    func(id int64) (*models.Skill, error)
	update func() (*models.Skill, error)
	del    func(id int64) error
}

func (s stubStore) ListSkills(context.Context, int64) ([]models.Skill, error) {
	if s.list == nil {
		return nil, nil
	}
	return s.list(0)
}

func (s stubStore) CreateSkill(context.Context, int64, string, string, []int64, []string, *int64) (*models.Skill, error) {
	if s.create == nil {
		return &models.Skill{ID: 1}, nil
	}
	return s.create()
}

func (s stubStore) UpdateSkill(context.Context, int64, string, string, []int64, []string) (*models.Skill, error) {
	if s.update == nil {
		return &models.Skill{ID: 1}, nil
	}
	return s.update()
}

func (s stubStore) GetSkill(_ context.Context, id int64) (*models.Skill, error) {
	if s.get == nil {
		return nil, nil
	}
	return s.get(id)
}

func (s stubStore) DeleteSkill(_ context.Context, id int64) error {
	if s.del == nil {
		return nil
	}
	return s.del(id)
}

type stubTables struct {
	table      *models.Table
	tableErr   error
	columns    []models.Column
	columnsErr error
}

func (s stubTables) GetTable(context.Context, int64) (*models.Table, error) {
	return s.table, s.tableErr
}

func (s stubTables) ListColumns(context.Context, int64) ([]models.Column, error) {
	return s.columns, s.columnsErr
}

type stubTokens struct {
	workspace *models.Workspace
	getErr    error
	created   *models.WorkspaceToken
	createErr error
}

func (s stubTokens) GetWorkspaceByCode(context.Context, string) (*models.Workspace, error) {
	return s.workspace, s.getErr
}

func (s stubTokens) CreateWorkspaceToken(context.Context, int64, string, string, string, *int64) (*models.WorkspaceToken, error) {
	return s.created, s.createErr
}

func handlerRequest(method, target string, ws *models.Workspace, body string) *http.Request {
	var reader *strings.Reader
	if body != "" {
		reader = strings.NewReader(body)
	}
	var req *http.Request
	if reader != nil {
		req = httptest.NewRequest(method, target, reader)
	} else {
		req = httptest.NewRequest(method, target, nil)
	}
	if ws != nil {
		req = req.WithContext(context.WithValue(req.Context(), httplib.CtxWorkspace, ws))
	}
	return req
}

func withRouteParam(req *http.Request, key, value string) *http.Request {
	rctx := chi.NewRouteContext()
	rctx.URLParams.Add(key, value)
	return req.WithContext(context.WithValue(req.Context(), chi.RouteCtxKey, rctx))
}

func serve(t *testing.T, h http.HandlerFunc, req *http.Request) *httptest.ResponseRecorder {
	t.Helper()
	w := httptest.NewRecorder()
	h(w, req)
	return w
}

func testWorkspace() *models.Workspace {
	return &models.Workspace{ID: 7, Code: "WS", Name: "Workspace"}
}

func TestHandlerListStoreError(t *testing.T) {
	h := &SkillHandler{Store: stubStore{list: func(int64) ([]models.Skill, error) {
		return nil, errors.New("list failed")
	}}}

	w := serve(t, h.List, handlerRequest(http.MethodGet, "/api/workspaces/WS/skills", testWorkspace(), ""))
	if w.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500", w.Code)
	}
}

func TestHandlerCreateErrors(t *testing.T) {
	ws := testWorkspace()
	validTable := &models.Table{ID: 3, WorkspaceID: ws.ID, Name: "Tasks"}

	tests := []struct {
		name   string
		h      *SkillHandler
		body   string
		status int
	}{
		{
			name:   "invalid json",
			h:      &SkillHandler{Store: stubStore{}},
			body:   "{",
			status: http.StatusBadRequest,
		},
		{
			name: "table lookup error",
			h: &SkillHandler{
				Store: stubStore{},
				Tbls:  stubTables{tableErr: errors.New("table lookup failed")},
			},
			body:   `{"name":"x","table_ids":[3]}`,
			status: http.StatusInternalServerError,
		},
		{
			name: "table from another workspace",
			h: &SkillHandler{
				Store: stubStore{},
				Tbls:  stubTables{table: &models.Table{ID: 3, WorkspaceID: ws.ID + 1}},
			},
			body:   `{"name":"x","table_ids":[3]}`,
			status: http.StatusBadRequest,
		},
		{
			name: "token creation error",
			h: &SkillHandler{
				Store: stubStore{},
				Tbls:  stubTables{table: validTable},
				Ident: stubTokens{createErr: errors.New("token failed")},
			},
			body:   `{"name":"x","token_name":"tok","table_ids":[3]}`,
			status: http.StatusInternalServerError,
		},
		{
			name: "store error",
			h: &SkillHandler{
				Store: stubStore{create: func() (*models.Skill, error) {
					return nil, errors.New("create failed")
				}},
				Tbls: stubTables{table: validTable},
			},
			body:   `{"name":"x","table_ids":[3]}`,
			status: http.StatusInternalServerError,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := serve(t, tt.h.Create, handlerRequest(http.MethodPost, "/api/workspaces/WS/skills", ws, tt.body))
			if w.Code != tt.status {
				t.Fatalf("status = %d, want %d (body %s)", w.Code, tt.status, w.Body)
			}
		})
	}
}

func TestHandlerCreateWithToken(t *testing.T) {
	ws := testWorkspace()
	h := &SkillHandler{
		Store: stubStore{create: func() (*models.Skill, error) {
			return &models.Skill{ID: 11, WorkspaceID: ws.ID, Name: "x"}, nil
		}},
		Tbls:  stubTables{table: &models.Table{ID: 3, WorkspaceID: ws.ID}},
		Ident: stubTokens{created: &models.WorkspaceToken{ID: 9}},
	}

	w := serve(t, h.Create, handlerRequest(http.MethodPost, "/api/workspaces/WS/skills", ws,
		`{"name":"x","table_ids":[3],"token_name":"tok"}`))
	if w.Code != http.StatusCreated {
		t.Fatalf("status = %d, want 201 (body %s)", w.Code, w.Body)
	}

	var body struct {
		Skill models.Skill `json:"skill"`
		Token string       `json:"token"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	if body.Skill.ID != 11 {
		t.Errorf("skill id = %d, want 11", body.Skill.ID)
	}
	if !strings.HasPrefix(body.Token, "degu_") {
		t.Errorf("token = %q, want degu_ prefix", body.Token)
	}
}

func TestHandlerResolveSkillErrors(t *testing.T) {
	ws := testWorkspace()

	t.Run("invalid id", func(t *testing.T) {
		h := &SkillHandler{Store: stubStore{}}
		req := withRouteParam(handlerRequest(http.MethodGet, "/api/workspaces/WS/skills/abc", ws, ""), "skillID", "abc")
		w := serve(t, h.Get, req)
		if w.Code != http.StatusBadRequest {
			t.Fatalf("status = %d, want 400", w.Code)
		}
	})

	t.Run("store error", func(t *testing.T) {
		h := &SkillHandler{Store: stubStore{get: func(int64) (*models.Skill, error) {
			return nil, errors.New("get failed")
		}}}
		req := withRouteParam(handlerRequest(http.MethodGet, "/api/workspaces/WS/skills/1", ws, ""), "skillID", "1")
		w := serve(t, h.Get, req)
		if w.Code != http.StatusInternalServerError {
			t.Fatalf("status = %d, want 500", w.Code)
		}
	})

	t.Run("skill from another workspace", func(t *testing.T) {
		h := &SkillHandler{Store: stubStore{get: func(int64) (*models.Skill, error) {
			return &models.Skill{ID: 1, WorkspaceID: ws.ID + 1}, nil
		}}}
		req := withRouteParam(handlerRequest(http.MethodGet, "/api/workspaces/WS/skills/1", ws, ""), "skillID", "1")
		w := serve(t, h.Get, req)
		if w.Code != http.StatusNotFound {
			t.Fatalf("status = %d, want 404", w.Code)
		}
	})
}

func TestHandlerUpdateErrors(t *testing.T) {
	ws := testWorkspace()
	existing := func(int64) (*models.Skill, error) { return &models.Skill{ID: 1, WorkspaceID: ws.ID}, nil }

	tests := []struct {
		name   string
		h      *SkillHandler
		body   string
		status int
	}{
		{
			name:   "invalid json",
			h:      &SkillHandler{Store: stubStore{get: existing}, Tbls: stubTables{}},
			body:   "{",
			status: http.StatusBadRequest,
		},
		{
			name:   "missing name",
			h:      &SkillHandler{Store: stubStore{get: existing}, Tbls: stubTables{}},
			body:   `{"table_ids":[]}`,
			status: http.StatusBadRequest,
		},
		{
			name: "table lookup error",
			h: &SkillHandler{
				Store: stubStore{get: existing},
				Tbls:  stubTables{tableErr: errors.New("table lookup failed")},
			},
			body:   `{"name":"x","table_ids":[3]}`,
			status: http.StatusInternalServerError,
		},
		{
			name: "store error",
			h: &SkillHandler{
				Store: stubStore{get: existing, update: func() (*models.Skill, error) {
					return nil, errors.New("update failed")
				}},
				Tbls: stubTables{},
			},
			body:   `{"name":"x"}`,
			status: http.StatusInternalServerError,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := withRouteParam(handlerRequest(http.MethodPatch, "/api/workspaces/WS/skills/1", ws, tt.body), "skillID", "1")
			w := serve(t, tt.h.Update, req)
			if w.Code != tt.status {
				t.Fatalf("status = %d, want %d (body %s)", w.Code, tt.status, w.Body)
			}
		})
	}
}

func TestHandlerDeleteStoreError(t *testing.T) {
	ws := testWorkspace()
	h := &SkillHandler{Store: stubStore{
		get: func(int64) (*models.Skill, error) { return &models.Skill{ID: 1, WorkspaceID: ws.ID}, nil },
		del: func(int64) error { return errors.New("delete failed") },
	}}

	req := withRouteParam(handlerRequest(http.MethodDelete, "/api/workspaces/WS/skills/1", ws, ""), "skillID", "1")
	w := serve(t, h.Delete, req)
	if w.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500", w.Code)
	}
}

func TestHandlerPreviewErrors(t *testing.T) {
	ws := testWorkspace()

	t.Run("invalid json", func(t *testing.T) {
		h := &SkillHandler{Tbls: stubTables{}}
		w := serve(t, h.Preview, handlerRequest(http.MethodPost, "/api/workspaces/WS/skills/preview", ws, "{"))
		if w.Code != http.StatusBadRequest {
			t.Fatalf("status = %d, want 400", w.Code)
		}
	})

	t.Run("table error", func(t *testing.T) {
		h := &SkillHandler{Tbls: stubTables{tableErr: errors.New("table lookup failed")}}
		w := serve(t, h.Preview, handlerRequest(http.MethodPost, "/api/workspaces/WS/skills/preview", ws,
			`{"table_ids":[3]}`))
		if w.Code != http.StatusInternalServerError {
			t.Fatalf("status = %d, want 500", w.Code)
		}
	})

	t.Run("column error", func(t *testing.T) {
		h := &SkillHandler{Tbls: stubTables{
			table:      &models.Table{ID: 3, WorkspaceID: ws.ID},
			columnsErr: errors.New("columns failed"),
		}}
		w := serve(t, h.Preview, handlerRequest(http.MethodPost, "/api/workspaces/WS/skills/preview", ws,
			`{"table_ids":[3]}`))
		if w.Code != http.StatusInternalServerError {
			t.Fatalf("status = %d, want 500", w.Code)
		}
	})
}

func TestHandlerServeSkillMdErrors(t *testing.T) {
	ws := testWorkspace()
	skill := &models.Skill{ID: 1, WorkspaceID: ws.ID, Name: "Skill", TableIDs: []int64{3}}

	t.Run("workspace lookup error", func(t *testing.T) {
		h := &SkillHandler{Ident: stubTokens{getErr: errors.New("lookup failed")}}
		req := withRouteParam(handlerRequest(http.MethodGet, "/api/workspaces/WS/skills/1/skill.md", nil, ""), "skillID", "1")
		w := serve(t, h.ServeSkillMd, req)
		if w.Code != http.StatusInternalServerError {
			t.Fatalf("status = %d, want 500", w.Code)
		}
	})

	t.Run("workspace not found", func(t *testing.T) {
		h := &SkillHandler{Ident: stubTokens{}}
		req := withRouteParam(handlerRequest(http.MethodGet, "/api/workspaces/WS/skills/1/skill.md", nil, ""), "skillID", "1")
		w := serve(t, h.ServeSkillMd, req)
		if w.Code != http.StatusNotFound {
			t.Fatalf("status = %d, want 404", w.Code)
		}
	})

	t.Run("content generation error", func(t *testing.T) {
		h := &SkillHandler{
			Ident: stubTokens{workspace: ws},
			Store: stubStore{get: func(int64) (*models.Skill, error) { return skill, nil }},
			Tbls:  stubTables{tableErr: errors.New("table lookup failed")},
		}
		req := withRouteParam(handlerRequest(http.MethodGet, "/api/workspaces/WS/skills/1/skill.md", nil, ""), "skillID", "1")
		w := serve(t, h.ServeSkillMd, req)
		if w.Code != http.StatusInternalServerError {
			t.Fatalf("status = %d, want 500", w.Code)
		}
	})

	t.Run("success", func(t *testing.T) {
		h := &SkillHandler{
			Ident: stubTokens{workspace: ws},
			Store: stubStore{get: func(int64) (*models.Skill, error) { return skill, nil }},
			Tbls: stubTables{
				table:   &models.Table{ID: 3, WorkspaceID: ws.ID, Name: "Tasks", Code: "TASKS"},
				columns: []models.Column{{ID: 1, Code: "name", Name: "Name", Type: models.ColumnTypeText}},
			},
		}
		req := withRouteParam(handlerRequest(http.MethodGet, "/api/workspaces/WS/skills/1/skill.md", nil, ""), "skillID", "1")
		w := serve(t, h.ServeSkillMd, req)
		if w.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200", w.Code)
		}
		if !strings.Contains(w.Body.String(), "Skill") {
			t.Errorf("body does not contain skill name: %q", w.Body.String())
		}
		if got := w.Header().Get("Content-Disposition"); got != `attachment; filename="skill.md"` {
			t.Errorf("Content-Disposition = %q", got)
		}
	})
}

func TestHandlerServeContextSuccess(t *testing.T) {
	ws := testWorkspace()
	h := &SkillHandler{
		Ident: stubTokens{workspace: ws},
		Store: stubStore{get: func(int64) (*models.Skill, error) {
			return &models.Skill{ID: 1, WorkspaceID: ws.ID, Name: "Skill"}, nil
		}},
		Tbls: stubTables{},
	}

	req := withRouteParam(handlerRequest(http.MethodGet, "/api/workspaces/WS/skills/1/context", nil, ""), "skillID", "1")
	w := serve(t, h.ServeContext, req)
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", w.Code)
	}
	if w.Body.Len() == 0 {
		t.Error("expected non-empty context body")
	}
}

func TestRequestBaseURL(t *testing.T) {
	tests := []struct {
		name   string
		tls    bool
		header string
		want   string
	}{
		{"plain http", false, "", "http://example.com"},
		{"forwarded proto", false, "https", "https://example.com"},
		{"tls", true, "", "https://example.com"},
		{"tls wins over header", true, "http", "https://example.com"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "http://example.com/", nil)
			if tt.tls {
				req.TLS = &tls.ConnectionState{}
			}
			if tt.header != "" {
				req.Header.Set("X-Forwarded-Proto", tt.header)
			}
			if got := requestBaseURL(req); got != tt.want {
				t.Errorf("requestBaseURL = %q, want %q", got, tt.want)
			}
		})
	}
}
