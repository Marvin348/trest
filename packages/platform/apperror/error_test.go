package apperror_test

import (
	"errors"
	"fmt"
	"testing"

	"github.com/Marvin348/trest/packages/platform/apperror"
)

func TestAppErrorPreservesCause(t *testing.T) {
	cause := errors.New("private database details")
	original := &apperror.AppError{
		Code:    apperror.Conflict,
		Message: "User already exists",
		Cause:   cause,
	}
	wrapped := fmt.Errorf("register user: %w", original)
	if !errors.Is(wrapped, cause) {
		t.Fatal("wrapped AppError lost its underlying cause")
	}
	var result *apperror.AppError
	if !errors.As(wrapped, &result) || result != original {
		t.Fatal("wrapped AppError lost its identity")
	}
}
