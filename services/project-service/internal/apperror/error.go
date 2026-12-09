package apperror

import (
	"context"
	"errors"
	"fmt"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type Code string

const (
	NotFound         Code = "NOT_FOUND"
	Conflict         Code = "CONFLICT"
	Forbidden        Code = "FORBIDDEN"
	Validation       Code = "VALIDATION_ERROR"
	Canceled         Code = "CANCELED"
	DeadlineExceeded Code = "DEADLINE_EXCEEDED"
	Unavailable      Code = "UNAVAILABLE"
	Internal         Code = "INTERNAL_ERROR"
)

type AppError struct {
	Code    Code
	Message string
	Cause   error
}

func (e *AppError) Error() string {
	if e.Cause != nil {
		return fmt.Sprintf("%s: %v", e.Message, e.Cause)
	}

	return e.Message
}

func (e *AppError) Unwrap() error {
	return e.Cause
}

// FromError maps context and gRPC errors to application errors without exposing
// upstream error messages. Unknown errors use fallbackMsg; nil stays nil.
// Handle domain-specific cases in the calling service first; the domain messages
// here are generic fallbacks. Existing AppErrors retain their code and message.
func FromError(err error, fallbackMsg string) *AppError {
	if err == nil {
		return nil
	}

	var appErr *AppError
	if errors.As(err, &appErr) {
		return appErr
	}

	code := status.Code(err)
	if errors.Is(err, context.Canceled) {
		code = codes.Canceled
	} else if errors.Is(err, context.DeadlineExceeded) {
		code = codes.DeadlineExceeded
	}

	result := &AppError{Code: Internal, Message: fallbackMsg, Cause: err}
	switch code {
	case codes.NotFound:
		result.Code, result.Message = NotFound, "Resource not found"
	case codes.AlreadyExists:
		result.Code, result.Message = Conflict, "Resource already exists"
	case codes.PermissionDenied:
		result.Code, result.Message = Forbidden, "Access forbidden"
	case codes.InvalidArgument:
		result.Code, result.Message = Validation, "Invalid request"
	case codes.Canceled:
		result.Code, result.Message = Canceled, "Request canceled"
	case codes.DeadlineExceeded:
		result.Code, result.Message = DeadlineExceeded, "Request deadline exceeded"
	case codes.Unavailable:
		result.Code, result.Message = Unavailable, "Service unavailable"
	}

	return result
}
