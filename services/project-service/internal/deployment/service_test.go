package deployment

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"
	"uuid"

	deploymentv1 "example.com/trest/contracts/deployment/v1"
	"example.com/trest/services/project-service/internal/application"
	"github.com/Marvin348/trest/packages/platform/apperror"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"
)

type fakeApplicationRepository struct {
	existsByID           func(context.Context, uuid.UUID, uuid.UUID) (bool, error)
	findDeployConfigByID func(
		ctx context.Context,
		id, ownerID uuid.UUID,
	) (application.ApplicationDeployConfig, error)
	calls int
}

func (f *fakeApplicationRepository) ExistsOwnedByID(ctx context.Context, id, ownerID uuid.UUID) (bool, error) {
	return f.existsByID(ctx, id, ownerID)
}

func (f *fakeApplicationRepository) FindOwnedDeployConfigByID(
	ctx context.Context,
	id, ownerID uuid.UUID,
) (application.ApplicationDeployConfig, error) {
	f.calls++
	return f.findDeployConfigByID(ctx, id, ownerID)
}

type fakeDeploymentClient struct {
	listDeployments  func(context.Context, *deploymentv1.ListDeploymentsRequest) (*deploymentv1.ListDeploymentsResponse, error)
	createDeployment func(
		ctx context.Context,
		request *deploymentv1.CreateDeploymentRequest,
	) (*deploymentv1.CreateDeploymentResponse, error)
	calls int
}

func (f *fakeDeploymentClient) ListDeployments(
	ctx context.Context,
	request *deploymentv1.ListDeploymentsRequest,
	_ ...grpc.CallOption,
) (*deploymentv1.ListDeploymentsResponse, error) {
	return f.listDeployments(ctx, request)
}

func (f *fakeDeploymentClient) CreateDeployment(
	ctx context.Context,
	request *deploymentv1.CreateDeploymentRequest,
	_ ...grpc.CallOption,
) (*deploymentv1.CreateDeploymentResponse, error) {
	f.calls++
	return f.createDeployment(ctx, request)
}

