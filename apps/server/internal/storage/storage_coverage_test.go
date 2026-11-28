package storage

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/png"
	"path/filepath"
	"testing"
)

func makeValidPNG(t *testing.T) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 2, 2))
	img.Set(0, 0, color.RGBA{255, 0, 0, 255})
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("png encode failed: %v", err)
	}
	return buf.Bytes()
}

func TestLocalStorage_FullCoverage(t *testing.T) {
	dir := t.TempDir()
	svc := NewStorageService(Config{
		LocalFallbackDir: dir,
		PublicURL:        "/api/v1/storage/avatars",
	})

	if svc.IsS3Enabled() {
		t.Fatal("expected S3 disabled")
	}

	ctx := context.Background()
	pngData := makeValidPNG(t)

	// Upload valid PNG
	url, err := svc.UploadAvatar(ctx, "user123", pngData, "image/png")
	if err != nil || url == "" {
		t.Fatalf("UploadAvatar failed: url=%q err=%v", url, err)
	}

	// GetAvatar success
	fname := filepath.Base(url)
	gotBytes, ctype, err := svc.GetAvatar(ctx, fname)
	if err != nil || len(gotBytes) != len(pngData) || ctype == "" {
		t.Fatalf("GetAvatar failed: len=%d ctype=%q err=%v", len(gotBytes), ctype, err)
	}

	// GetAvatar missing & path traversal
	if _, _, err := svc.GetAvatar(ctx, "does_not_exist.png"); err == nil {
		t.Fatal("expected error for missing file")
	}
	if _, _, err := svc.GetAvatar(ctx, "../secret.png"); err == nil {
		t.Fatal("expected error for traversal")
	}

	// DeleteAvatar
	if err := svc.DeleteAvatar(ctx, url); err != nil {
		t.Fatalf("DeleteAvatar failed: %v", err)
	}
	if _, _, err := svc.GetAvatar(ctx, fname); err == nil {
		t.Fatal("expected deleted avatar to be gone")
	}

	// Oversized file
	big := make([]byte, MaxAvatarSizeBytes+1)
	if _, err := svc.UploadAvatar(ctx, "user123", big, "image/png"); err != ErrFileTooLarge {
		t.Fatalf("expected ErrFileTooLarge, got %v", err)
	}

	// Invalid magic bytes
	if _, err := svc.UploadAvatar(ctx, "user123", []byte("not an image at all"), "text/plain"); err != ErrInvalidFileType {
		t.Fatalf("expected ErrInvalidFileType, got %v", err)
	}
}
