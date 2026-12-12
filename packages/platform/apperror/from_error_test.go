package apperror_test

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/Marvin348/trest/packages/platform/apperror"
)

func TestFromError(t *testing.T) {
	for _, tc := range []struct {
		name    string
		cause   error
		code    apperror.Code
		message string
	}{
		{"canceled", fmt.Errorf("delete: %w", context.Canceled), apperror.Canceled, "Request canceled"},
		{"deadline", fmt.Errorf("delete: %w", context.DeadlineExceeded), apperror.DeadlineExceeded, "Request deadline exceeded"},
		{"unknown", errors.New("private details"), apperror.Internal, "Failed to log out"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := apperror.FromError(tc.cause, "Failed to log out")
			if got.Code != tc.code || got.Message != tc.message {
				t.Fatalf("got code=%s message=%q, want code=%s message=%q", got.Code, got.Message, tc.code, tc.message)
			}
			if !errors.Is(got, tc.cause) {
				t.Fatal("original cause was lost")
			}
		})
	}

	t.Run("preserves application error", func(t *testing.T) {
		original := &apperror.AppError{Code: apperror.NotFound, Message: "Session not found"}
		if got := apperror.FromError(fmt.Errorf("delete: %w", original), "fallback"); got != original {
			t.Fatal("existing AppError was replaced")
		}
	})

	t.Run("nil", func(t *testing.T) {
		if got := apperror.FromError(nil, "fallback"); got != nil {
			t.Fatal("expected nil for nil error")
		}
	})
}
