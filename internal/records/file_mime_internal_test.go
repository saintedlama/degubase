package records

import "testing"

func TestMimeByExt(t *testing.T) {
	tests := []struct {
		ext  string
		want string
	}{
		{".jpg", "image/jpeg"},
		{".jpeg", "image/jpeg"},
		{".png", "image/png"},
		{".gif", "image/gif"},
		{".webp", "image/webp"},
		{".pdf", "application/pdf"},
		{".txt", "text/plain"},
		{".md", "text/markdown"},
		{".csv", "text/csv"},
		{".json", "application/json"},
		{".PNG", "image/png"},
		{".bin", "application/octet-stream"},
	}

	for _, tt := range tests {
		if got := mimeByExt(tt.ext); got != tt.want {
			t.Errorf("mimeByExt(%q) = %q, want %q", tt.ext, got, tt.want)
		}
	}
}
