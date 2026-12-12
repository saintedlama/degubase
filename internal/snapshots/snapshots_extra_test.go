package snapshots_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/saintedlama/degubase/internal/infrastructure/store"
	"github.com/saintedlama/degubase/internal/jobs"
	"github.com/saintedlama/degubase/internal/snapshots"
)

func TestListSnapshotsHandler(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"20260101-000000.db", "20260102-000000.db", "notes.txt"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("x"), 0o600); err != nil {
			t.Fatalf("write %s: %v", name, err)
		}
	}

	h := &snapshots.Handler{SnapshotDir: dir}
	w := httptest.NewRecorder()
	h.ListSnapshots(w, httptest.NewRequest(http.MethodGet, "/api/admin/snapshots", nil))

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 (body %s)", w.Code, w.Body)
	}
	var snaps []snapshots.Snapshot
	if err := json.Unmarshal(w.Body.Bytes(), &snaps); err != nil {
		t.Fatalf("decode snapshots: %v", err)
	}
	if len(snaps) != 2 {
		t.Fatalf("got %d snapshots, want 2", len(snaps))
	}
	if snaps[0].ID != "20260102-000000" {
		t.Errorf("first snapshot = %q, want newest first", snaps[0].ID)
	}
}

func TestListSnapshotsHandlerError(t *testing.T) {
	// A path component longer than the filesystem limit fails with an error
	// that is not "not exist", so List returns it instead of an empty list.
	h := &snapshots.Handler{SnapshotDir: filepath.Join(t.TempDir(), strings.Repeat("a", 300))}
	w := httptest.NewRecorder()
	h.ListSnapshots(w, httptest.NewRequest(http.MethodGet, "/api/admin/snapshots", nil))

	if w.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500", w.Code)
	}
}

func TestScheduledJob(t *testing.T) {
	t.Run("creates a snapshot and records the run", func(t *testing.T) {
		dir := t.TempDir()
		dbPath := filepath.Join(dir, "live.db")
		snapshotDir := filepath.Join(dir, "snapshots")

		st, err := store.New("file:" + dbPath + "?_pragma=foreign_keys(1)")
		if err != nil {
			t.Fatalf("store.New: %v", err)
		}
		t.Cleanup(func() { _ = st.DB().Close() })

		jobDB, err := store.New(":memory:")
		if err != nil {
			t.Fatalf("job store.New: %v", err)
		}
		t.Cleanup(func() { _ = jobDB.DB().Close() })
		jobStore := jobs.NewSQLite(jobDB.DB())

		// An old snapshot that must be pruned because MaxSnapshots is 1.
		if err := os.MkdirAll(snapshotDir, 0o755); err != nil {
			t.Fatalf("create snapshot dir: %v", err)
		}
		oldSnapshot := filepath.Join(snapshotDir, "20200101-000000.db")
		if err := os.WriteFile(oldSnapshot, []byte("old"), 0o600); err != nil {
			t.Fatalf("write old snapshot: %v", err)
		}

		snapshots.ScheduledJob(st.DB(), snapshotDir, 1, jobStore)()

		runs, err := jobStore.ListJobRuns(context.Background(), 10, 0)
		if err != nil {
			t.Fatalf("ListJobRuns: %v", err)
		}
		if len(runs) != 1 {
			t.Fatalf("got %d job runs, want 1", len(runs))
		}
		run := runs[0]
		if run.JobName != "scheduled-snapshot" {
			t.Errorf("JobName = %q", run.JobName)
		}
		if run.Status != "completed" {
			t.Errorf("Status = %q, want completed (log %q)", run.Status, run.Log)
		}
		if !strings.HasPrefix(run.Outcome, "Snapshot ") {
			t.Errorf("Outcome = %q, want snapshot summary", run.Outcome)
		}
		if !strings.Contains(run.Log, "snapshot_id=") {
			t.Errorf("Log = %q, want snapshot_id", run.Log)
		}
		if run.FinishedAt == nil {
			t.Error("FinishedAt is nil")
		}

		if _, err := os.Stat(oldSnapshot); !os.IsNotExist(err) {
			t.Error("old snapshot was not pruned")
		}
		entries, err := os.ReadDir(snapshotDir)
		if err != nil {
			t.Fatalf("read snapshot dir: %v", err)
		}
		if len(entries) != 1 {
			t.Errorf("snapshot dir has %d entries, want 1", len(entries))
		}
	})

	t.Run("records a failed run when the snapshot fails", func(t *testing.T) {
		dir := t.TempDir()
		dbPath := filepath.Join(dir, "live.db")
		st, err := store.New("file:" + dbPath + "?_pragma=foreign_keys(1)")
		if err != nil {
			t.Fatalf("store.New: %v", err)
		}
		if err := st.DB().Close(); err != nil {
			t.Fatalf("close live database: %v", err)
		}

		jobDB, err := store.New(":memory:")
		if err != nil {
			t.Fatalf("job store.New: %v", err)
		}
		t.Cleanup(func() { _ = jobDB.DB().Close() })
		jobStore := jobs.NewSQLite(jobDB.DB())

		snapshots.ScheduledJob(st.DB(), filepath.Join(dir, "snapshots"), 0, jobStore)()

		runs, err := jobStore.ListJobRuns(context.Background(), 10, 0)
		if err != nil {
			t.Fatalf("ListJobRuns: %v", err)
		}
		if len(runs) != 1 {
			t.Fatalf("got %d job runs, want 1", len(runs))
		}
		run := runs[0]
		if run.Status != "failed" {
			t.Errorf("Status = %q, want failed", run.Status)
		}
		if run.Outcome != "Snapshot failed" {
			t.Errorf("Outcome = %q, want %q", run.Outcome, "Snapshot failed")
		}
		if run.Log == "" {
			t.Error("Log is empty, want failure detail")
		}
	})
}