func TestServiceDeploy(t *testing.T) {
	ownerID := uuid.New()
	applicationID := uuid.MustParse("11111111-1111-4111-8111-111111111111")
	requestID := uuid.MustParse("22222222-2222-4222-8222-222222222222")
	appConfig := application.ApplicationDeployConfig{
		ID:              applicationID,
		ProjectID:       uuid.MustParse("33333333-3333-4333-8333-333333333333"),
		Image:           "nginx:1.27",
		Replicas:        3,
		ContainerPort:   8080,
		CPURequestM:     100,
		CPULimitM:       250,
		MemoryRequestMi: 256,
		MemoryLimitMi:   512,
	}

	t.Run("passes application configuration to CreateDeployment", func(t *testing.T) {
		expectedResponse := &deploymentv1.CreateDeploymentResponse{
			DeploymentId: "44444444-4444-4444-8444-444444444444",
			Status:       "QUEUED",
		}

		repo := &fakeApplicationRepository{
			findDeployConfigByID: func(
				_ context.Context,
				id, actualOwnerID uuid.UUID,
			) (application.ApplicationDeployConfig, error) {
				require.Equal(t, applicationID, id)
				require.Equal(t, ownerID, actualOwnerID)
				return appConfig, nil
			},
		}

		client := &fakeDeploymentClient{
			createDeployment: func(
				ctx context.Context,
				request *deploymentv1.CreateDeploymentRequest,
			) (*deploymentv1.CreateDeploymentResponse, error) {
				deadline, ok := ctx.Deadline()
				require.True(t, ok, "gRPC context should have a deadline")
				require.WithinDuration(t, time.Now().Add(3*time.Second), deadline, 250*time.Millisecond)

				require.Equal(t, requestID.String(), request.GetRequestId())
				require.Equal(t, appConfig.ID.String(), request.GetApplicationId())
				require.Equal(t, appConfig.ProjectID.String(), request.GetProjectId())
				require.Equal(t, appConfig.Image, request.GetImage())
				require.Equal(t, appConfig.Replicas, request.GetReplicas())
				require.Equal(t, appConfig.ContainerPort, request.GetContainerPort())
				require.Equal(t, appConfig.CPURequestM, request.GetCpuRequestM())
				require.Equal(t, appConfig.CPULimitM, request.GetCpuLimitM())
				require.Equal(t, appConfig.MemoryRequestMi, request.GetMemoryRequestMi())
				require.Equal(t, appConfig.MemoryLimitMi, request.GetMemoryLimitMi())

				return expectedResponse, nil
			},
		}

		service := NewService(repo, client)
		response, err := service.Deploy(context.Background(), ownerID, applicationID, requestID)

		require.NoError(t, err)
		require.Same(t, expectedResponse, response)
		require.Equal(t, 1, repo.calls)
		require.Equal(t, 1, client.calls)
	})

	t.Run("maps application not found to NotFound", func(t *testing.T) {
		repo := &fakeApplicationRepository{
			findDeployConfigByID: func(
				_ context.Context,
				_, _ uuid.UUID,
			) (application.ApplicationDeployConfig, error) {
				return application.ApplicationDeployConfig{},
					fmt.Errorf("find application: %w", application.ErrNotFound)
			},
		}

		client := &fakeDeploymentClient{
			createDeployment: func(
				_ context.Context,
				_ *deploymentv1.CreateDeploymentRequest,
			) (*deploymentv1.CreateDeploymentResponse, error) {
				t.Fatal("CreateDeployment must not be called when the application is missing")
				return nil, nil
			},
		}

		service := NewService(repo, client)
		response, err := service.Deploy(context.Background(), ownerID, applicationID, requestID)

		require.Nil(t, response)
		requireAppError(t, err, apperror.NotFound, "application not found")
		require.ErrorIs(t, err, application.ErrNotFound)
		require.Equal(t, 1, repo.calls)
		require.Zero(t, client.calls)
	})

	t.Run("wraps unexpected repository error", func(t *testing.T) {
		repositoryErr := errors.New("database unavailable")
		repo := &fakeApplicationRepository{
			findDeployConfigByID: func(
				_ context.Context,
				_, _ uuid.UUID,
			) (application.ApplicationDeployConfig, error) {
				return application.ApplicationDeployConfig{}, repositoryErr
			},
		}

		client := &fakeDeploymentClient{
			createDeployment: func(
				_ context.Context,
				_ *deploymentv1.CreateDeploymentRequest,
			) (*deploymentv1.CreateDeploymentResponse, error) {
				t.Fatal("CreateDeployment must not be called after a repository error")
				return nil, nil
			},
		}

		service := NewService(repo, client)
		response, err := service.Deploy(context.Background(), ownerID, applicationID, requestID)

		require.Nil(t, response)
		require.ErrorContains(t, err, "get application")
		require.ErrorIs(t, err, repositoryErr)
		require.Equal(t, 1, repo.calls)
		require.Zero(t, client.calls)
	})

	for _, testCase := range []struct {
		name         string
		grpcCode     codes.Code
		appErrorCode apperror.Code
		message      string
	}{
		{
			name:         "maps InvalidArgument to Validation",
			grpcCode:     codes.InvalidArgument,
			appErrorCode: apperror.Validation,
			message:      "Invalid deployment configuration",
		},
		{
			name:         "maps AlreadyExists to Conflict",
			grpcCode:     codes.AlreadyExists,
			appErrorCode: apperror.Conflict,
			message:      "Request ID already used for a different deployment",
		},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			grpcErr := status.Error(testCase.grpcCode, "gRPC failure")
			repo := successfulApplicationRepository(appConfig)
			client := &fakeDeploymentClient{
				createDeployment: func(
					_ context.Context,
					_ *deploymentv1.CreateDeploymentRequest,
				) (*deploymentv1.CreateDeploymentResponse, error) {
					return nil, grpcErr
				},
			}

			service := NewService(repo, client)
			response, err := service.Deploy(context.Background(), ownerID, applicationID, requestID)

			require.Nil(t, response)
			requireAppError(t, err, testCase.appErrorCode, testCase.message)
			require.ErrorIs(t, err, grpcErr)
			require.Equal(t, 1, repo.calls)
			require.Equal(t, 1, client.calls)
		})
	}

	for _, testCase := range []struct {
		name         string
		grpcCode     codes.Code
		appErrorCode apperror.Code
		message      string
	}{
		{name: "maps unavailable gRPC service", grpcCode: codes.Unavailable, appErrorCode: apperror.Unavailable, message: "Service unavailable"},
		{name: "maps gRPC timeout", grpcCode: codes.DeadlineExceeded, appErrorCode: apperror.DeadlineExceeded, message: "Request deadline exceeded"},
		{name: "maps gRPC cancellation", grpcCode: codes.Canceled, appErrorCode: apperror.Canceled, message: "Request canceled"},
		{name: "uses fallback for internal gRPC error", grpcCode: codes.Internal, appErrorCode: apperror.Internal, message: "Failed to create deployment"},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			grpcErr := status.Error(testCase.grpcCode, "gRPC failure")
			repo := successfulApplicationRepository(appConfig)
			client := &fakeDeploymentClient{
				createDeployment: func(
					_ context.Context,
					_ *deploymentv1.CreateDeploymentRequest,
				) (*deploymentv1.CreateDeploymentResponse, error) {
					return nil, grpcErr
				},
			}

			service := NewService(repo, client)
			response, err := service.Deploy(context.Background(), ownerID, applicationID, requestID)

			require.Nil(t, response)
			requireAppError(t, err, testCase.appErrorCode, testCase.message)
			require.ErrorIs(t, err, grpcErr)
			require.Equal(t, 1, repo.calls)
			require.Equal(t, 1, client.calls)
		})
	}
}

