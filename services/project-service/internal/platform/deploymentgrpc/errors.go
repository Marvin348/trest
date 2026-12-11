package deploymentgrpc

import (
	"context"
	"errors"

	"github.com/Marvin348/trest/packages/platform/apperror"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// FromError maps context and gRPC errors to application errors without exposing
// upstream error messages. Unknown errors use fallbackMsg; nil stays nil.
// Handle domain-specific cases in the calling service first; the domain messages
// here are generic fallbacks. Existing AppErrors retain their code and message.
func FromError(err error, fallbackMsg string) *apperror.AppError {
	if err == nil {
		return nil
	}

	var appErr *apperror.AppError
	if errors.As(err, &appErr) {
		return appErr
	}

	code := status.Code(err)
	if errors.Is(err, context.Canceled) {
		code = codes.Canceled
	} else if errors.Is(err, context.DeadlineExceeded) {
		code = codes.DeadlineExceeded
	}

	result := &apperror.AppError{Code: apperror.Internal, Message: fallbackMsg, Cause: err}
	switch code {
	case codes.NotFound:
		result.Code, result.Message = apperror.NotFound, "Resource not found"
	case codes.AlreadyExists:
		result.Code, result.Message = apperror.Conflict, "Resource already exists"
	case codes.PermissionDenied:
		result.Code, result.Message = apperror.Forbidden, "Access forbidden"
	case codes.InvalidArgument:
		result.Code, result.Message = apperror.Validation, "Invalid request"
	case codes.Canceled:
		result.Code, result.Message = apperror.Canceled, "Request canceled"
	case codes.DeadlineExceeded:
		result.Code, result.Message = apperror.DeadlineExceeded, "Request deadline exceeded"
	case codes.Unavailable:
		result.Code, result.Message = apperror.Unavailable, "Service unavailable"
	}

	return result
}
