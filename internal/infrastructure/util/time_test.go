package util_test

import (
	"testing"
	"time"

	"github.com/saintedlama/degubase/internal/infrastructure/util"
)

func TestParseTime(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want time.Time
	}{
		{
			name: "rfc3339 utc",
			in:   "2026-05-06T07:08:09Z",
			want: time.Date(2026, 5, 6, 7, 8, 9, 0, time.UTC),
		},
		{
			name: "rfc3339 with offset",
			in:   "2026-05-06T07:08:09+02:00",
			want: time.Date(2026, 5, 6, 5, 8, 9, 0, time.UTC),
		},
		{
			name: "loose layout fallback",
			in:   "2026-05-06 07:08:09",
			want: time.Date(2026, 5, 6, 7, 8, 9, 0, time.UTC),
		},
		{
			name: "invalid input returns zero time",
			in:   "not-a-timestamp",
			want: time.Time{},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := util.ParseTime(tt.in); !got.Equal(tt.want) {
				t.Errorf("ParseTime(%q) = %s, want %s", tt.in, got, tt.want)
			}
		})
	}
}
