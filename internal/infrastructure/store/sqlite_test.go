package store

import (
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

func openTestStore(t *testing.T) *Store {
	t.Helper()
	s, err := New(":memory:")
	if err != nil {
		t.Fatalf("New(:memory:): %v", err)
	}
	t.Cleanup(func() { _ = s.DB().Close() })
	return s
}

func migrationNames(t *testing.T) []string {
	t.Helper()
	entries, err := fs.ReadDir(migrationsFS, "migrations")
	if err != nil {
		t.Fatalf("read migrations dir: %v", err)
	}
	var names []string
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), ".up.sql") {
			names = append(names, e.Name())
		}
	}
	sort.Strings(names)
	return names
}

func TestNewCreatesSchema(t *testing.T) {
	s := openTestStore(t)

	tables := []string{
		"workspaces", "tables", "columns", "rows", "views", "row_history",
		"users", "workspace_tokens", "scripts", "script_tables", "script_env_vars",
		"script_executions", "skills", "row_links", "job_runs", "schema_migrations",
	}
	for _, name := range tables {
		var count int
		err := s.DB().QueryRow(
			`SELECT COUNT(*) FROM sqlite_master WHERE type = 'table' AND name = ?`, name,
		).Scan(&count)
		if err != nil {
			t.Fatalf("query sqlite_master for %q: %v", name, err)
		}
		if count != 1 {
			t.Errorf("table %q was not created", name)
		}
	}
}

func TestNewRecordsEveryMigration(t *testing.T) {
	s := openTestStore(t)

	rows, err := s.DB().Query(`SELECT version FROM schema_migrations ORDER BY version`)
	if err != nil {
		t.Fatalf("query schema_migrations: %v", err)
	}
	defer rows.Close()

	var applied []string
	for rows.Next() {
		var version string
		if err := rows.Scan(&version); err != nil {
			t.Fatalf("scan version: %v", err)
		}
		applied = append(applied, version)
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("iterate schema_migrations: %v", err)
	}

	want := migrationNames(t)
	if len(applied) != len(want) {
		t.Fatalf("applied migrations = %d, want %d (%v)", len(applied), len(want), want)
	}
	for i := range want {
		if applied[i] != want[i] {
			t.Errorf("migration %d = %q, want %q", i, applied[i], want[i])
		}
	}
}

func TestMigrationsAddMCPColumn(t *testing.T) {
	s := openTestStore(t)

	if _, err := s.DB().Exec(`INSERT INTO workspaces (code, name) VALUES ('WS', 'Workspace')`); err != nil {
		t.Fatalf("insert workspace: %v", err)
	}

	var mcpEnabled int
	if err := s.DB().QueryRow(`SELECT mcp_enabled FROM workspaces WHERE code = 'WS'`).Scan(&mcpEnabled); err != nil {
		t.Fatalf("select mcp_enabled: %v", err)
	}
	if mcpEnabled != 1 {
		t.Errorf("mcp_enabled = %d, want 1", mcpEnabled)
	}
}

func TestNewEnablesForeignKeys(t *testing.T) {
	s := openTestStore(t)

	var enabled int
	if err := s.DB().QueryRow(`PRAGMA foreign_keys`).Scan(&enabled); err != nil {
		t.Fatalf("query pragma foreign_keys: %v", err)
	}
	if enabled != 1 {
		t.Errorf("foreign_keys = %d, want 1", enabled)
	}
}

func TestMigrationsAreIdempotent(t *testing.T) {
	path := filepath.ToSlash(filepath.Join(t.TempDir(), "degubase.db"))
	dsn := "file:" + path

	first, err := New(dsn)
	if err != nil {
		t.Fatalf("first New: %v", err)
	}
	var appliedAt string
	if err := first.DB().QueryRow(
		`SELECT applied_at FROM schema_migrations WHERE version = '001_initial.up.sql'`,
	).Scan(&appliedAt); err != nil {
		t.Fatalf("select applied_at: %v", err)
	}
	if err := first.DB().Close(); err != nil {
		t.Fatalf("close first store: %v", err)
	}

	second, err := New(dsn)
	if err != nil {
		t.Fatalf("second New: %v", err)
	}
	t.Cleanup(func() { _ = second.DB().Close() })

	var count int
	if err := second.DB().QueryRow(`SELECT COUNT(*) FROM schema_migrations`).Scan(&count); err != nil {
		t.Fatalf("count migrations: %v", err)
	}
	if want := len(migrationNames(t)); count != want {
		t.Errorf("schema_migrations rows = %d, want %d", count, want)
	}

	var appliedAtAgain string
	if err := second.DB().QueryRow(
		`SELECT applied_at FROM schema_migrations WHERE version = '001_initial.up.sql'`,
	).Scan(&appliedAtAgain); err != nil {
		t.Fatalf("select applied_at again: %v", err)
	}
	if appliedAtAgain != appliedAt {
		t.Errorf("migration was re-applied: applied_at changed from %q to %q", appliedAt, appliedAtAgain)
	}
}

func TestNewFailsForCorruptDatabase(t *testing.T) {
	path := filepath.Join(t.TempDir(), "corrupt.db")
	if err := os.WriteFile(path, []byte("this is not a sqlite database"), 0o600); err != nil {
		t.Fatalf("write corrupt database: %v", err)
	}

	if _, err := New("file:" + filepath.ToSlash(path)); err == nil {
		t.Fatal("New() succeeded for a corrupt database, want error")
	}
}

func TestNewFailsForMissingDirectory(t *testing.T) {
	path := filepath.Join(t.TempDir(), "missing", "nested", "degubase.db")

	if _, err := New("file:" + filepath.ToSlash(path)); err == nil {
		t.Fatal("New() succeeded for a path in a missing directory, want error")
	}
}
