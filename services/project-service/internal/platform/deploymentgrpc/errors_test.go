package deploymentgrpc

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/Marvin348/trest/packages/platform/apperror"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func TestFromError(t *testing.T) {
	for _, tc := range []struct {
		name    string
		err     error
		code    apperror.Code
		message string
	}{
		{"canceled context", context.Canceled, apperror.Canceled, "Request canceled"},
		{"wrapped deadline", fmt.Errorf("database: %w", context.DeadlineExceeded), apperror.DeadlineExceeded, "Request deadline exceeded"},
		{"gRPC canceled", status.Error(codes.Canceled, "private upstream details"), apperror.Canceled, "Request canceled"},
		{"wrapped gRPC deadline", fmt.Errorf("rpc: %w", status.Error(codes.DeadlineExceeded, "private upstream details")), apperror.DeadlineExceeded, "Request deadline exceeded"},
		{"unavailable", status.Error(codes.Unavailable, "private upstream details"), apperror.Unavailable, "Service unavailable"},
		{"validation", status.Error(codes.InvalidArgument, "private upstream details"), apperror.Validation, "Invalid request"},
		{"conflict", status.Error(codes.AlreadyExists, "private upstream details"), apperror.Conflict, "Resource already exists"},
		{"missing resource", status.Error(codes.NotFound, "private upstream details"), apperror.NotFound, "Resource not found"},
		{"forbidden", status.Error(codes.PermissionDenied, "private upstream details"), apperror.Forbidden, "Access forbidden"},
		{"internal gRPC error", status.Error(codes.Internal, "private upstream details"), apperror.Internal, "Operation failed"},
		{"unmapped gRPC error", status.Error(codes.Unknown, "private upstream details"), apperror.Internal, "Operation failed"},
		{"ordinary error", errors.New("private database details"), apperror.Internal, "Operation failed"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			result := FromError(tc.err, "Operation failed")
			require.Equal(t, tc.code, result.Code)
			require.Equal(t, tc.message, result.Message)
			require.ErrorIs(t, result, tc.err)
		})
	}

	t.Run("nil", func(t *testing.T) {
		require.Nil(t, FromError(nil, "Operation failed"))
	})

	t.Run("preserves existing application error", func(t *testing.T) {
		original := &apperror.AppError{Code: apperror.NotFound, Message: "application not found", Cause: context.Canceled}
		result := FromError(fmt.Errorf("service: %w", original), "Operation failed")
		require.Same(t, original, result)
	})
}
