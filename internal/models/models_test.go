package models_test

import (
	"reflect"
	"testing"

	"github.com/saintedlama/degubase/internal/models"
)

func TestColumnTypeValid(t *testing.T) {
	valid := []models.ColumnType{
		models.ColumnTypeText,
		models.ColumnTypeLongText,
		models.ColumnTypeMarkdown,
		models.ColumnTypeEmail,
		models.ColumnTypeURL,
		models.ColumnTypeNumber,
		models.ColumnTypeCurrency,
		models.ColumnTypePercent,
		models.ColumnTypeRating,
		models.ColumnTypeDate,
		models.ColumnTypeDatetime,
		models.ColumnTypeCheckbox,
		models.ColumnTypeSingleSelect,
		models.ColumnTypeMultiSelect,
		models.ColumnTypeFile,
		models.ColumnTypeImage,
		models.ColumnTypeSymbol,
		models.ColumnTypeEmoji,
		models.ColumnTypeCreatedAt,
		models.ColumnTypeUpdatedAt,
		models.ColumnTypeChecklist,
		models.ColumnTypeRowLink,
		models.ColumnTypeMermaid,
	}

	for _, ct := range valid {
		if !ct.Valid() {
			t.Errorf("ColumnType(%q).Valid() = false, want true", ct)
		}
	}

	invalid := []models.ColumnType{"", "bogus", "Text", "long_text"}
	for _, ct := range invalid {
		if ct.Valid() {
			t.Errorf("ColumnType(%q).Valid() = true, want false", ct)
		}
	}
}

func TestScriptEventTypeValid(t *testing.T) {
	for _, et := range []models.ScriptEventType{
		models.ScriptEventRecordCreated,
		models.ScriptEventRecordUpdated,
		models.ScriptEventRecordDeleted,
	} {
		if !et.Valid() {
			t.Errorf("ScriptEventType(%q).Valid() = false, want true", et)
		}
	}

	for _, et := range []models.ScriptEventType{"", "record", "record.created.v2"} {
		if et.Valid() {
			t.Errorf("ScriptEventType(%q).Valid() = true, want false", et)
		}
	}
}

func TestAppendVirtualColumns(t *testing.T) {
	t.Run("adds both virtual columns when absent", func(t *testing.T) {
		cols := models.AppendVirtualColumns(7, nil)
		if len(cols) != 2 {
			t.Fatalf("got %d columns, want 2", len(cols))
		}

		created := cols[0]
		if created.ID != -1 || created.Code != "created_at" || created.TableID != 7 {
			t.Errorf("created_at column = %+v", created)
		}
		if created.Type != models.ColumnTypeCreatedAt || created.Name != "Created At" || created.Position != 9998 {
			t.Errorf("created_at column = %+v", created)
		}

		updated := cols[1]
		if updated.ID != -2 || updated.Code != "updated_at" || updated.TableID != 7 {
			t.Errorf("updated_at column = %+v", updated)
		}
		if updated.Type != models.ColumnTypeUpdatedAt || updated.Name != "Updated At" || updated.Position != 9999 {
			t.Errorf("updated_at column = %+v", updated)
		}
	})

	t.Run("keeps an existing created_at column", func(t *testing.T) {
		existing := models.Column{ID: 5, Code: "logged_at", Type: models.ColumnTypeCreatedAt}
		cols := models.AppendVirtualColumns(1, []models.Column{existing})

		if len(cols) != 2 {
			t.Fatalf("got %d columns, want 2", len(cols))
		}
		if !reflect.DeepEqual(cols[0], existing) {
			t.Errorf("existing column was modified: %+v, want %+v", cols[0], existing)
		}
		if cols[1].Type != models.ColumnTypeUpdatedAt {
			t.Errorf("second column type = %q, want %q", cols[1].Type, models.ColumnTypeUpdatedAt)
		}
	})

	t.Run("adds nothing when both columns exist", func(t *testing.T) {
		cols := []models.Column{
			{ID: 1, Code: "created", Type: models.ColumnTypeCreatedAt},
			{ID: 2, Code: "updated", Type: models.ColumnTypeUpdatedAt},
		}
		got := models.AppendVirtualColumns(1, cols)

		if len(got) != 2 {
			t.Fatalf("got %d columns, want 2", len(got))
		}
		if !reflect.DeepEqual(got, cols) {
			t.Errorf("columns changed: %+v, want %+v", got, cols)
		}
	})
}

func TestNewPagedResult(t *testing.T) {
	tests := []struct {
		name      string
		total     int64
		page      int
		pageSize  int
		wantPages int
	}{
		{"empty result still has one page", 0, 1, 200, 1},
		{"exactly one page", 200, 1, 200, 1},
		{"partial second page", 201, 1, 200, 2},
		{"many pages", 950, 1, 100, 10},
		{"page size of one", 5, 1, 1, 5},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			data := []string{"a", "b"}
			got := models.NewPagedResult(data, tt.total, tt.page, tt.pageSize)

			if len(got.Data) != len(data) {
				t.Errorf("Data length = %d, want %d", len(got.Data), len(data))
			}
			if got.Total != tt.total {
				t.Errorf("Total = %d, want %d", got.Total, tt.total)
			}
			if got.Page != tt.page {
				t.Errorf("Page = %d, want %d", got.Page, tt.page)
			}
			if got.PageSize != tt.pageSize {
				t.Errorf("PageSize = %d, want %d", got.PageSize, tt.pageSize)
			}
			if got.TotalPages != tt.wantPages {
				t.Errorf("TotalPages = %d, want %d", got.TotalPages, tt.wantPages)
			}
		})
	}
}
