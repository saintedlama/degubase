package jobs_test

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/saintedlama/degubase/internal/infrastructure/store"
	"github.com/saintedlama/degubase/internal/jobs"
	"github.com/saintedlama/degubase/internal/models"
)

func newJobStore(t *testing.T) *jobs.SQLite {
	t.Helper()
	st, err := store.New(":memory:")
	if err != nil {
		t.Fatalf("store.New: %v", err)
	}
	t.Cleanup(func() { _ = st.DB().Close() })
	return jobs.NewSQLite(st.DB())
}

func TestSQLiteJobLifecycle(t *testing.T) {
	s := newJobStore(t)
	ctx := context.Background()

	id, err := s.StartJob(ctx, "scheduled-snapshot")
	if err != nil {
		t.Fatalf("StartJob: %v", err)
	}
	if id <= 0 {
		t.Fatalf("StartJob id = %d, want positive", id)
	}

	runs, err := s.ListJobRuns(ctx, 10, 0)
	if err != nil {
		t.Fatalf("ListJobRuns: %v", err)
	}
	if len(runs) != 1 {
		t.Fatalf("got %d runs, want 1", len(runs))
	}
	run := runs[0]
	if run.JobName != "scheduled-snapshot" {
		t.Errorf("JobName = %q, want %q", run.JobName, "scheduled-snapshot")
	}
	if run.Status != "running" {
		t.Errorf("Status = %q, want %q", run.Status, "running")
	}
	if run.Outcome != "" || run.Log != "" {
		t.Errorf("Outcome/Log = %q/%q, want empty", run.Outcome, run.Log)
	}
	if run.StartedAt.IsZero() {
		t.Error("StartedAt is zero")
	}
	if run.FinishedAt != nil {
		t.Errorf("FinishedAt = %v, want nil", run.FinishedAt)
	}

	if err := s.FinalizeJob(ctx, id, "completed", "snapshot written", "line 1\nline 2"); err != nil {
		t.Fatalf("FinalizeJob: %v", err)
	}

	runs, err = s.ListJobRuns(ctx, 10, 0)
	if err != nil {
		t.Fatalf("ListJobRuns: %v", err)
	}
	run = runs[0]
	if run.Status != "completed" {
		t.Errorf("Status = %q, want %q", run.Status, "completed")
	}
	if run.Outcome != "snapshot written" {
		t.Errorf("Outcome = %q, want %q", run.Outcome, "snapshot written")
	}
	if run.Log != "line 1\nline 2" {
		t.Errorf("Log = %q, want %q", run.Log, "line 1\nline 2")
	}
	if run.FinishedAt == nil {
		t.Fatal("FinishedAt is nil after finalize")
	}
	if run.FinishedAt.Before(run.StartedAt) {
		t.Errorf("FinishedAt %s is before StartedAt %s", run.FinishedAt, run.StartedAt)
	}

	total, err := s.CountJobRuns(ctx)
	if err != nil {
		t.Fatalf("CountJobRuns: %v", err)
	}
	if total != 1 {
		t.Errorf("CountJobRuns = %d, want 1", total)
	}
}

func TestSQLiteListJobRunsIsNewestFirstAndPaginated(t *testing.T) {
	s := newJobStore(t)
	ctx := context.Background()

	for _, name := range []string{"job-1", "job-2", "job-3", "job-4", "job-5"} {
		if _, err := s.StartJob(ctx, name); err != nil {
			t.Fatalf("StartJob(%q): %v", name, err)
		}
	}

	firstPage, err := s.ListJobRuns(ctx, 2, 0)
	if err != nil {
		t.Fatalf("ListJobRuns first page: %v", err)
	}
	if got, want := jobNames(firstPage), []string{"job-5", "job-4"}; !equalStrings(got, want) {
		t.Errorf("first page = %v, want %v", got, want)
	}

	secondPage, err := s.ListJobRuns(ctx, 2, 2)
	if err != nil {
		t.Fatalf("ListJobRuns second page: %v", err)
	}
	if got, want := jobNames(secondPage), []string{"job-3", "job-2"}; !equalStrings(got, want) {
		t.Errorf("second page = %v, want %v", got, want)
	}

	total, err := s.CountJobRuns(ctx)
	if err != nil {
		t.Fatalf("CountJobRuns: %v", err)
	}
	if total != 5 {
		t.Errorf("CountJobRuns = %d, want 5", total)
	}
}

func TestSQLiteListJobRunsEmpty(t *testing.T) {
	s := newJobStore(t)

	runs, err := s.ListJobRuns(context.Background(), 10, 0)
	if err != nil {
		t.Fatalf("ListJobRuns: %v", err)
	}
	if len(runs) != 0 {
		t.Errorf("got %d runs, want 0", len(runs))
	}

	total, err := s.CountJobRuns(context.Background())
	if err != nil {
		t.Fatalf("CountJobRuns: %v", err)
	}
	if total != 0 {
		t.Errorf("CountJobRuns = %d, want 0", total)
	}
}

func TestSQLiteCreatesJobRunsTableOnDemand(t *testing.T) {
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatalf("sql.Open: %v", err)
	}
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = db.Close() })

	s := jobs.NewSQLite(db)
	if _, err := s.StartJob(context.Background(), "first"); err != nil {
		t.Fatalf("StartJob on empty database: %v", err)
	}
}

