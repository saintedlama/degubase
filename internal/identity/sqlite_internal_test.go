package identity

import (
	"context"
	"testing"

	"github.com/saintedlama/degubase/internal/infrastructure/store"
)

func newIdentityStore(t *testing.T) *SQLite {
	t.Helper()
	st, err := store.New(":memory:")
	if err != nil {
		t.Fatalf("store.New: %v", err)
	}
	t.Cleanup(func() { _ = st.DB().Close() })
	return NewSQLite(st.DB())
}

func closedIdentityStore(t *testing.T) *SQLite {
	t.Helper()
	st, err := store.New(":memory:")
	if err != nil {
		t.Fatalf("store.New: %v", err)
	}
	if err := st.DB().Close(); err != nil {
		t.Fatalf("close database: %v", err)
	}
	return NewSQLite(st.DB())
}

func TestUpdateWorkspaceBranches(t *testing.T) {
	s := newIdentityStore(t)
	ctx := context.Background()

	ws, err := s.CreateWorkspace(ctx, "Workspace", "context", "WS")
	if err != nil {
		t.Fatalf("CreateWorkspace: %v", err)
	}
	if !ws.MCPEnabled {
		t.Error("MCPEnabled = false, want default true")
	}

	updated, err := s.UpdateWorkspace(ctx, ws.ID, "Renamed", "new context", nil)
	if err != nil {
		t.Fatalf("UpdateWorkspace without mcp flag: %v", err)
	}
	if updated.Name != "Renamed" || updated.Context != "new context" {
		t.Errorf("updated = %+v", updated)
	}
	if !updated.MCPEnabled {
		t.Error("MCPEnabled changed when not requested")
	}

	disabled := false
	updated, err = s.UpdateWorkspace(ctx, ws.ID, "Renamed", "new context", &disabled)
	if err != nil {
		t.Fatalf("UpdateWorkspace disable: %v", err)
	}
	if updated.MCPEnabled {
		t.Error("MCPEnabled = true, want false")
	}

	enabled := true
	updated, err = s.UpdateWorkspace(ctx, ws.ID, "Renamed", "new context", &enabled)
	if err != nil {
		t.Fatalf("UpdateWorkspace enable: %v", err)
	}
	if !updated.MCPEnabled {
		t.Error("MCPEnabled = false, want true")
	}

	missing, err := s.UpdateWorkspace(ctx, 99999, "X", "", nil)
	if err != nil {
		t.Fatalf("UpdateWorkspace missing: %v", err)
	}
	if missing != nil {
		t.Errorf("UpdateWorkspace missing = %+v, want nil", missing)
	}
}

func TestGetWorkspaceTokenByHash(t *testing.T) {
	s := newIdentityStore(t)
	ctx := context.Background()

	ws, err := s.CreateWorkspace(ctx, "Workspace", "", "WS")
	if err != nil {
		t.Fatalf("CreateWorkspace: %v", err)
	}
	created, err := s.CreateWorkspaceToken(ctx, ws.ID, "agent", "hash-abc", "degu_abc", nil)
	if err != nil {
		t.Fatalf("CreateWorkspaceToken: %v", err)
	}

	found, err := s.GetWorkspaceTokenByHash(ctx, "hash-abc")
	if err != nil {
		t.Fatalf("GetWorkspaceTokenByHash: %v", err)
	}
	if found == nil || found.ID != created.ID || found.WorkspaceID != ws.ID {
		t.Fatalf("GetWorkspaceTokenByHash = %+v, want token %d", found, created.ID)
	}
	if found.Name != "agent" || found.Prefix != "degu_abc" {
		t.Errorf("token = %+v", found)
	}
	if found.CreatedAt.IsZero() {
		t.Error("CreatedAt is zero")
	}

	missing, err := s.GetWorkspaceTokenByHash(ctx, "unknown-hash")
	if err != nil {
		t.Fatalf("GetWorkspaceTokenByHash unknown: %v", err)
	}
	if missing != nil {
		t.Errorf("GetWorkspaceTokenByHash unknown = %+v, want nil", missing)
	}
}

