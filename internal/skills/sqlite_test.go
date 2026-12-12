package skills_test

import (
	"context"
	"database/sql"
	"slices"
	"testing"

	"github.com/saintedlama/degubase/internal/infrastructure/store"
	"github.com/saintedlama/degubase/internal/skills"
)

func newSkillStore(t *testing.T) (*skills.SQLite, *sql.DB) {
	t.Helper()
	st, err := store.New(":memory:")
	if err != nil {
		t.Fatalf("store.New: %v", err)
	}
	t.Cleanup(func() { _ = st.DB().Close() })
	if _, err := st.DB().Exec(`INSERT INTO workspaces (id, code, name) VALUES (1, 'WS', 'Workspace')`); err != nil {
		t.Fatalf("insert workspace: %v", err)
	}
	return skills.NewSQLite(st.DB()), st.DB()
}

func TestSQLiteSkillCRUD(t *testing.T) {
	s, _ := newSkillStore(t)
	ctx := context.Background()

	created, err := s.CreateSkill(ctx, 1, "Task Manager", "Manage tasks", []int64{5, 6}, []string{"read"}, nil)
	if err != nil {
		t.Fatalf("CreateSkill: %v", err)
	}
	if created.ID == 0 || created.Name != "Task Manager" {
		t.Errorf("created skill = %+v", created)
	}
	if !slices.Equal(created.TableIDs, []int64{5, 6}) {
		t.Errorf("TableIDs = %v, want [5 6]", created.TableIDs)
	}
	if !slices.Equal(created.Operations, []string{"read"}) {
		t.Errorf("Operations = %v, want [read]", created.Operations)
	}
	if created.CreatedAt.IsZero() {
		t.Error("CreatedAt is zero")
	}

	got, err := s.GetSkill(ctx, created.ID)
	if err != nil {
		t.Fatalf("GetSkill: %v", err)
	}
	if got == nil || got.ID != created.ID {
		t.Fatalf("GetSkill = %+v, want id %d", got, created.ID)
	}

	list, err := s.ListSkills(ctx, 1)
	if err != nil {
		t.Fatalf("ListSkills: %v", err)
	}
	if len(list) != 1 {
		t.Fatalf("ListSkills = %d skills, want 1", len(list))
	}

	if list, err := s.ListSkills(ctx, 2); err != nil || len(list) != 0 {
		t.Fatalf("ListSkills(other workspace) = %v, %v; want empty", list, err)
	}

	updated, err := s.UpdateSkill(ctx, created.ID, "Task Manager v2", "Manage tasks v2", []int64{7}, []string{"read", "update"})
	if err != nil {
		t.Fatalf("UpdateSkill: %v", err)
	}
	if updated.Name != "Task Manager v2" || updated.Description != "Manage tasks v2" {
		t.Errorf("updated skill = %+v", updated)
	}
	if !slices.Equal(updated.TableIDs, []int64{7}) || !slices.Equal(updated.Operations, []string{"read", "update"}) {
		t.Errorf("updated tables/operations = %v / %v", updated.TableIDs, updated.Operations)
	}

	if err := s.DeleteSkill(ctx, created.ID); err != nil {
		t.Fatalf("DeleteSkill: %v", err)
	}
	gone, err := s.GetSkill(ctx, created.ID)
	if err != nil {
		t.Fatalf("GetSkill after delete: %v", err)
	}
	if gone != nil {
		t.Errorf("GetSkill after delete = %+v, want nil", gone)
	}
}

func TestSQLiteSkillDefaults(t *testing.T) {
	s, _ := newSkillStore(t)
	ctx := context.Background()

	created, err := s.CreateSkill(ctx, 1, "Defaults", "", nil, nil, nil)
	if err != nil {
		t.Fatalf("CreateSkill: %v", err)
	}
	want := []string{"read", "create", "update", "delete"}
	if !slices.Equal(created.Operations, want) {
		t.Errorf("default operations = %v, want %v", created.Operations, want)
	}
	if created.TokenID != nil {
		t.Errorf("TokenID = %v, want nil", created.TokenID)
	}

	updated, err := s.UpdateSkill(ctx, created.ID, "Defaults", "", nil, nil)
	if err != nil {
		t.Fatalf("UpdateSkill: %v", err)
	}
	if !slices.Equal(updated.Operations, want) {
		t.Errorf("updated default operations = %v, want %v", updated.Operations, want)
	}
}

func TestSQLiteSkillTokenID(t *testing.T) {
	s, db := newSkillStore(t)
	tokenID := int64(42)

	if _, err := db.Exec(`
		INSERT INTO workspace_tokens (id, workspace_id, name, token_hash, prefix, created_at)
		VALUES (42, 1, 'token', 'hash-42', 'degu_', '2026-01-01T00:00:00Z')`); err != nil {
		t.Fatalf("insert token: %v", err)
	}

	created, err := s.CreateSkill(context.Background(), 1, "With Token", "", nil, nil, &tokenID)
	if err != nil {
		t.Fatalf("CreateSkill: %v", err)
	}
	if created.TokenID == nil || *created.TokenID != tokenID {
		t.Errorf("TokenID = %v, want %d", created.TokenID, tokenID)
	}
}

func TestSQLiteSkillInvalidJSONFallsBackToDefaults(t *testing.T) {
	s, db := newSkillStore(t)

	res, err := db.Exec(`
		INSERT INTO skills (workspace_id, name, description, table_ids, operations, token_id)
		VALUES (1, 'Broken', '', 'not-json', 'also-not-json', NULL)`)
	if err != nil {
		t.Fatalf("insert broken skill: %v", err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		t.Fatalf("LastInsertId: %v", err)
	}

	list, err := s.ListSkills(context.Background(), 1)
	if err != nil {
		t.Fatalf("ListSkills: %v", err)
	}
	if len(list) != 1 {
		t.Fatalf("ListSkills = %d skills, want 1", len(list))
	}
	if list[0].TableIDs == nil {
		t.Error("TableIDs = nil, want empty slice")
	}
	want := []string{"read", "create", "update", "delete"}
	if !slices.Equal(list[0].Operations, want) {
		t.Errorf("Operations = %v, want %v", list[0].Operations, want)
	}

	got, err := s.GetSkill(context.Background(), id)
	if err != nil {
		t.Fatalf("GetSkill: %v", err)
	}
	if got == nil || !slices.Equal(got.Operations, want) {
		t.Errorf("GetSkill = %+v, want default operations", got)
	}
}

func TestSQLiteSkillErrors(t *testing.T) {
	s, db := newSkillStore(t)
	if err := db.Close(); err != nil {
		t.Fatalf("close database: %v", err)
	}

	ctx := context.Background()
	if _, err := s.ListSkills(ctx, 1); err == nil {
		t.Error("ListSkills succeeded on a closed database")
	}
	if _, err := s.CreateSkill(ctx, 1, "x", "", nil, nil, nil); err == nil {
		t.Error("CreateSkill succeeded on a closed database")
	}
	if _, err := s.GetSkill(ctx, 1); err == nil {
		t.Error("GetSkill succeeded on a closed database")
	}
	if _, err := s.UpdateSkill(ctx, 1, "x", "", nil, nil); err == nil {
		t.Error("UpdateSkill succeeded on a closed database")
	}
	if err := s.DeleteSkill(ctx, 1); err == nil {
		t.Error("DeleteSkill succeeded on a closed database")
	}
}
