package deployment

import (
	"context"
	"errors"
	"fmt"
	"time"
	"uuid"

	deploymentv1 "example.com/trest/contracts/deployment/v1"
	"example.com/trest/services/project-service/internal/application"
	"example.com/trest/services/project-service/internal/platform/deploymentgrpc"
	"github.com/Marvin348/trest/packages/platform/apperror"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type Service struct {
	applicationRepo applicationRepository
	client          deploymentv1.DeploymentServiceClient
}

type applicationRepository interface {
	FindOwnedDeployConfigByID(
		ctx context.Context,
		id, ownerID uuid.UUID,
	) (application.ApplicationDeployConfig, error)

	ExistsOwnedByID(
		ctx context.Context,
		id, ownerID uuid.UUID,
	) (bool, error)
}

func NewService(applicationRepo applicationRepository,
	client deploymentv1.DeploymentServiceClient) *Service {
	return &Service{
		applicationRepo: applicationRepo,
		client:          client}
}

func (s *Service) Deploy(ctx context.Context,
	ownerID, applicationID, requestID uuid.UUID) (*deploymentv1.CreateDeploymentResponse, error) {

	appConfig, err := s.applicationRepo.FindOwnedDeployConfigByID(ctx, applicationID, ownerID)
	if errors.Is(err, application.ErrNotFound) {
		return nil,
			&apperror.AppError{
				Code:    apperror.NotFound,
				Message: "application not found",
				Cause:   err,
			}
	}
	if err != nil {
		return nil,
			fmt.Errorf("get application: %w", err)
	}

	request := &deploymentv1.CreateDeploymentRequest{
		RequestId:       requestID.String(),
		ApplicationId:   appConfig.ID.String(),
		ProjectId:       appConfig.ProjectID.String(),
		Image:           appConfig.Image,
		Replicas:        appConfig.Replicas,
		ContainerPort:   appConfig.ContainerPort,
		CpuRequestM:     appConfig.CPURequestM,
		CpuLimitM:       appConfig.CPULimitM,
		MemoryRequestMi: appConfig.MemoryRequestMi,
		MemoryLimitMi:   appConfig.MemoryLimitMi,
	}

	rpcCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()

	response, err := s.client.CreateDeployment(rpcCtx, request)
	if err != nil {
		switch status.Code(err) {
		case codes.InvalidArgument:
			return nil, &apperror.AppError{
				Code:    apperror.Validation,
				Message: "Invalid deployment configuration",
				Cause:   err,
			}
		case codes.AlreadyExists:
			return nil, &apperror.AppError{
				Code:    apperror.Conflict,
				Message: "Request ID already used for a different deployment",
				Cause:   err,
			}
		}

		return nil, deploymentgrpc.FromError(err, "Failed to create deployment")
	}

	return response, nil
}

func (s *Service) ListDeployments(ctx context.Context,
	ownerID, applicationID uuid.UUID) ([]DeploymentDetails, error) {
	exists, err := s.applicationRepo.ExistsOwnedByID(ctx, applicationID, ownerID)
	if err != nil {
		return nil, fmt.Errorf("check application existence (%s): %w",
			applicationID, err)
	}

	if !exists {
		return nil,
			&apperror.AppError{
				Code:    apperror.NotFound,
				Message: "application not found",
			}
	}

	rpcCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()

	response, err := s.client.ListDeployments(
		rpcCtx, &deploymentv1.ListDeploymentsRequest{
			ApplicationId: applicationID.String(),
		})
	if err != nil {
		if status.Code(err) == codes.InvalidArgument {
			return nil, &apperror.AppError{
				Code:    apperror.Validation,
				Message: "Invalid application ID",
				Cause:   err,
			}
		}

		return nil, deploymentgrpc.FromError(err, "Failed to list deployments")
	}

	return mapDeploymentsToDTO(response.GetDeployments()), nil
}
