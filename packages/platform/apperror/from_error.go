package apperror

import (
	"context"
	"errors"
)

// FromError preserves application errors and maps context errors to their common
// codes. Other errors use Internal and fallbackMsg, with the original cause kept.
func FromError(err error, fallbackMsg string) *AppError {
	if err == nil {
		return nil
	}

	var appErr *AppError
	if errors.As(err, &appErr) {
		return appErr
	}

	code, message := Internal, fallbackMsg
	switch {
	case errors.Is(err, context.Canceled):
		code, message = Canceled, "Request canceled"
	case errors.Is(err, context.DeadlineExceeded):
		code, message = DeadlineExceeded, "Request deadline exceeded"
	}

	return &AppError{Code: code, Message: message, Cause: err}
}
