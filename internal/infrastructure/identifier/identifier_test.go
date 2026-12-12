package identifier_test

import (
	"strconv"
	"testing"

	"github.com/saintedlama/degubase/internal/infrastructure/identifier"
)

func TestMake(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want string
	}{
		{"simple", "Hello World", "hello-world"},
		{"collapses separators", "Hello   --   World!", "hello-world"},
		{"trims leading and trailing hyphens", "  --Hello World--  ", "hello-world"},
		{"keeps digits", "Table 42", "table-42"},
		{"empty becomes untitled", "", "untitled"},
		{"only separators becomes untitled", " --!!-- ", "untitled"},
		{"strips non-ascii", "Café", "caf"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := identifier.Make(tt.in); got != tt.want {
				t.Errorf("Make(%q) = %q, want %q", tt.in, got, tt.want)
			}
		})
	}
}

func TestUnique(t *testing.T) {
	t.Run("free base is returned unchanged", func(t *testing.T) {
		got := identifier.Unique("tasks", func(string) bool { return false })
		if got != "tasks" {
			t.Errorf("Unique = %q, want %q", got, "tasks")
		}
	})

	t.Run("suffixes increment until free", func(t *testing.T) {
		taken := map[string]bool{"tasks": true, "tasks-2": true}
		got := identifier.Unique("tasks", func(s string) bool { return taken[s] })
		if got != "tasks-3" {
			t.Errorf("Unique = %q, want %q", got, "tasks-3")
		}
	})
}

func TestGenerateCode(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want string
	}{
		{"uses first four alphanumerics", "Product Ops", "PROD"},
		{"skips punctuation", "a-b-1-2", "AB12"},
		{"uppercases", "tasks", "TASK"},
		{"pads short names", "Ab", "ABXX"},
		{"pads empty names", "", "XXXX"},
		{"digits count", "42", "42XX"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := identifier.GenerateCode(tt.in); got != tt.want {
				t.Errorf("GenerateCode(%q) = %q, want %q", tt.in, got, tt.want)
			}
		})
	}
}

func TestUniqueCode(t *testing.T) {
	t.Run("free base is returned unchanged", func(t *testing.T) {
		got := identifier.UniqueCode("PROD", func(string) bool { return false })
		if got != "PROD" {
			t.Errorf("UniqueCode = %q, want %q", got, "PROD")
		}
	})

	t.Run("numeric suffix replaces trailing characters", func(t *testing.T) {
		taken := map[string]bool{"PROD": true, "PRO2": true}
		got := identifier.UniqueCode("PROD", func(s string) bool { return taken[s] })
		if got != "PRO3" {
			t.Errorf("UniqueCode = %q, want %q", got, "PRO3")
		}
	})

	t.Run("suffix grows past the code length", func(t *testing.T) {
		taken := map[string]bool{"PROD": true}
		// Mark every candidate with two or three character digits as taken so
		// the next code has to drop characters from the base to stay 4 chars.
		for i := 2; i < 100; i++ {
			suffix := strconv.Itoa(i)
			taken["PROD"[:4-len(suffix)]+suffix] = true
		}

		got := identifier.UniqueCode("PROD", func(s string) bool { return taken[s] })
		if got != "P100" {
			t.Errorf("UniqueCode = %q, want %q", got, "P100")
		}
	})
}
