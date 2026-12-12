package skills

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/saintedlama/degubase/internal/models"
)

func testSkillWorkspace() *models.Workspace {
	return &models.Workspace{ID: 1, Code: "WS", Name: "Workspace", Context: "Workspace context"}
}

func testSkillTable() models.Table {
	return models.Table{
		ID: 2, Code: "TASKS", Name: "Tasks", Context: "Task context",
		Columns: []models.Column{
			{ID: 1, Code: "title", Name: "Title", Type: models.ColumnTypeText},
			{ID: 2, Code: "status", Name: "Status", Type: models.ColumnTypeSingleSelect, Options: json.RawMessage(`{"choices":["Open","Done"]}`)},
			{ID: 3, Code: "steps", Name: "Steps", Type: models.ColumnTypeChecklist},
			{ID: 4, Code: "created_at", Name: "Created At", Type: models.ColumnTypeCreatedAt},
			{ID: 5, Code: "updated_at", Name: "Updated At", Type: models.ColumnTypeUpdatedAt},
		},
	}
}

func TestGenerateSkillContentScripting(t *testing.T) {
	md := generateSkillContent(skillGenInput{
		Workspace:   testSkillWorkspace(),
		Tables:      []models.Table{testSkillTable()},
		BaseURL:     "http://example.com",
		SkillName:   "My Skill!",
		Description: "Manage tasks",
		Operations:  []string{"scripting"},
	})

	for _, want := range []string{
		"name: my-skill",
		"description: Manage tasks",
		"# My Skill!",
		"Workspace context",
		"### Tasks",
		"Task context",
		"Options for `Status`: Open, Done",
		"`Steps` is a checklist",
		"## Scripting",
		"### Managing Scripts",
		"### Lua Runtime",
		"## Authentication",
		"## API Reference",
	} {
		if !strings.Contains(md, want) {
			t.Errorf("markdown is missing %q", want)
		}
	}

	for _, unwanted := range []string{"## Annotations", "**Create row**", "**List rows**"} {
		if strings.Contains(md, unwanted) {
			t.Errorf("markdown unexpectedly contains %q", unwanted)
		}
	}
}

func TestGenerateSkillContentReadOnlyWithoutAuth(t *testing.T) {
	md := generateSkillContent(skillGenInput{
		Workspace:   testSkillWorkspace(),
		Tables:      []models.Table{testSkillTable()},
		BaseURL:     "http://example.com",
		SkillName:   "Reader",
		Description: "Read tasks",
		Operations:  []string{"read"},
		NoAuth:      true,
	})

	for _, want := range []string{"**List rows**", "**Filtering & sorting**", "**Get row**"} {
		if !strings.Contains(md, want) {
			t.Errorf("markdown is missing %q", want)
		}
	}
	for _, unwanted := range []string{"## Authentication", "## Annotations", "## Scripting", "**Create row**", "**Delete row**"} {
		if strings.Contains(md, unwanted) {
			t.Errorf("markdown unexpectedly contains %q", unwanted)
		}
	}
}

func TestGenerateSkillContentEmptyOperationsEnableEverything(t *testing.T) {
	md := generateSkillContent(skillGenInput{
		Workspace:   testSkillWorkspace(),
		Tables:      []models.Table{testSkillTable()},
		BaseURL:     "http://example.com",
		SkillName:   "Everything",
		Description: "All operations",
	})

	for _, want := range []string{
		"## Scripting",
		"## Annotations",
		"## Authentication",
		"**List rows**",
		"**Create row**",
		"**Patch row (partial update)**",
		"**Delete row**",
		"**List views**",
		"**List columns**",
	} {
		if !strings.Contains(md, want) {
			t.Errorf("markdown is missing %q", want)
		}
	}
}

func TestGenerateSkillContentWithoutTables(t *testing.T) {
	md := generateSkillContent(skillGenInput{
		Workspace:   testSkillWorkspace(),
		BaseURL:     "http://example.com",
		SkillName:   "Empty",
		Description: "No tables",
		Operations:  []string{"read"},
	})

	if !strings.Contains(md, "## Endpoints") {
		t.Error("markdown is missing endpoints section")
	}
	if !strings.Contains(md, "**Workspace code:** `WS`") {
		t.Error("markdown is missing workspace code")
	}
}

func TestParseSelectOptions(t *testing.T) {
	tests := []struct {
		name string
		raw  json.RawMessage
		want []string
	}{
		{"empty", nil, nil},
		{"string array", json.RawMessage(`["a","b"]`), []string{"a", "b"}},
		{"choices object", json.RawMessage(`{"choices":["x","y"]}`), []string{"x", "y"}},
		{"value label objects", json.RawMessage(`[{"value":"v1"},{"value":"v2","label":"L2"}]`), []string{"v1", "L2"}},
		{"choices empty falls through", json.RawMessage(`{"choices":[]}`), nil},
		{"invalid", json.RawMessage(`not-json`), nil},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := parseSelectOptions(tt.raw); !slices.Equal(got, tt.want) {
				t.Errorf("parseSelectOptions = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestDataColumns(t *testing.T) {
	cols := []models.Column{
		{Code: "created_at", Type: models.ColumnTypeCreatedAt},
		{Code: "updated_at", Type: models.ColumnTypeUpdatedAt},
		{Code: "name", Type: models.ColumnTypeText},
	}

	got := dataColumns(cols)
	if len(got) != 1 || got[0].Code != "name" {
		t.Errorf("dataColumns = %+v, want just name", got)
	}
	if code := firstDataColumnCode(cols); code != "name" {
		t.Errorf("firstDataColumnCode = %q, want name", code)
	}
	if code := firstDataColumnCode(nil); code != "field" {
		t.Errorf("firstDataColumnCode(nil) = %q, want field", code)
	}
}

func TestToKebabCase(t *testing.T) {
	tests := map[string]string{
		"My Skill!":      "my-skill",
		"Tasks 42":       "tasks-42",
		"Über Cool":      "ber-cool",
		"already-kebab":  "already-kebab",
		"UPPER CASE":     "upper-case",
		"punctuation?!?": "punctuation",
	}

	for in, want := range tests {
		if got := toKebabCase(in); got != want {
			t.Errorf("toKebabCase(%q) = %q, want %q", in, got, want)
		}
	}
}