func TestNewWorkspaceCodeUniqueness(t *testing.T) {
	s := newIdentityStore(t)
	ctx := context.Background()

	first, err := s.CreateWorkspace(ctx, "First", "", "")
	if err != nil {
		t.Fatalf("CreateWorkspace: %v", err)
	}
	if first.Code != "CODE" {
		t.Errorf("default code = %q, want CODE", first.Code)
	}
	second, err := s.CreateWorkspace(ctx, "Second", "", "")
	if err != nil {
		t.Fatalf("CreateWorkspace: %v", err)
	}
	if second.Code != "COD2" {
		t.Errorf("collision code = %q, want COD2", second.Code)
	}

	third, err := s.CreateWorkspace(ctx, "Third", "", "TEST")
	if err != nil {
		t.Fatalf("CreateWorkspace: %v", err)
	}
	if third.Code != "TEST" {
		t.Errorf("code = %q, want TEST", third.Code)
	}
	fourth, err := s.CreateWorkspace(ctx, "Fourth", "", "TEST")
	if err != nil {
		t.Fatalf("CreateWorkspace: %v", err)
	}
	if fourth.Code != "TES2" {
		t.Errorf("collision code = %q, want TES2", fourth.Code)
	}
}

func TestGetUserUnknownReturnsNil(t *testing.T) {
	s := newIdentityStore(t)

	u, err := s.GetUserByUsername(context.Background(), "ghost")
	if err != nil {
		t.Fatalf("GetUserByUsername: %v", err)
	}
	if u != nil {
		t.Errorf("GetUserByUsername = %+v, want nil", u)
	}

	ws, err := s.GetWorkspaceByCode(context.Background(), "NOPE")
	if err != nil {
		t.Fatalf("GetWorkspaceByCode: %v", err)
	}
	if ws != nil {
		t.Errorf("GetWorkspaceByCode = %+v, want nil", ws)
	}
}

func TestStoreErrorPaths(t *testing.T) {
	s := closedIdentityStore(t)
	ctx := context.Background()

	if _, err := s.ListWorkspaces(ctx); err == nil {
		t.Error("ListWorkspaces succeeded on a closed database")
	}
	if _, err := s.CreateWorkspace(ctx, "x", "", "X"); err == nil {
		t.Error("CreateWorkspace succeeded on a closed database")
	}
	if _, err := s.GetWorkspace(ctx, 1); err == nil {
		t.Error("GetWorkspace succeeded on a closed database")
	}
	if _, err := s.GetWorkspaceByCode(ctx, "X"); err == nil {
		t.Error("GetWorkspaceByCode succeeded on a closed database")
	}
	if _, err := s.UpdateWorkspace(ctx, 1, "x", "", nil); err == nil {
		t.Error("UpdateWorkspace succeeded on a closed database")
	}
	disabled := false
	if _, err := s.UpdateWorkspace(ctx, 1, "x", "", &disabled); err == nil {
		t.Error("UpdateWorkspace with mcp flag succeeded on a closed database")
	}
	if err := s.DeleteWorkspace(ctx, 1); err == nil {
		t.Error("DeleteWorkspace succeeded on a closed database")
	}
	if _, err := s.CountUsers(ctx); err == nil {
		t.Error("CountUsers succeeded on a closed database")
	}
	if _, err := s.CreateUser(ctx, "x", "X", "hash", false); err == nil {
		t.Error("CreateUser succeeded on a closed database")
	}
	if _, err := s.ListUsers(ctx); err == nil {
		t.Error("ListUsers succeeded on a closed database")
	}
	if err := s.DeleteUser(ctx, 1); err == nil {
		t.Error("DeleteUser succeeded on a closed database")
	}
	if _, err := s.GetUserPasswordHashByUsername(ctx, "x"); err == nil {
		t.Error("GetUserPasswordHashByUsername succeeded on a closed database")
	}
	if _, err := s.CreateWorkspaceToken(ctx, 1, "t", "h", "p", nil); err == nil {
		t.Error("CreateWorkspaceToken succeeded on a closed database")
	}
	if _, err := s.ListWorkspaceTokens(ctx, 1); err == nil {
		t.Error("ListWorkspaceTokens succeeded on a closed database")
	}
	if _, err := s.GetWorkspaceTokenByHash(ctx, "h"); err == nil {
		t.Error("GetWorkspaceTokenByHash succeeded on a closed database")
	}
	if err := s.DeleteWorkspaceToken(ctx, 1); err == nil {
		t.Error("DeleteWorkspaceToken succeeded on a closed database")
	}
}
