package httpx

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"example.com/trest/services/project-service/internal/apperror"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func TestWriteMappedError(t *testing.T) {
	for _, tc := range []struct {
		name   string
		err    error
		status int
		code   string
	}{
		{"canceled context", context.Canceled, 499, "CANCELED"},
		{"gRPC canceled", status.Error(codes.Canceled, "private details"), 499, "CANCELED"},
		{"deadline context", context.DeadlineExceeded, http.StatusGatewayTimeout, "DEADLINE_EXCEEDED"},
		{"gRPC deadline", status.Error(codes.DeadlineExceeded, "private details"), http.StatusGatewayTimeout, "DEADLINE_EXCEEDED"},
		{"unavailable", status.Error(codes.Unavailable, "private details"), http.StatusServiceUnavailable, "UNAVAILABLE"},
		{"unknown error", errors.New("private details"), http.StatusInternalServerError, "INTERNAL_ERROR"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			mapped := apperror.FromError(tc.err, "Operation failed")
			recorder := httptest.NewRecorder()
			WriteError(recorder, fmt.Errorf("handler: %w", mapped))

			require.Equal(t, tc.status, recorder.Code)
			var response ErrorResponse
			require.NoError(t, json.Unmarshal(recorder.Body.Bytes(), &response))
			require.Equal(t, tc.code, response.Error.Code)
			require.Equal(t, mapped.Message, response.Error.Message)
			require.NotContains(t, recorder.Body.String(), "private details")
		})
	}
}
