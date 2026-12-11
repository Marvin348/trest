package httpx_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Marvin348/trest/packages/platform/apperror"
	"github.com/Marvin348/trest/packages/platform/httpx"
)

func TestWriteError(t *testing.T) {
	for _, tc := range []struct {
		name    string
		code    apperror.Code
		status  int
		message string
	}{
		{"not found", apperror.NotFound, http.StatusNotFound, "Application not found"},
		{"conflict", apperror.Conflict, http.StatusConflict, "Deployment request already exists"},
		{"forbidden", apperror.Forbidden, http.StatusForbidden, "Access forbidden"},
		{"validation", apperror.Validation, http.StatusBadRequest, "Invalid email address"},
		{"canceled", apperror.Canceled, 499, "Request canceled"},
		{"deadline", apperror.DeadlineExceeded, http.StatusGatewayTimeout, "Request deadline exceeded"},
		{"unavailable", apperror.Unavailable, http.StatusServiceUnavailable, "Service unavailable"},
		{"internal", apperror.Internal, http.StatusInternalServerError, "Operation failed"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			mapped := &apperror.AppError{Code: tc.code, Message: tc.message, Cause: errors.New("private details")}
			recorder := httptest.NewRecorder()
			httpx.WriteError(recorder, fmt.Errorf("handler: %w", mapped))

			if recorder.Code != tc.status {
				t.Fatalf("HTTP status = %d, want %d", recorder.Code, tc.status)
			}
			if got := recorder.Header().Get("Content-Type"); got != "application/json" {
				t.Fatalf("Content-Type = %q, want application/json", got)
			}
			var response httpx.ErrorResponse
			if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
				t.Fatal(err)
			}
			want := httpx.ErrorDetail{Code: string(tc.code), Message: tc.message}
			if response.Error != want {
				t.Fatalf("error response = %#v, want %#v", response.Error, want)
			}
		})
	}
}

func TestWriteErrorHidesUnexpectedErrors(t *testing.T) {
	for _, cause := range []error{errors.New("private database details"), context.Canceled} {
		recorder := httptest.NewRecorder()
		httpx.WriteError(recorder, cause)
		if recorder.Code != http.StatusInternalServerError {
			t.Fatalf("HTTP status = %d, want 500", recorder.Code)
		}
		var response httpx.ErrorResponse
		if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
			t.Fatal(err)
		}
		want := httpx.ErrorDetail{Code: "INTERNAL_ERROR", Message: "Internal server error"}
		if response.Error != want {
			t.Fatalf("error response = %#v, want %#v", response.Error, want)
		}
	}
}