func TestCreateErrors(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "live.db")
	st, err := store.New("file:" + dbPath + "?_pragma=foreign_keys(1)")
	if err != nil {
		t.Fatalf("store.New: %v", err)
	}
	t.Cleanup(func() { _ = st.DB().Close() })

	t.Run("snapshot dir is a file", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "snapshots")
		if err := os.WriteFile(path, []byte("x"), 0o600); err != nil {
			t.Fatalf("write file: %v", err)
		}
		if _, err := snapshots.Create(st.DB(), path); err == nil {
			t.Fatal("Create succeeded with a file as snapshot dir")
		}
	})

	t.Run("database is closed", func(t *testing.T) {
		closed, err := store.New("file:" + filepath.Join(t.TempDir(), "closed.db") + "?_pragma=foreign_keys(1)")
		if err != nil {
			t.Fatalf("store.New: %v", err)
		}
		if err := closed.DB().Close(); err != nil {
			t.Fatalf("close database: %v", err)
		}
		if _, err := snapshots.Create(closed.DB(), filepath.Join(t.TempDir(), "snapshots")); err == nil {
			t.Fatal("Create succeeded on a closed database")
		}
	})
}

func TestListSkipsNonSnapshots(t *testing.T) {
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "20260101-000000.db"), 0o755); err != nil {
		t.Fatalf("create directory: %v", err)
	}
	for _, name := range []string{"notes.txt", "bad-name.db", "20260102-000000.db"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("x"), 0o600); err != nil {
			t.Fatalf("write %s: %v", name, err)
		}
	}

	snaps, err := snapshots.List(dir)
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(snaps) != 2 {
		t.Fatalf("got %d snapshots, want 2 (%+v)", len(snaps), snaps)
	}
	// IDs sort lexicographically: "bad-name" precedes the timestamp.
	if snaps[0].ID != "bad-name" {
		t.Errorf("first snapshot = %q, want bad-name", snaps[0].ID)
	}
	if !snaps[0].CreatedAt.IsZero() {
		t.Errorf("malformed id CreatedAt = %s, want zero", snaps[0].CreatedAt)
	}
	if snaps[1].ID != "20260102-000000" {
		t.Errorf("second snapshot = %q, want 20260102-000000", snaps[1].ID)
	}
}

func TestPruneEdgeCases(t *testing.T) {
	t.Run("missing directory is not an error", func(t *testing.T) {
		if err := snapshots.Prune(filepath.Join(t.TempDir(), "missing"), 1); err != nil {
			t.Fatalf("Prune: %v", err)
		}
	})

	t.Run("keep of zero disables pruning", func(t *testing.T) {
		dir := t.TempDir()
		for _, name := range []string{"20260101-000000.db", "20260102-000000.db"} {
			if err := os.WriteFile(filepath.Join(dir, name), []byte("x"), 0o600); err != nil {
				t.Fatalf("write %s: %v", name, err)
			}
		}
		if err := snapshots.Prune(dir, 0); err != nil {
			t.Fatalf("Prune: %v", err)
		}
		if entries, _ := os.ReadDir(dir); len(entries) != 2 {
			t.Errorf("got %d entries after keep=0, want 2", len(entries))
		}
	})

	t.Run("keeping more than available is a no-op", func(t *testing.T) {
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, "20260101-000000.db"), []byte("x"), 0o600); err != nil {
			t.Fatalf("write snapshot: %v", err)
		}
		if err := snapshots.Prune(dir, 5); err != nil {
			t.Fatalf("Prune: %v", err)
		}
		if entries, _ := os.ReadDir(dir); len(entries) != 1 {
			t.Errorf("got %d entries, want 1", len(entries))
		}
	})
}

