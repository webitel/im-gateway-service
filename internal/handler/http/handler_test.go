package http

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/webitel/im-gateway-service/internal/service"
)

func newTestHandler(logs io.Writer) *Handler {
	return &Handler{logger: slog.New(slog.NewTextHandler(logs, nil))}
}

func decodeAPIError(t *testing.T, rec *httptest.ResponseRecorder) apiError {
	t.Helper()

	var got apiError
	if err := json.NewDecoder(rec.Body).Decode(&got); err != nil {
		t.Fatalf("decode body %q: %v", rec.Body.String(), err)
	}

	return got
}

func TestWriteError_UploadNotStored(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		err  error
	}{
		{name: "metadata without file id", err: service.ErrUploadNotStored},
		{
			name: "storage write failure status",
			err:  fmt.Errorf("%w: %w", service.ErrUploadNotStored, status.Error(codes.Internal, `{"id":"utils.file.s3.writing.origin"}`)),
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			rec := httptest.NewRecorder()
			newTestHandler(io.Discard).writeError(rec, httptest.NewRequest(http.MethodPut, "/media", nil), tc.err)

			if rec.Code != http.StatusInternalServerError {
				t.Fatalf("status = %d, want 500", rec.Code)
			}

			got := decodeAPIError(t, rec)
			if got.ID != "api.upload_not_stored" || got.Detail != uploadNotStoredDetail {
				t.Errorf("body = %+v, want id api.upload_not_stored and detail %q", got, uploadNotStoredDetail)
			}
		})
	}
}

func TestWriteError_UpstreamDetailsStayOut(t *testing.T) {
	t.Parallel()

	const internals = `{"id":"utils.file.s3.writing.origin","detail":"dial tcp: lookup s3.example.internal: no such host"}`

	tests := []struct {
		name       string
		err        error
		wantCode   int
		wantID     string
		wantDetail string
	}{
		{
			name:       "storage internal status",
			err:        status.Error(codes.Internal, internals),
			wantCode:   http.StatusInternalServerError,
			wantID:     "api.internal",
			wantDetail: "Internal Server Error",
		},
		{
			name:       "storage not found",
			err:        status.Error(codes.NotFound, internals),
			wantCode:   http.StatusNotFound,
			wantID:     "api.not_found",
			wantDetail: "Not Found",
		},
		{
			name:       "plain upstream error",
			err:        errors.New(internals),
			wantCode:   http.StatusInternalServerError,
			wantID:     "api.internal",
			wantDetail: "Internal Server Error",
		},
		{
			name:       "antivirus block keeps a readable reason",
			err:        status.Error(codes.PermissionDenied, `{"id":"file.malware","detail":"`+internals+`"}`),
			wantCode:   http.StatusForbidden,
			wantID:     "api.forbidden",
			wantDetail: malwareDetail,
		},
		{
			name:       "file policy rejection keeps a readable reason",
			err:        status.Error(codes.FailedPrecondition, "policy.file.allow"),
			wantCode:   http.StatusInternalServerError,
			wantID:     "api.internal",
			wantDetail: filePolicyDetail,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			rec := httptest.NewRecorder()
			newTestHandler(io.Discard).writeError(rec, httptest.NewRequest(http.MethodPut, "/media", nil), tc.err)

			if rec.Code != tc.wantCode {
				t.Fatalf("status = %d, want %d", rec.Code, tc.wantCode)
			}

			got := decodeAPIError(t, rec)
			if got.ID != tc.wantID || got.Detail != tc.wantDetail {
				t.Errorf("body = %+v, want id %q detail %q", got, tc.wantID, tc.wantDetail)
			}

			if strings.Contains(got.Detail, "example.internal") || strings.Contains(got.Detail, "rpc error") {
				t.Errorf("detail %q carries upstream internals", got.Detail)
			}
		})
	}
}

func TestWriteError_OwnErrorsKeepTheirText(t *testing.T) {
	t.Parallel()

	rec := httptest.NewRecorder()
	newTestHandler(io.Discard).writeError(rec, httptest.NewRequest(http.MethodPut, "/media", nil), service.ErrSessionNotFound)

	if got := decodeAPIError(t, rec); rec.Code != http.StatusNotFound || got.Detail != service.ErrSessionNotFound.Error() {
		t.Errorf("status = %d body = %+v, want 404 with the session error text", rec.Code, got)
	}
}

func TestWriteError_LogsServerFailures(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		err     error
		wantLog bool
	}{
		{name: "storage failure", err: status.Error(codes.Internal, "write failed"), wantLog: true},
		{name: "not stored", err: service.ErrUploadNotStored, wantLog: true},
		{name: "client error", err: status.Error(codes.NotFound, "missing")},
		{name: "client went away", err: fmt.Errorf("upload: %w", context.Canceled)},
		{name: "canceled status", err: status.Error(codes.Canceled, "canceled")},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			var logs bytes.Buffer

			req := httptest.NewRequest(http.MethodPut, "/media?uploadId=upload-1", nil)
			newTestHandler(&logs).writeError(httptest.NewRecorder(), req, tc.err)

			logged := strings.Contains(logs.String(), "media request failed")
			if logged != tc.wantLog {
				t.Fatalf("logged = %v, want %v (logs %q)", logged, tc.wantLog, logs.String())
			}

			if tc.wantLog && !strings.Contains(logs.String(), "upload_id=upload-1") {
				t.Errorf("logs %q miss the upload id", logs.String())
			}
		})
	}
}
