package grpc

import (
	"uuid"

	deploymentv1 "example.com/trest/contracts/deployment/v1"
	"example.com/trest/services/deployment-service/internal/deployment/command"
	"example.com/trest/services/deployment-service/internal/deployment/query"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"
)

func mapDeploymentsToProto(deployments []query.DeploymentDetails) []*deploymentv1.DeploymentDetails {
	result := make([]*deploymentv1.DeploymentDetails, 0, len(deployments))
	for _, d := range deployments {
		result = append(result, &deploymentv1.DeploymentDetails{
			Id:              d.ID.String(),
			ApplicationId:   d.ApplicationID.String(),
			Status:          string(d.Status),
			Image:           d.Image,
			Replicas:        d.Replicas,
			ContainerPort:   d.ContainerPort,
			CpuRequestM:     d.CPURequestM,
			CpuLimitM:       d.CPULimitM,
			MemoryRequestMi: d.MemoryRequestMi,
			MemoryLimitMi:   d.MemoryLimitMi,
			CreatedAt:       timestamppb.New(d.CreatedAt),
			UpdatedAt:       timestamppb.New(d.UpdatedAt),
		})
	}
	return result
}

func parseCreateDeploymentRequest(
	req *deploymentv1.CreateDeploymentRequest,
) (command.CreateDeploymentParams, error) {

	if req == nil {
		return command.CreateDeploymentParams{},
			status.Error(codes.InvalidArgument, "request is required")
	}

	requestID, err := uuid.Parse(req.GetRequestId())
	if err != nil || requestID == uuid.Nil() {
		return command.CreateDeploymentParams{},
			status.Error(codes.InvalidArgument, "invalid request_id")
	}

	applicationID, err := uuid.Parse(req.GetApplicationId())
	if err != nil || applicationID == uuid.Nil() {
		return command.CreateDeploymentParams{},
			status.Error(codes.InvalidArgument, "invalid application_id")
	}

	projectID, err := uuid.Parse(req.GetProjectId())
	if err != nil || projectID == uuid.Nil() {
		return command.CreateDeploymentParams{},
			status.Error(codes.InvalidArgument, "invalid project_id")
	}

	params := command.CreateDeploymentParams{
		RequestID:     requestID,
		ApplicationID: applicationID,
		ProjectID:     projectID,
		Image:         req.GetImage(),
		Replicas:      req.GetReplicas(),
		ContainerPort: req.GetContainerPort(),

		CPURequestM:     req.GetCpuRequestM(),
		CPULimitM:       req.GetCpuLimitM(),
		MemoryRequestMi: req.GetMemoryRequestMi(),
		MemoryLimitMi:   req.GetMemoryLimitMi(),

		// later env vars
	}

	return params, nil
}
