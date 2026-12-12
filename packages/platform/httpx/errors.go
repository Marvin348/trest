package httpx

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"

	"github.com/Marvin348/trest/packages/platform/apperror"
)

type ErrorResponse struct {
	Error ErrorDetail `json:"error"`
}

type ErrorDetail struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

// Non-standard status used for canceled requests (Client Closed Request).
const statusClientClosedRequest = 499

func WriteError(w http.ResponseWriter, err error) {
	var appErr *apperror.AppError

	if !errors.As(err, &appErr) {
		slog.Error("Unhandled request error", "error", err)

		writeJSONError(
			w,
			http.StatusInternalServerError,
			"INTERNAL_ERROR",
			"Internal server error",
		)
		return
	}

	status := http.StatusInternalServerError

	switch appErr.Code {
	case apperror.NotFound:
		status = http.StatusNotFound
	case apperror.Conflict:
		status = http.StatusConflict
	case apperror.Forbidden:
		status = http.StatusForbidden
	case apperror.Unauthorized:
		status = http.StatusUnauthorized
	case apperror.Validation:
		status = http.StatusBadRequest
	case apperror.Canceled:
		status = statusClientClosedRequest
	case apperror.DeadlineExceeded:
		status = http.StatusGatewayTimeout
	case apperror.Unavailable:
		status = http.StatusServiceUnavailable
	}

	if status == http.StatusInternalServerError {
		slog.Error("Internal request error", "error", err)
	}

	writeJSONError(w, status, string(appErr.Code), appErr.Message)
}

func writeJSONError(
	w http.ResponseWriter,
	status int,
	code string,
	message string,
) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)

	_ = json.NewEncoder(w).Encode(ErrorResponse{
		Error: ErrorDetail{
			Code:    code,
			Message: message,
		},
	})
}
