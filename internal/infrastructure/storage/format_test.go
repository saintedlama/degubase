package storage

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"testing/iotest"
)

func TestExtByMime(t *testing.T) {
	tests := []struct {
		mime string
		want string
	}{
		{"image/jpeg", ".jpg"},
		{"image/png", ".png"},
		{"image/gif", ".gif"},
		{"image/webp", ".webp"},
		{"application/pdf", ".pdf"},
		{"application/zip", ".bin"},
	}

	for _, tt := range tests {
		if got := extByMime(tt.mime); got != tt.want {
			t.Errorf("extByMime(%q) = %q, want %q", tt.mime, got, tt.want)
		}
	}
}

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
		{".json", "application/json"},
		{".csv", "text/csv"},
		{".PNG", "image/png"},
		{".bin", "application/octet-stream"},
	}

	for _, tt := range tests {
		if got := mimeByExt(tt.ext); got != tt.want {
			t.Errorf("mimeByExt(%q) = %q, want %q", tt.ext, got, tt.want)
		}
	}
}

func TestThumbFormatFor(t *testing.T) {
	tests := []struct {
		name     string
		mime     string
		wantExt  string
		wantMime string
	}{
		{"png keeps png", "image/png", ".png", "image/png"},
		{"gif keeps gif", "image/gif", ".gif", "image/gif"},
		{"jpeg keeps jpeg", "image/jpeg", ".jpg", "image/jpeg"},
		{"webp falls back to jpeg", "image/webp", ".jpg", "image/jpeg"},
		{"unknown falls back to jpeg", "application/zip", ".jpg", "image/jpeg"},
	}

	img := image.NewRGBA(image.Rect(0, 0, 4, 4))
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			format := thumbFormatFor(tt.mime)
			if format.ext != tt.wantExt {
				t.Errorf("ext = %q, want %q", format.ext, tt.wantExt)
			}
			if format.mimeType != tt.wantMime {
				t.Errorf("mimeType = %q, want %q", format.mimeType, tt.wantMime)
			}

			var buf bytes.Buffer
			if err := format.encode(&buf, img); err != nil {
				t.Fatalf("encode: %v", err)
			}
			if buf.Len() == 0 {
				t.Error("encoded thumbnail is empty")
			}
		})
	}
}

func TestNewLocalFailsWhenRootIsFile(t *testing.T) {
	root := filepath.Join(t.TempDir(), "root")
	if err := os.WriteFile(root, []byte("not a directory"), 0o600); err != nil {
		t.Fatalf("write root file: %v", err)
	}

	if _, err := NewLocal(root); err == nil {
		t.Fatal("NewLocal succeeded with a file as root, want error")
	}
}

func TestNewLocalFailsWhenThumbnailsPathIsFile(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "thumbnails"), []byte("not a directory"), 0o600); err != nil {
		t.Fatalf("write thumbnails file: %v", err)
	}

	if _, err := NewLocal(root); err == nil {
		t.Fatal("NewLocal succeeded with a file as thumbnails path, want error")
	}
}

func TestStorePropagatesReaderError(t *testing.T) {
	s, err := NewLocal(t.TempDir())
	if err != nil {
		t.Fatalf("NewLocal: %v", err)
	}

	_, err = s.Store(context.Background(), "broken.txt", "text/plain", iotest.ErrReader(errors.New("reader failed")))
	if err == nil {
		t.Fatal("Store succeeded with a failing reader, want error")
	}

	entries, err := os.ReadDir(s.root)
	if err != nil {
		t.Fatalf("read root: %v", err)
	}
	for _, e := range entries {
		if !e.IsDir() {
			t.Errorf("partial file %q left behind after failed Store", e.Name())
		}
	}
}

func TestThumbnailMissingFile(t *testing.T) {
	s, err := NewLocal(t.TempDir())
	if err != nil {
		t.Fatalf("NewLocal: %v", err)
	}

	if _, _, err := s.Thumbnail(context.Background(), "does-not-exist", 64); err == nil {
		t.Fatal("Thumbnail succeeded for a missing file, want error")
	}
}

func TestThumbnailInvalidImage(t *testing.T) {
	s, err := NewLocal(t.TempDir())
	if err != nil {
		t.Fatalf("NewLocal: %v", err)
	}

	info, err := s.Store(context.Background(), "broken.jpg", "image/jpeg", bytes.NewReader([]byte("not an image")))
	if err != nil {
		t.Fatalf("Store: %v", err)
	}

	if _, _, err := s.Thumbnail(context.Background(), info.ID, 64); err == nil {
		t.Fatal("Thumbnail succeeded for invalid image data, want error")
	}
}

func TestThumbnailPNG(t *testing.T) {
	s, err := NewLocal(t.TempDir())
	if err != nil {
		t.Fatalf("NewLocal: %v", err)
	}

	img := image.NewRGBA(image.Rect(0, 0, 20, 10))
	for y := 0; y < 10; y++ {
		for x := 0; x < 20; x++ {
			img.Set(x, y, color.RGBA{G: 255, A: 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("encode png: %v", err)
	}

	info, err := s.Store(context.Background(), "image.png", "image/png", &buf)
	if err != nil {
		t.Fatalf("Store: %v", err)
	}

	r, mimeType, err := s.Thumbnail(context.Background(), info.ID, 8)
	if err != nil {
		t.Fatalf("Thumbnail: %v", err)
	}
	defer r.Close()

	if mimeType != "image/png" {
		t.Errorf("mimeType = %q, want %q", mimeType, "image/png")
	}
	if _, err := os.Stat(filepath.Join(s.root, "thumbnails", info.ID+".png")); err != nil {
		t.Errorf("png thumbnail file: %v", err)
	}
}

func TestThumbnailCreateError(t *testing.T) {
	s, err := NewLocal(t.TempDir())
	if err != nil {
		t.Fatalf("NewLocal: %v", err)
	}
	if err := os.RemoveAll(filepath.Join(s.root, "thumbnails")); err != nil {
		t.Fatalf("remove thumbnails dir: %v", err)
	}

	img := image.NewRGBA(image.Rect(0, 0, 4, 4))
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("encode png: %v", err)
	}
	info, err := s.Store(context.Background(), "image.png", "image/png", &buf)
	if err != nil {
		t.Fatalf("Store: %v", err)
	}

	if _, _, err := s.Thumbnail(context.Background(), info.ID, 2); err == nil {
		t.Fatal("Thumbnail succeeded without a thumbnails directory, want error")
	}
}
