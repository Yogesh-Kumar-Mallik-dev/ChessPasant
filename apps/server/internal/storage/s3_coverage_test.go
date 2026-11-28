package storage

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/gif"
	"image/jpeg"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func makeJPEG(t *testing.T) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 2, 2))
	img.Set(0, 0, color.RGBA{0, 0, 255, 255})
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, nil); err != nil {
		t.Fatalf("jpeg encode failed: %v", err)
	}
	return buf.Bytes()
}

func makeGIF(t *testing.T) []byte {
	t.Helper()
	img := image.NewPaletted(image.Rect(0, 0, 2, 2), color.Palette{color.Black, color.White})
	var buf bytes.Buffer
	if err := gif.Encode(&buf, img, nil); err != nil {
		t.Fatalf("gif encode failed: %v", err)
	}
	return buf.Bytes()
}

func TestS3StorageWithMockServer_AndAllImageFormats(t *testing.T) {
	stored := map[string][]byte{}
	s3Srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodHead:
			w.WriteHeader(http.StatusOK)
		case http.MethodPut:
			var buf bytes.Buffer
			_, _ = buf.ReadFrom(r.Body)
			stored[r.URL.Path] = buf.Bytes()
			w.Header().Set("ETag", `"mock-etag"`)
			w.WriteHeader(http.StatusOK)
		case http.MethodGet:
			if data, ok := stored[r.URL.Path]; ok {
				w.Header().Set("Content-Type", "image/jpeg")
				w.Header().Set("Last-Modified", "Mon, 27 Nov 2026 15:00:00 GMT")
				w.WriteHeader(http.StatusOK)
				_, _ = w.Write(data)
				return
			}
			w.WriteHeader(http.StatusNotFound)
		case http.MethodDelete:
			delete(stored, r.URL.Path)
			w.WriteHeader(http.StatusNoContent)
		default:
			w.WriteHeader(http.StatusOK)
		}
	}))
	defer s3Srv.Close()

	endpoint := strings.TrimPrefix(s3Srv.URL, "http://")
	svc := NewStorageService(Config{
		Endpoint:         endpoint,
		Bucket:           "avatars",
		AccessKey:        "minioadmin",
		SecretKey:        "miniopassword",
		Region:           "us-east-1",
		UseSSL:           false,
		PublicURL:        "/api/v1/storage/avatars",
		LocalFallbackDir: t.TempDir(),
	})

	if !svc.IsS3Enabled() {
		t.Fatal("expected S3 to be enabled")
	}

	ctx := context.Background()
	jpg := makeJPEG(t)
	url, err := svc.UploadAvatar(ctx, "u1", jpg, "image/jpeg")
	if err != nil || url == "" {
		t.Fatalf("S3 UploadAvatar failed: url=%q err=%v", url, err)
	}

	parts := strings.Split(url, "/")
	fname := parts[len(parts)-1]
	got, ctype, err := svc.GetAvatar(ctx, fname)
	if err != nil || len(got) == 0 || ctype == "" {
		t.Fatalf("S3 GetAvatar failed: len=%d ctype=%q err=%v", len(got), ctype, err)
	}

	if err := svc.DeleteAvatar(ctx, url); err != nil {
		t.Fatalf("S3 DeleteAvatar failed: %v", err)
	}

	// Local GIF & WebP magic bytes
	localSvc := NewStorageService(Config{LocalFallbackDir: t.TempDir()})
	if _, err := localSvc.UploadAvatar(ctx, "u2", makeGIF(t), "image/gif"); err != nil {
		t.Fatalf("GIF UploadAvatar failed: %v", err)
	}
	// Minimal valid WebP RIFF header
	webp := append([]byte("RIFF\x18\x00\x00\x00WEBPVP8 "), make([]byte, 16)...)
	if _, err := localSvc.UploadAvatar(ctx, "u3", webp, "image/webp"); err != nil {
		t.Fatalf("WebP UploadAvatar failed: %v", err)
	}
}
