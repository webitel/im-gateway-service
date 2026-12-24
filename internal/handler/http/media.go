package http

import (
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"mime"
	"net/http"
	"strconv"
	"strings"

	"github.com/webitel/webitel-go-kit/pkg/errors"

	"github.com/webitel/im-gateway-service/internal/service/dto"
)

// downloadFile returns the full file.
func (h *Handler) downloadFile(w http.ResponseWriter, r *http.Request) {
	fileID, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		renderError(w, http.StatusBadRequest, "api.bad_args", "invalid file id")

		return
	}

	result, err := h.media.Download(r.Context(), &dto.MediaDownloadRequest{
		FileID: fileID,
		Offset: 0,
	})
	if err != nil {
		h.writeError(w, r, err)

		return
	}
	defer result.Body.Close()

	setFileHeaders(w, result.Metadata, true)

	if result.Metadata.Size > 0 {
		w.Header().Set("Content-Length", strconv.FormatInt(result.Metadata.Size, 10))
	}

	if _, err := io.Copy(w, result.Body); err != nil {
		h.logCopyError(r, err)
	}
}

// streamFile supports Range-based partial downloads.
func (h *Handler) streamFile(w http.ResponseWriter, r *http.Request) {
	fileID, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		renderError(w, http.StatusBadRequest, "api.bad_args", "invalid file id")

		return
	}

	var (
		offset         int64
		end            int64
		isRangeRequest bool
	)

	if rangeHeader := r.Header.Get("Range"); rangeHeader != "" {
		var parseErr error

		offset, end, parseErr = parseRangeStart(rangeHeader)
		if parseErr != nil {
			renderError(w, http.StatusRequestedRangeNotSatisfiable, "api.bad_args", "invalid Range header")

			return
		}

		isRangeRequest = true
	}

	result, err := h.media.Download(r.Context(), &dto.MediaDownloadRequest{
		FileID: fileID,
		Offset: offset,
	})
	if err != nil {
		h.writeError(w, r, err)

		return
	}
	defer result.Body.Close()

	setFileHeaders(w, result.Metadata, false)
	w.Header().Set("Accept-Ranges", "bytes")

	if isRangeRequest {
		if result.Metadata.Size > 0 && offset >= result.Metadata.Size {
			w.Header().Set("Content-Range", fmt.Sprintf("bytes */%d", result.Metadata.Size))
			renderError(w, http.StatusRequestedRangeNotSatisfiable, "api.bad_range", "requested range not satisfiable")

			return
		}

		actualEnd := end
		if actualEnd < 0 || actualEnd >= result.Metadata.Size {
			actualEnd = result.Metadata.Size - 1
		}

		bytesToRead := actualEnd - offset + 1

		w.Header().Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", offset, actualEnd, result.Metadata.Size))
		w.Header().Set("Content-Length", strconv.FormatInt(bytesToRead, 10))
		w.WriteHeader(http.StatusPartialContent)

		reader := io.LimitReader(result.Body, bytesToRead)
		if _, err := io.Copy(w, reader); err != nil {
			h.logCopyError(r, err)

			return
		}

		return
	}

	if result.Metadata.Size > 0 {
		w.Header().Set("Content-Length", strconv.FormatInt(result.Metadata.Size, 10))
	}

	if _, err := io.Copy(w, result.Body); err != nil {
		h.logCopyError(r, err)
	}
}

// setFileHeaders describes a stored file so that a browser never renders it
// as a page of this origin: the type is never sniffed, and anything but plain
// media is sent as a download.
func setFileHeaders(w http.ResponseWriter, meta *dto.FileMetadata, download bool) {
	mimeType := meta.MimeType
	if mimeType == "" {
		mimeType = fallbackMimeType
	}

	w.Header().Set("Content-Type", mimeType)
	w.Header().Set("X-Content-Type-Options", "nosniff")

	if download || !inlineSafe(mimeType) {
		w.Header().Set("Content-Disposition", attachmentDisposition(meta.Name))
	}
}

const fallbackMimeType = "application/octet-stream"

func attachmentDisposition(name string) string {
	if v := mime.FormatMediaType("attachment", map[string]string{"filename": name}); v != "" {
		return v
	}

	return "attachment"
}

var inlineMimeTypes = map[string]bool{
	"image/png":       true,
	"image/jpeg":      true,
	"image/gif":       true,
	"image/webp":      true,
	"image/bmp":       true,
	"image/avif":      true,
	"image/heic":      true,
	"image/heif":      true,
	"application/pdf": true,
	"text/plain":      true,
}

