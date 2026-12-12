package records_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/saintedlama/degubase/internal/identity"
	"github.com/saintedlama/degubase/internal/infrastructure/store"
	"github.com/saintedlama/degubase/internal/models"
	"github.com/saintedlama/degubase/internal/records"
	dbschema "github.com/saintedlama/degubase/internal/schema"
	"github.com/saintedlama/degubase/internal/testutil"
)

func TestBulkPatch(t *testing.T) {
	srv := testutil.NewServer(t)

	wb := testutil.MustReq(t, srv, "POST", "/api/workspaces/", map[string]any{"name": "bulk"}, http.StatusCreated)
	wsCode := testutil.Field(t, testutil.Obj(t, wb), "code")

	tb := testutil.MustReq(t, srv, "POST", fmt.Sprintf("/api/workspaces/%s/tables/", wsCode), map[string]any{"name": "tasks"}, http.StatusCreated)
	tblCode := testutil.Field(t, testutil.Obj(t, tb), "code")
	base := fmt.Sprintf("/api/workspaces/%s/tables/%s", wsCode, tblCode)

	cb := testutil.MustReq(t, srv, "POST", base+"/columns/", map[string]any{"name": "status", "type": "text"}, http.StatusCreated)
	statusCode := testutil.Field(t, testutil.Obj(t, cb), "code")

	rows := make([]float64, 0, 3)
	for _, status := range []string{"open", "open", "closed"} {
		rb := testutil.MustReq(t, srv, "POST", base+"/rows/", map[string]any{
			"data": map[string]any{statusCode: status},
		}, http.StatusCreated)
		rows = append(rows, testutil.Obj(t, rb)["id"].(float64))
	}

	bulkURL := base + "/rows/bulk"
	filters := []map[string]any{{"col": statusCode, "op": "is", "value": "open"}}

	t.Run("preview counts without writing", func(t *testing.T) {
		b := testutil.MustReq(t, srv, "POST", bulkURL, map[string]any{
			"filters": filters,
			"data":    map[string]any{statusCode: "closed"},
			"preview": true,
		}, http.StatusOK)
		o := testutil.Obj(t, b)
		if o["count"] != float64(2) {
			t.Errorf("count = %v, want 2", o["count"])
		}
		if _, ok := o["updated"]; ok {
			t.Errorf("preview response contains updated: %v", o)
		}

		rb := testutil.MustReq(t, srv, "GET", fmt.Sprintf("%s/rows/%.0f", base, rows[0]), nil, http.StatusOK)
		data := testutil.Obj(t, testutil.Obj(t, rb)["data"])
		if data[statusCode] != "open" {
			t.Errorf("preview modified row: %v", data)
		}
	})

	t.Run("applies the patch to matching rows", func(t *testing.T) {
		b := testutil.MustReq(t, srv, "POST", bulkURL, map[string]any{
			"filters": filters,
			"data":    map[string]any{statusCode: "closed"},
		}, http.StatusOK)
		o := testutil.Obj(t, b)
		if o["updated"] != float64(2) {
			t.Errorf("updated = %v, want 2", o["updated"])
		}

		for i := 0; i < 2; i++ {
			rb := testutil.MustReq(t, srv, "GET", fmt.Sprintf("%s/rows/%.0f", base, rows[i]), nil, http.StatusOK)
			data := testutil.Obj(t, testutil.Obj(t, rb)["data"])
			if data[statusCode] != "closed" {
				t.Errorf("row %d not patched: %v", i, data)
			}
		}

		// The patch is recorded in row history.
		hb := testutil.MustReq(t, srv, "GET", fmt.Sprintf("%s/rows/%.0f/history", base, rows[0]), nil, http.StatusOK)
		if entries := testutil.Arr(t, hb); len(entries) < 2 {
			t.Errorf("history entries = %d, want create + bulk patch", len(entries))
		}
	})

	t.Run("requires data unless preview", func(t *testing.T) {
		testutil.MustReq(t, srv, "POST", bulkURL, map[string]any{"filters": filters}, http.StatusBadRequest)
	})

	t.Run("rejects invalid json", func(t *testing.T) {
		resp, err := http.Post(srv.URL+bulkURL, "application/json", strings.NewReader("{"))
		if err != nil {
			t.Fatalf("POST bulk: %v", err)
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusBadRequest {
			t.Errorf("status = %d, want 400", resp.StatusCode)
		}
	})
}

func TestRowServiceDeleteRow(t *testing.T) {
	st, err := store.New(":memory:")
	if err != nil {
		t.Fatalf("store.New: %v", err)
	}
	t.Cleanup(func() { _ = st.DB().Close() })

	idents := identity.NewSQLite(st.DB())
	schem := dbschema.NewSQLite(st.DB())
	recs := records.NewSQLite(st.DB())
	svc := &records.RowService{Store: recs, Cols: schem}

	ctx := context.Background()
	ws, err := idents.CreateWorkspace(ctx, "Workspace", "", "WS")
	if err != nil {
		t.Fatalf("CreateWorkspace: %v", err)
	}
	tbl, err := schem.CreateTable(ctx, ws.ID, "Tasks", "", "", "TASKS")
	if err != nil {
		t.Fatalf("CreateTable: %v", err)
	}
	other, err := schem.CreateTable(ctx, ws.ID, "Other", "", "", "OTHER")
	if err != nil {
		t.Fatalf("CreateTable: %v", err)
	}
	if _, err := schem.CreateColumn(ctx, tbl.ID, "Name", models.ColumnTypeText, nil); err != nil {
		t.Fatalf("CreateColumn: %v", err)
	}

	row, err := svc.CreateRow(ctx, tbl.ID, json.RawMessage(`{"name":"alpha"}`))
	if err != nil {
		t.Fatalf("CreateRow: %v", err)
	}

	if err := svc.DeleteRow(ctx, other.ID, row.ID); err == nil {
		t.Error("DeleteRow succeeded for a row in another table")
	}
	if err := svc.DeleteRow(ctx, tbl.ID, 99999); err == nil {
		t.Error("DeleteRow succeeded for a missing row")
	}
	if err := svc.DeleteRow(ctx, tbl.ID, row.ID); err != nil {
		t.Fatalf("DeleteRow: %v", err)
	}

	got, err := svc.GetRow(ctx, tbl.ID, row.ID)
	if err != nil {
		t.Fatalf("GetRow: %v", err)
	}
	if got != nil {
		t.Errorf("GetRow after delete = %+v, want nil", got)
	}
}
