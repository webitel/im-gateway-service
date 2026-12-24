package http

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/webitel/im-gateway-service/internal/service"
	"github.com/webitel/im-gateway-service/internal/service/dto"
)

type downloadMedia struct {
	service.Media

	meta *dto.FileMetadata
}

func (d downloadMedia) Download(context.Context, *dto.MediaDownloadRequest) (*dto.FileDownloadResult, error) {
	return &dto.FileDownloadResult{Metadata: d.meta, Body: io.NopCloser(strings.NewReader("body"))}, nil
}

func TestMediaHeaders(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name            string
		path            string
		mimeType        string
		fileName        string
		wantType        string
		wantDisposition string
	}{
		{
			name:            "download escapes quotes in the name",
			path:            "/media/1/download",
			mimeType:        "application/pdf",
			fileName:        `a"; filename="evil.html`,
			wantType:        "application/pdf",
			wantDisposition: `attachment; filename="a\"; filename=\"evil.html"`,
		},
		{
			name:            "download encodes a non-ASCII name",
			path:            "/media/1/download",
			mimeType:        "image/png",
			fileName:        "фото.png",
			wantType:        "image/png",
			wantDisposition: "attachment; filename*=utf-8''%D1%84%D0%BE%D1%82%D0%BE.png",
		},
		{
			name:            "stream html is a download",
			path:            "/media/1/stream",
			mimeType:        "text/html",
			fileName:        "page.html",
			wantType:        "text/html",
			wantDisposition: `attachment; filename=page.html`,
		},
		{
			name:            "stream svg is a download",
			path:            "/media/1/stream",
			mimeType:        "image/svg+xml",
			fileName:        "logo.svg",
			wantType:        "image/svg+xml",
			wantDisposition: `attachment; filename=logo.svg`,
		},
		{
			name:            "stream xhtml with parameters is a download",
			path:            "/media/1/stream",
			mimeType:        "application/xhtml+xml; charset=utf-8",
			fileName:        "page.xhtml",
			wantType:        "application/xhtml+xml; charset=utf-8",
			wantDisposition: `attachment; filename=page.xhtml`,
		},
		{
			name:     "stream video plays inline",
			path:     "/media/1/stream",
			mimeType: "video/mp4",
			fileName: "clip.mp4",
			wantType: "video/mp4",
		},
		{
			name:     "stream jpeg shows inline",
			path:     "/media/1/stream",
			mimeType: "image/jpeg",
			fileName: "photo.jpg",
			wantType: "image/jpeg",
		},
		{
			name:            "stream without a type is a binary download",
			path:            "/media/1/stream",
			fileName:        "blob",
			wantType:        "application/octet-stream",
			wantDisposition: `attachment; filename=blob`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			mux := http.NewServeMux()
			pass := func(h http.Handler) http.Handler { return h }
			NewHandler(slog.New(slog.DiscardHandler), downloadMedia{meta: &dto.FileMetadata{
				Name:     tt.fileName,
				MimeType: tt.mimeType,
				Size:     4,
			}}, pass, pass, mux)

			rec := httptest.NewRecorder()
			mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, tt.path, nil))

			if rec.Code != http.StatusOK {
				t.Fatalf("status = %d, want 200", rec.Code)
			}

			if got := rec.Header().Get("Content-Type"); got != tt.wantType {
				t.Errorf("Content-Type = %q, want %q", got, tt.wantType)
			}

			if got := rec.Header().Get("X-Content-Type-Options"); got != "nosniff" {
				t.Errorf("X-Content-Type-Options = %q, want nosniff", got)
			}

			if got := rec.Header().Get("Content-Disposition"); got != tt.wantDisposition {
				t.Errorf("Content-Disposition = %q, want %q", got, tt.wantDisposition)
			}
		})
	}
}