func TestRestoreOnStartupMissingSnapshot(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "test.db")
	if err := os.WriteFile(filepath.Join(dir, "restore-marker"), []byte("missing.db"), 0o600); err != nil {
		t.Fatalf("write marker: %v", err)
	}

	if err := snapshots.RestoreOnStartup(dbPath, filepath.Join(dir, "snapshots")); err == nil {
		t.Fatal("RestoreOnStartup succeeded with a missing snapshot")
	}
}

func TestRestoreOnStartupMarkerReadError(t *testing.T) {
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "restore-marker"), 0o755); err != nil {
		t.Fatalf("create marker directory: %v", err)
	}

	err := snapshots.RestoreOnStartup(filepath.Join(dir, "test.db"), filepath.Join(dir, "snapshots"))
	if err == nil {
		t.Fatal("RestoreOnStartup succeeded with an unreadable marker")
	}
	if !strings.Contains(err.Error(), "read restore marker") {
		t.Errorf("error = %v, want read restore marker", err)
	}
}

func TestRestoreOnStartupWithoutLiveDatabase(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "test.db")
	snapshotDir := filepath.Join(dir, "snapshots")
	if err := os.MkdirAll(snapshotDir, 0o755); err != nil {
		t.Fatalf("create snapshot dir: %v", err)
	}

	snapshotName := "20260101-000000.db"
	snapshotData := []byte("snapshot-data")
	if err := os.WriteFile(filepath.Join(snapshotDir, snapshotName), snapshotData, 0o600); err != nil {
		t.Fatalf("write snapshot: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "restore-marker"), []byte(snapshotName), 0o600); err != nil {
		t.Fatalf("write marker: %v", err)
	}

	if err := snapshots.RestoreOnStartup(dbPath, snapshotDir); err != nil {
		t.Fatalf("RestoreOnStartup: %v", err)
	}

	data, err := os.ReadFile(dbPath)
	if err != nil {
		t.Fatalf("read restored database: %v", err)
	}
	if string(data) != string(snapshotData) {
		t.Errorf("restored data = %q, want %q", data, snapshotData)
	}
	if _, err := os.Stat(filepath.Join(dir, "restore-marker")); !os.IsNotExist(err) {
		t.Error("restore marker was not removed")
	}
}

func TestWriteRestoreMarkerMissingSnapshot(t *testing.T) {
	dir := t.TempDir()
	if err := snapshots.WriteRestoreMarker(filepath.Join(dir, "test.db"), filepath.Join(dir, "snapshots"), "missing"); err == nil {
		t.Fatal("WriteRestoreMarker succeeded for a missing snapshot")
	}
}

func TestRestoreOnStartupSnapshotIsDirectory(t *testing.T) {
	dir := t.TempDir()
	snapshotDir := filepath.Join(dir, "snapshots")
	badSnapshot := filepath.Join(snapshotDir, "broken.db")
	if err := os.MkdirAll(badSnapshot, 0o755); err != nil {
		t.Fatalf("create snapshot directory: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "restore-marker"), []byte("broken.db"), 0o600); err != nil {
		t.Fatalf("write marker: %v", err)
	}

	err := snapshots.RestoreOnStartup(filepath.Join(dir, "test.db"), snapshotDir)
	if err == nil {
		t.Fatal("RestoreOnStartup succeeded with a directory as snapshot")
	}
	if !strings.Contains(err.Error(), "copy snapshot") {
		t.Errorf("error = %v, want copy snapshot", err)
	}
}

func TestRestoreOnStartupBackupFailure(t *testing.T) {
	dir := t.TempDir()
	snapshotDir := filepath.Join(dir, "snapshots")
	if err := os.MkdirAll(snapshotDir, 0o755); err != nil {
		t.Fatalf("create snapshot dir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(snapshotDir, "20260101-000000.db"), []byte("data"), 0o600); err != nil {
		t.Fatalf("write snapshot: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "restore-marker"), []byte("20260101-000000.db"), 0o600); err != nil {
		t.Fatalf("write marker: %v", err)
	}

	// A directory at the database path makes the pre-restore backup fail.
	dbPath := filepath.Join(dir, "test.db")
	if err := os.Mkdir(dbPath, 0o755); err != nil {
		t.Fatalf("create database directory: %v", err)
	}

	err := snapshots.RestoreOnStartup(dbPath, snapshotDir)
	if err == nil {
		t.Fatal("RestoreOnStartup succeeded when the backup step failed")
	}
	if !strings.Contains(err.Error(), "pre-restore backup") {
		t.Errorf("error = %v, want pre-restore backup", err)
	}
}
