package http

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/webitel/im-gateway-service/internal/service"
)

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
			(&Handler{}).writeError(rec, tc.err)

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
