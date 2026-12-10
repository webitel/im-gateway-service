package http

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strings"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/webitel/im-gateway-service/infra/auth"
	"github.com/webitel/im-gateway-service/internal/service"
)

// Handler registers and serves HTTP endpoints for the IM media API.
type Handler struct {
	logger *slog.Logger
	media  service.Media
}

func NewHandler(
	logger *slog.Logger,
	media service.Media,
	authMW func(http.Handler) http.Handler,
	bodyLimitMW func(http.Handler) http.Handler,
	mux *http.ServeMux,
) *Handler {
	h := &Handler{
		logger: logger,
		media:  media,
	}
	h.registerRoutes(mux, authMW, bodyLimitMW)

	return h
}

func (h *Handler) registerRoutes(mux *http.ServeMux, authMW, bodyLimitMW func(http.Handler) http.Handler) {
	mux.Handle("GET /media/{id}/download", authMW(http.HandlerFunc(h.downloadFile)))
	mux.Handle("GET /media/{id}/stream", authMW(http.HandlerFunc(h.streamFile)))
	mux.Handle("GET /media", authMW(http.HandlerFunc(h.getUploadFileInfo)))
	mux.Handle("PUT /media", authMW(bodyLimitMW(http.HandlerFunc(h.uploadFile))))
	mux.Handle("POST /media", authMW(http.HandlerFunc(h.createUploadSession)))
	mux.Handle("DELETE /media", authMW(http.HandlerFunc(h.terminateUploadSession)))
}

type apiError struct {
	ID     string `json:"id"`
	Code   int32  `json:"code"`
	Detail string `json:"detail"`
	Status string `json:"status"`
}

func renderError(w http.ResponseWriter, httpCode int, id, detail string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(httpCode)

	_ = json.NewEncoder(w).Encode(&apiError{
		ID:     id,
		Code:   int32(httpCode),
		Detail: detail,
		Status: http.StatusText(httpCode),
	})
}

func (h *Handler) writeError(w http.ResponseWriter, r *http.Request, err error) {
	var (
		httpCode int
		id       string
		detail   = err.Error()
	)

	var maxBytesErr *http.MaxBytesError

	switch {
	case errors.As(err, &maxBytesErr):
		httpCode = http.StatusRequestEntityTooLarge
		id = "api.request_too_large"
	case errors.Is(err, auth.IdentityNotFoundErr):
		httpCode = http.StatusUnauthorized
		id = "api.unauthenticated"
	case errors.Is(err, service.ErrSessionNotFound):
		httpCode = http.StatusNotFound
		id = "api.not_found"
	case errors.Is(err, service.ErrSessionConflict), errors.Is(err, service.ErrSessionDone):
		httpCode = http.StatusConflict
		id = "api.conflict"
	case errors.Is(err, service.ErrEmptyBody):
		httpCode = http.StatusBadRequest
		id = "api.bad_args"
	case errors.Is(err, service.ErrUploadNotStored):
		httpCode = http.StatusInternalServerError
		id = "api.upload_not_stored"
		detail = uploadNotStoredDetail
	default:
		// Anything but our own sentinel errors may come from another service and
		// carry its internals (storage error JSON, backend hosts, bucket paths).
		httpCode, id = http.StatusInternalServerError, "api.internal"
		detail = http.StatusText(httpCode)

		if st, ok := status.FromError(err); ok {
			httpCode, id = statusToHTTP(st.Code())
			detail = upstreamDetail(st, httpCode)
		}
	}

	h.logError(r, httpCode, id, err)
	renderError(w, httpCode, id, detail)
}

// statusToHTTP maps a gRPC status from an upstream service to the HTTP status
// and error id of the media API.
func statusToHTTP(code codes.Code) (int, string) {
	switch code { //nolint:exhaustive // the remaining codes map to 500 via default
	case codes.NotFound:
		return http.StatusNotFound, "api.not_found"
	case codes.Unauthenticated:
		return http.StatusUnauthorized, "api.unauthenticated"
	case codes.PermissionDenied:
		return http.StatusForbidden, "api.forbidden"
	case codes.InvalidArgument, codes.Aborted:
		return http.StatusBadRequest, "api.bad_args"
	case codes.AlreadyExists:
		return http.StatusConflict, "api.conflict"
	default:
		return http.StatusInternalServerError, "api.internal"
	}
}

// logError keeps the cause the client does not see; a call canceled because
// the client went away is not a server failure.
func (h *Handler) logError(r *http.Request, httpCode int, id string, err error) {
	if httpCode < http.StatusInternalServerError || canceled(err) {
		return
	}

	attrs := []any{
		slog.String("method", r.Method),
		slog.String("path", r.URL.Path),
		slog.String("id", id),
		slog.String("error", err.Error()),
	}
	if uploadID := r.URL.Query().Get("uploadId"); uploadID != "" {
		attrs = append(attrs, slog.String("upload_id", uploadID))
	}

	h.logger.ErrorContext(r.Context(), "media request failed", attrs...)
}

// logCopyError records a download that broke after the response had started:
// the status line is already sent, so the client only sees a cut body.
func (h *Handler) logCopyError(r *http.Request, err error) {
	if r.Context().Err() != nil || canceled(err) {
		return
	}

	h.logger.WarnContext(r.Context(), "media download interrupted",
		slog.String("method", r.Method),
		slog.String("path", r.URL.Path),
		slog.String("error", err.Error()))
}

func canceled(err error) bool {
	return errors.Is(err, context.Canceled) || status.Code(err) == codes.Canceled
}

const (
	// storageMalwareID is the id im-storage reports (as PermissionDenied) for a
	// file its antivirus check blocks.
	storageMalwareID = `"file.malware"`
	// storageFilePolicyID is the id im-storage reports (as FailedPrecondition)
	// when an upload breaks the domain's file policy.
	storageFilePolicyID = "policy.file.allow"
)

// upstreamDetail names the few upstream errors a user can act on; the rest get
// the generic status text.
func upstreamDetail(st *status.Status, httpCode int) string {
	switch {
	case st.Code() == codes.PermissionDenied && strings.Contains(st.Message(), storageMalwareID):
		return malwareDetail
	case st.Code() == codes.FailedPrecondition && strings.Contains(st.Message(), storageFilePolicyID):
		return filePolicyDetail
	default:
		return http.StatusText(httpCode)
	}
}

const (
	uploadNotStoredDetail = "File upload failed, try again later"
	malwareDetail         = "File is blocked by the antivirus check"
	filePolicyDetail      = "File is not allowed by the domain's file policy"
)