func TestServiceListDeployments(t *testing.T) {
	ownerID := uuid.New()
	deploymentID := uuid.MustParse("22222222-2222-4111-8222-111111111111")
	applicationID := uuid.MustParse("11111111-1111-4111-8111-111111111111")

	createdAt := time.Date(2026, time.December, 9, 6, 0, 0, 0, time.UTC)
	updatedAt := time.Date(2026, time.December, 9, 6, 5, 0, 0, time.UTC)

	grpcResponse := &deploymentv1.ListDeploymentsResponse{
		Deployments: []*deploymentv1.DeploymentDetails{
			{
				Id:              deploymentID.String(),
				ApplicationId:   applicationID.String(),
				Status:          "SUCCEEDED",
				Image:           "nginx:latest",
				Replicas:        2,
				ContainerPort:   80,
				CpuRequestM:     100,
				CpuLimitM:       250,
				MemoryRequestMi: 250,
				MemoryLimitMi:   500,
				CreatedAt:       timestamppb.New(createdAt),
				UpdatedAt:       timestamppb.New(updatedAt),
			},
		},
	}

	expected := []DeploymentDetails{
		{
			ID:              deploymentID.String(),
			ApplicationID:   applicationID.String(),
			Status:          "SUCCEEDED",
			Image:           "nginx:latest",
			Replicas:        2,
			ContainerPort:   80,
			CPURequestM:     100,
			CPULimitM:       250,
			MemoryRequestMi: 250,
			MemoryLimitMi:   500,
			CreatedAt:       createdAt,
			UpdatedAt:       updatedAt,
		},
	}

	repo := &fakeApplicationRepository{
		existsByID: func(
			_ context.Context,
			id, actualOwnerID uuid.UUID) (bool, error) {
			assert.Equal(t, applicationID, id)
			assert.Equal(t, ownerID, actualOwnerID)
			return true, nil
		},
	}

	client := &fakeDeploymentClient{
		listDeployments: func(ctx context.Context,
			req *deploymentv1.ListDeploymentsRequest) (*deploymentv1.ListDeploymentsResponse, error) {
			assert.Equal(t, applicationID.String(), req.GetApplicationId())

			return grpcResponse, nil
		},
	}

	service := NewService(repo, client)
	result, err := service.ListDeployments(context.Background(), ownerID, applicationID)

	require.NoError(t, err)
	require.Equal(t, expected, result)
}

func TestServiceListDeploymentsMapsErrors(t *testing.T) {
	ownerID := uuid.New()
	applicationID := uuid.New()
	for _, tc := range []struct {
		name    string
		err     error
		code    apperror.Code
		message string
	}{
		{"invalid application ID", status.Error(codes.InvalidArgument, "upstream"), apperror.Validation, "Invalid application ID"},
		{"canceled", status.Error(codes.Canceled, "upstream"), apperror.Canceled, "Request canceled"},
		{"deadline exceeded", status.Error(codes.DeadlineExceeded, "upstream"), apperror.DeadlineExceeded, "Request deadline exceeded"},
		{"internal", status.Error(codes.Internal, "upstream"), apperror.Internal, "Failed to list deployments"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := &fakeApplicationRepository{
				existsByID: func(_ context.Context, id, _ uuid.UUID) (bool, error) {
					require.Equal(t, applicationID, id)
					return true, nil
				},
			}
			client := &fakeDeploymentClient{
				listDeployments: func(_ context.Context, req *deploymentv1.ListDeploymentsRequest) (*deploymentv1.ListDeploymentsResponse, error) {
					require.Equal(t, applicationID.String(), req.GetApplicationId())
					return nil, tc.err
				},
			}
			response, err := NewService(repo, client).ListDeployments(context.Background(), ownerID, applicationID)
			require.Nil(t, response)
			requireAppError(t, err, tc.code, tc.message)
			require.ErrorIs(t, err, tc.err)
		})
	}
}

func successfulApplicationRepository(
	config application.ApplicationDeployConfig,
) *fakeApplicationRepository {
	return &fakeApplicationRepository{
		findDeployConfigByID: func(
			_ context.Context,
			_, _ uuid.UUID,
		) (application.ApplicationDeployConfig, error) {
			return config, nil
		},
	}
}

func requireAppError(
	t *testing.T,
	err error,
	code apperror.Code,
	message string,
) {
	t.Helper()

	var appErr *apperror.AppError
	require.ErrorAs(t, err, &appErr)
	require.Equal(t, code, appErr.Code)
	require.Equal(t, message, appErr.Message)
}
