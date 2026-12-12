package http

import (
	"net/http/httptest"
	"testing"
)

func TestParsePaging(t *testing.T) {
	tests := []struct {
		name   string
		target string
		want   PagingParameters
	}{
		{
			name:   "defaults",
			target: "/api/rows",
			want:   PagingParameters{Page: 1, PageSize: DefaultPageSize},
		},
		{
			name:   "explicit values",
			target: "/api/rows?page=3&pageSize=25",
			want:   PagingParameters{Page: 3, PageSize: 25},
		},
		{
			name:   "non-numeric values fall back to defaults",
			target: "/api/rows?page=abc&pageSize=abc",
			want:   PagingParameters{Page: 1, PageSize: DefaultPageSize},
		},
		{
			name:   "zero and negative values fall back to defaults",
			target: "/api/rows?page=-2&pageSize=0",
			want:   PagingParameters{Page: 1, PageSize: DefaultPageSize},
		},
		{
			name:   "oversized page size is clamped",
			target: "/api/rows?pageSize=1000",
			want:   PagingParameters{Page: 1, PageSize: MaxPageSize},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest("GET", tt.target, nil)
			if got := ParsePaging(req); got != tt.want {
				t.Errorf("ParsePaging(%q) = %+v, want %+v", tt.target, got, tt.want)
			}
		})
	}
}

func TestPagingOffset(t *testing.T) {
	tests := []struct {
		name   string
		paging PagingParameters
		want   int
	}{
		{"first page", PagingParameters{Page: 1, PageSize: 200}, 0},
		{"third page", PagingParameters{Page: 3, PageSize: 25}, 50},
		{"custom size", PagingParameters{Page: 2, PageSize: 10}, 10},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.paging.Offset(); got != tt.want {
				t.Errorf("Offset() = %d, want %d", got, tt.want)
			}
		})
	}
}
