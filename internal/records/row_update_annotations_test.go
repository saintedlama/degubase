package records_test

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/saintedlama/degubase/internal/testutil"
)

func doRaw(t *testing.T, method, url, body string) (*http.Response, []byte) {
	t.Helper()
	req, err := http.NewRequest(method, url, strings.NewReader(body))
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("%s %s: %v", method, url, err)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read body: %v", err)
	}
	return resp, data
}

func TestRowPutReplaceAndAnnotations(t *testing.T) {
	srv := testutil.NewServer(t)

	wb := testutil.MustReq(t, srv, "POST", "/api/workspaces/", map[string]any{"name": "put"}, http.StatusCreated)
	wsCode := testutil.Field(t, testutil.Obj(t, wb), "code")
	tb := testutil.MustReq(t, srv, "POST", fmt.Sprintf("/api/workspaces/%s/tables/", wsCode), map[string]any{"name": "tasks"}, http.StatusCreated)
	tblCode := testutil.Field(t, testutil.Obj(t, tb), "code")
	base := fmt.Sprintf("/api/workspaces/%s/tables/%s", wsCode, tblCode)

	titleB := testutil.MustReq(t, srv, "POST", base+"/columns/", map[string]any{"name": "title", "type": "text"}, http.StatusCreated)
	titleCode := testutil.Field(t, testutil.Obj(t, titleB), "code")
	statusB := testutil.MustReq(t, srv, "POST", base+"/columns/", map[string]any{"name": "status", "type": "text"}, http.StatusCreated)
	statusCode := testutil.Field(t, testutil.Obj(t, statusB), "code")

	rb := testutil.MustReq(t, srv, "POST", base+"/rows/", map[string]any{
		"data": map[string]any{titleCode: "old", statusCode: "open"},
	}, http.StatusCreated)
	rowID := testutil.Obj(t, rb)["id"].(float64)
	rowPath := fmt.Sprintf("%s/rows/%.0f", base, rowID)

	t.Run("put replaces the row data", func(t *testing.T) {
		resp, body := doRaw(t, http.MethodPut, srv.URL+rowPath,
			fmt.Sprintf(`{"data":{"%s":"new"}}`, titleCode))
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("status = %d, want 200 (body %s)", resp.StatusCode, body)
		}
		if resp.Header.Get("X-Revision-Id") == "" {
			t.Error("X-Revision-Id header is missing")
		}

		var row struct {
			Data map[string]any `json:"data"`
		}
		if err := json.Unmarshal(body, &row); err != nil {
			t.Fatalf("decode row: %v", err)
		}
		if row.Data[titleCode] != "new" {
			t.Errorf("title = %v, want new", row.Data[titleCode])
		}
		if _, ok := row.Data[statusCode]; ok {
			t.Errorf("PUT kept status field: %v", row.Data)
		}
	})

	t.Run("put validation", func(t *testing.T) {
		for _, tt := range []struct {
			name string
			path string
			body string
			want int
		}{
			{"missing data", rowPath, `{}`, http.StatusBadRequest},
			{"invalid body", rowPath, `{`, http.StatusBadRequest},
			{"invalid row id", base + "/rows/not-a-number", `{"data":{"title":"x"}}`, http.StatusBadRequest},
			{"missing row", fmt.Sprintf("%s/rows/99999", base), fmt.Sprintf(`{"data":{"%s":"x"}}`, titleCode), http.StatusNotFound},
		} {
			t.Run(tt.name, func(t *testing.T) {
				resp, _ := doRaw(t, http.MethodPut, srv.URL+tt.path, tt.body)
				if resp.StatusCode != tt.want {
					t.Errorf("status = %d, want %d", resp.StatusCode, tt.want)
				}
			})
		}
	})

	t.Run("annotation create update delete", func(t *testing.T) {
		histPath := rowPath + "/history"
		b := testutil.MustReq(t, srv, "POST", histPath, map[string]any{"annotation": "note"}, http.StatusCreated)
		histID := testutil.Obj(t, b)["id"].(float64)
		entryPath := fmt.Sprintf("%s/%.0f", histPath, histID)

		ub := testutil.MustReq(t, srv, "PATCH", entryPath, map[string]any{"annotation": "updated note"}, http.StatusOK)
		if got := testutil.Obj(t, ub)["annotation"]; got != "updated note" {
			t.Errorf("annotation = %v, want updated note", got)
		}

		testutil.MustReq(t, srv, "DELETE", entryPath, nil, http.StatusNoContent)
		testutil.MustReq(t, srv, "DELETE", entryPath, nil, http.StatusNotFound)
	})

	t.Run("annotation validation", func(t *testing.T) {
		histPath := rowPath + "/history"
		tests := []struct {
			name   string
			method string
			path   string
			body   string
			want   int
		}{
			{"invalid body", http.MethodPost, histPath, `{`, http.StatusBadRequest},
			{"empty annotation", http.MethodPost, histPath, `{"annotation":""}`, http.StatusBadRequest},
			{"missing row", http.MethodPost, fmt.Sprintf("%s/rows/99999/history", base), `{"annotation":"x"}`, http.StatusNotFound},
			{"invalid row id", http.MethodPost, base + "/rows/nope/history", `{"annotation":"x"}`, http.StatusBadRequest},
			{"patch invalid hist id", http.MethodPatch, histPath + "/nope", `{"annotation":"x"}`, http.StatusBadRequest},
			{"patch invalid row id", http.MethodPatch, base + "/rows/nope/history/1", `{"annotation":"x"}`, http.StatusBadRequest},
			{"patch invalid body", http.MethodPatch, histPath + "/1", `{`, http.StatusBadRequest},
			{"patch missing entry", http.MethodPatch, histPath + "/99999", `{"annotation":"x"}`, http.StatusNotFound},
			{"delete invalid hist id", http.MethodDelete, histPath + "/nope", ``, http.StatusBadRequest},
			{"delete missing entry", http.MethodDelete, histPath + "/99999", ``, http.StatusNotFound},
		}

		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				resp, _ := doRaw(t, tt.method, srv.URL+tt.path, tt.body)
				if resp.StatusCode != tt.want {
					t.Errorf("status = %d, want %d", resp.StatusCode, tt.want)
				}
			})
		}
	})

	t.Run("annotating a change entry falls back to change annotation", func(t *testing.T) {
		hb := testutil.MustReq(t, srv, "GET", rowPath+"/history", nil, http.StatusOK)
		var changeID float64
		for _, raw := range testutil.Arr(t, hb) {
			entry := testutil.Obj(t, raw)
			if entry["entry_type"] == "change" && changeID == 0 {
				changeID = entry["id"].(float64)
			}
		}
		if changeID == 0 {
			t.Fatal("no change history entry found")
		}

		testutil.MustReq(t, srv, "PATCH", fmt.Sprintf("%s/history/%.0f", rowPath, changeID),
			map[string]any{"annotation": "explained"}, http.StatusOK)
	})
}