func inlineSafe(mimeType string) bool {
	mediaType, _, err := mime.ParseMediaType(mimeType)
	if err != nil {
		return false
	}

	if strings.HasPrefix(mediaType, "audio/") || strings.HasPrefix(mediaType, "video/") {
		return true
	}

	return inlineMimeTypes[mediaType]
}

// createUploadSession establish session to upload file
func (h *Handler) createUploadSession(w http.ResponseWriter, r *http.Request) {
	var req dto.CreateUploadSessionRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		renderError(w, http.StatusBadRequest, "api.bad_args", "invalid request body")

		return
	}

	uploadID, err := h.media.CreateUploadSession(r.Context(), req.Name)
	if err != nil {
		h.writeError(w, r, err)

		return
	}

	w.Header().Set("Content-Type", "application/json")

	if err := json.NewEncoder(w).Encode(dto.CreateUploadSessionResponse{UploadID: uploadID}); err != nil {
		h.logger.Error("failed to encode response", slog.String("error", err.Error()))
	}
}

// getUploadFileInfo returns the uploaded size during the active upload session
func (h *Handler) getUploadFileInfo(w http.ResponseWriter, r *http.Request) {
	uploadID := r.URL.Query().Get("uploadId")
	if uploadID == "" {
		renderError(w, http.StatusBadRequest, "api.bad_args", "missing uploadId")

		return
	}

	size, err := h.media.GetUploadFileInfo(r.Context(), uploadID)
	if err != nil {
		h.writeError(w, r, err)

		return
	}

	w.Header().Set("Content-Type", "application/json")

	if err := json.NewEncoder(w).Encode(dto.FileInfoResponse{UploadID: uploadID, Size: size}); err != nil {
		h.logger.Error("failed to encode response", slog.String("error", err.Error()))
	}
}

// uploadFile forwards file to storage
func (h *Handler) uploadFile(w http.ResponseWriter, r *http.Request) {
	uploadID := r.URL.Query().Get("uploadId")
	if uploadID == "" {
		renderError(w, http.StatusBadRequest, "api.bad_args", "missing uploadId")

		return
	}

	meta, err := h.media.AppendContent(r.Context(), uploadID, r.Body)
	if err != nil {
		h.writeError(w, r, err)

		return
	}

	w.Header().Set("Content-Type", "application/json")

	if err := json.NewEncoder(w).Encode(dto.SuccessfullyUploadResponse{
		FileID:   meta.ID,
		Name:     meta.Name,
		MimeType: meta.MimeType,
		Size:     meta.Size,
		Hash:     meta.Hash,
	}); err != nil {
		h.logger.Error("failed to encode response", slog.String("error", err.Error()))
	}
}

func (h *Handler) terminateUploadSession(w http.ResponseWriter, r *http.Request) {
	uploadID := r.URL.Query().Get("uploadId")
	if uploadID == "" {
		renderError(w, http.StatusBadRequest, "api.bad_args", "missing uploadId")

		return
	}

	if err := h.media.TerminateUploadSession(uploadID); err != nil {
		h.writeError(w, r, err)

		return
	}

	w.WriteHeader(http.StatusNoContent)
}

// parseRangeStart extracts the start byte offset from a Range header value.
// Accepts "bytes=START-" and "bytes=START-END" formats.
func parseRangeStart(rangeHeader string) (int64, int64, error) {
	const prefix = "bytes="
	if !strings.HasPrefix(rangeHeader, prefix) {
		return 0, 0, errors.InvalidArgument("unsupported range unit", errors.WithID("http.media.parse_range_stat"))
	}

	spec := strings.TrimPrefix(rangeHeader, prefix)

	parts := strings.SplitN(spec, "-", 2)
	if len(parts) == 0 || parts[0] == "" {
		return 0, 0, errors.InvalidArgument("missing range start", errors.WithID("http.media.parse_range_start"))
	}

	endRange := int64(-1)

	if len(parts) == 2 && parts[1] != "" {
		end, err := strconv.ParseInt(parts[1], 10, 64)
		if err != nil {
			return 0, 0, errors.InvalidArgument("invalid end range value", errors.WithCause(err), errors.WithID("http.media.parse_range_start"))
		}

		endRange = end
	}

	startRange, err := strconv.Atoi(parts[0])
	if err != nil {
		return 0, 0, errors.InvalidArgument("invalid start range value", errors.WithCause(err), errors.WithID("http.media.parse_range_start"))
	}

	return int64(startRange), endRange, nil
}