func TestSQLiteErrorPaths(t *testing.T) {
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatalf("sql.Open: %v", err)
	}
	db.SetMaxOpenConns(1)
	s := jobs.NewSQLite(db)

	if err := db.Close(); err != nil {
		t.Fatalf("close database: %v", err)
	}

	ctx := context.Background()
	if _, err := s.StartJob(ctx, "job"); err == nil {
		t.Error("StartJob succeeded on a closed database, want error")
	}
	if _, err := s.ListJobRuns(ctx, 10, 0); err == nil {
		t.Error("ListJobRuns succeeded on a closed database, want error")
	}
	if _, err := s.CountJobRuns(ctx); err == nil {
		t.Error("CountJobRuns succeeded on a closed database, want error")
	}
	if err := s.FinalizeJob(ctx, 1, "completed", "", ""); err == nil {
		t.Error("FinalizeJob succeeded on a closed database, want error")
	}
}

type fakeJobStore struct {
	runs      []models.JobRun
	total     int64
	listErr   error
	countErr  error
	gotLimit  int
	gotOffset int
}

func (f *fakeJobStore) StartJob(context.Context, string) (int64, error) { return 0, nil }

func (f *fakeJobStore) FinalizeJob(context.Context, int64, string, string, string) error {
	return nil
}

func (f *fakeJobStore) ListJobRuns(_ context.Context, limit, offset int) ([]models.JobRun, error) {
	f.gotLimit = limit
	f.gotOffset = offset
	if f.listErr != nil {
		return nil, f.listErr
	}
	return f.runs, nil
}

func (f *fakeJobStore) CountJobRuns(context.Context) (int64, error) {
	if f.countErr != nil {
		return 0, f.countErr
	}
	return f.total, nil
}

func TestHandlerListJobRuns(t *testing.T) {
	fake := &fakeJobStore{
		runs:  []models.JobRun{{ID: 7, JobName: "scheduled-snapshot", Status: "completed"}},
		total: 3,
	}
	h := &jobs.Handler{Store: fake}

	req := httptest.NewRequest(http.MethodGet, "/api/jobs?page=2&pageSize=10", nil)
	w := httptest.NewRecorder()
	h.ListJobRuns(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", w.Code, http.StatusOK)
	}
	if got := w.Header().Get("Content-Type"); got != "application/json" {
		t.Errorf("Content-Type = %q, want application/json", got)
	}
	if fake.gotLimit != 10 || fake.gotOffset != 10 {
		t.Errorf("store received limit=%d offset=%d, want 10/10", fake.gotLimit, fake.gotOffset)
	}

	var body models.PagedResult[models.JobRun]
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if len(body.Data) != 1 || body.Data[0].ID != 7 {
		t.Errorf("Data = %+v, want one run with ID 7", body.Data)
	}
	if body.Total != 3 {
		t.Errorf("Total = %d, want 3", body.Total)
	}
	if body.Page != 2 || body.PageSize != 10 {
		t.Errorf("Page/PageSize = %d/%d, want 2/10", body.Page, body.PageSize)
	}
	if body.TotalPages != 1 {
		t.Errorf("TotalPages = %d, want 1", body.TotalPages)
	}
}

func TestHandlerListJobRunsStoreErrors(t *testing.T) {
	tests := []struct {
		name  string
		store *fakeJobStore
	}{
		{"list error", &fakeJobStore{listErr: errors.New("list failed")}},
		{"count error", &fakeJobStore{countErr: errors.New("count failed")}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := &jobs.Handler{Store: tt.store}
			w := httptest.NewRecorder()
			h.ListJobRuns(w, httptest.NewRequest(http.MethodGet, "/api/jobs", nil))

			if w.Code != http.StatusInternalServerError {
				t.Fatalf("status = %d, want %d", w.Code, http.StatusInternalServerError)
			}

			var body struct {
				Error string `json:"error"`
				Code  string `json:"code"`
			}
			if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
				t.Fatalf("decode response: %v", err)
			}
			if body.Code != "internal_error" {
				t.Errorf("code = %q, want internal_error", body.Code)
			}
			if body.Error == "" {
				t.Error("error message is empty")
			}
		})
	}
}

func jobNames(runs []models.JobRun) []string {
	names := make([]string, len(runs))
	for i, run := range runs {
		names[i] = run.JobName
	}
	return names
}

func equalStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func TestJobRunTimestampsRoundTrip(t *testing.T) {
	s := newJobStore(t)
	ctx := context.Background()

	id, err := s.StartJob(ctx, "timestamped")
	if err != nil {
		t.Fatalf("StartJob: %v", err)
	}
	if err := s.FinalizeJob(ctx, id, "failed", "boom", "trace"); err != nil {
		t.Fatalf("FinalizeJob: %v", err)
	}

	runs, err := s.ListJobRuns(ctx, 1, 0)
	if err != nil {
		t.Fatalf("ListJobRuns: %v", err)
	}
	if len(runs) != 1 {
		t.Fatalf("got %d runs, want 1", len(runs))
	}

	run := runs[0]
	if run.StartedAt.Location() != time.UTC {
		t.Errorf("StartedAt location = %s, want UTC", run.StartedAt.Location())
	}
	if run.FinishedAt == nil {
		t.Fatal("FinishedAt is nil")
	}
	if run.FinishedAt.Location() != time.UTC {
		t.Errorf("FinishedAt location = %s, want UTC", run.FinishedAt.Location())
	}
}
