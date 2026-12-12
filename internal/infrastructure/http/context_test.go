package http

import (
	"context"
	"net/http/httptest"
	"testing"

	"github.com/saintedlama/degubase/internal/models"
)

func TestContextAccessors(t *testing.T) {
	ws := &models.Workspace{ID: 1, Code: "WS"}
	table := &models.Table{ID: 2, Code: "TASKS"}
	user := &models.User{ID: 3, Username: "chris"}

	ctx := context.WithValue(context.Background(), CtxWorkspace, ws)
	ctx = context.WithValue(ctx, CtxTable, table)
	ctx = context.WithValue(ctx, CtxUser, user)
	ctx = context.WithValue(ctx, CtxTokenWsID, int64(7))

	req := httptest.NewRequest("GET", "/", nil).WithContext(ctx)

	if got := WorkspaceFromCtx(req); got != ws {
		t.Errorf("WorkspaceFromCtx = %+v, want %+v", got, ws)
	}
	if got := TableFromCtx(req); got != table {
		t.Errorf("TableFromCtx = %+v, want %+v", got, table)
	}
	if got := UserFromCtx(req); got != user {
		t.Errorf("UserFromCtx = %+v, want %+v", got, user)
	}
	if got, ok := TokenWsIDFromCtx(req); !ok || got != 7 {
		t.Errorf("TokenWsIDFromCtx = (%d, %t), want (7, true)", got, ok)
	}
}

func TestContextAccessorsMissingValues(t *testing.T) {
	req := httptest.NewRequest("GET", "/", nil)

	if got := WorkspaceFromCtx(req); got != nil {
		t.Errorf("WorkspaceFromCtx = %+v, want nil", got)
	}
	if got := TableFromCtx(req); got != nil {
		t.Errorf("TableFromCtx = %+v, want nil", got)
	}
	if got := UserFromCtx(req); got != nil {
		t.Errorf("UserFromCtx = %+v, want nil", got)
	}
	if got, ok := TokenWsIDFromCtx(req); ok || got != 0 {
		t.Errorf("TokenWsIDFromCtx = (%d, %t), want (0, false)", got, ok)
	}
}

func TestContextAccessorsRejectWrongType(t *testing.T) {
	ctx := context.WithValue(context.Background(), CtxWorkspace, "not-a-workspace")
	ctx = context.WithValue(ctx, CtxTokenWsID, "42")

	req := httptest.NewRequest("GET", "/", nil).WithContext(ctx)

	if got := WorkspaceFromCtx(req); got != nil {
		t.Errorf("WorkspaceFromCtx = %+v, want nil", got)
	}
	if got, ok := TokenWsIDFromCtx(req); ok || got != 0 {
		t.Errorf("TokenWsIDFromCtx = (%d, %t), want (0, false)", got, ok)
	}
}
