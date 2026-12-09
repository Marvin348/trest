package grpc

import (
	"context"
	"errors"
	"uuid"

	deploymentv1 "example.com/trest/contracts/deployment/v1"
	"example.com/trest/services/deployment-service/internal/deployment"
	"example.com/trest/services/deployment-service/internal/deployment/command"
	"example.com/trest/services/deployment-service/internal/deployment/query"
	"example.com/trest/services/deployment-service/internal/eventstore"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type Server struct {
	deploymentv1.UnimplementedDeploymentServiceServer
	commandService *command.Service
	queryRepo      *query.Repository
}

func NewServer(commandService *command.Service,
	queryRepo *query.Repository) *Server {
	return &Server{
		commandService: commandService,
		queryRepo:      queryRepo,
	}
}

func (s *Server) CreateDeployment(
	ctx context.Context,
	req *deploymentv1.CreateDeploymentRequest,
) (*deploymentv1.CreateDeploymentResponse, error) {

	params, err := parseCreateDeploymentRequest(req)
	if err != nil {
		return nil, err
	}

	result, err := s.commandService.Create(ctx, params)

	if err != nil {
		switch {
		case errors.Is(err, deployment.ErrInvalidDeployment):
			return nil, status.Error(codes.InvalidArgument, err.Error())

		case errors.Is(err, context.Canceled):
			return nil, status.Error(codes.Canceled, "request canceled")

		case errors.Is(err, context.DeadlineExceeded):
			return nil, status.Error(codes.DeadlineExceeded, "deadline exceeded")

		case errors.Is(err, eventstore.ErrConcurrencyConflict):
			return nil, status.Error(
				codes.Aborted,
				"deployment was modified concurrently",
			)

		case errors.Is(err, deployment.ErrIdempotencyConflict):
			return nil, status.Error(codes.AlreadyExists,
				"request_id already used for a different deployment")
		}

		return nil, status.Error(codes.Internal, "failed to create deployment")
	}

	return &deploymentv1.CreateDeploymentResponse{
		DeploymentId: result.ID.String(),
		Status:       string(result.Status),
	}, nil
}

func (s *Server) ListDeployments(ctx context.Context,
	req *deploymentv1.ListDeploymentsRequest,
) (*deploymentv1.ListDeploymentsResponse, error) {
	applicationID, err := uuid.Parse(req.GetApplicationId())
	if err != nil {
		return nil, status.Error(
			codes.InvalidArgument,
			"invalid application_id",
		)
	}

	deployments, err := s.queryRepo.ListDeployments(ctx, applicationID)

	if err != nil {
		switch {
		case errors.Is(err, context.Canceled):
			return nil, status.Error(codes.Canceled, "request canceled")

		case errors.Is(err, context.DeadlineExceeded):
			return nil, status.Error(codes.DeadlineExceeded, "deadline exceeded")

		default:
			return nil, status.Error(codes.Internal, "failed to list deployments")
		}
	}

	return &deploymentv1.ListDeploymentsResponse{
		Deployments: mapDeploymentsToProto(deployments),
	}, nil
}
