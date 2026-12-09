package command

import (
	"example.com/trest/services/deployment-service/internal/deployment"
)

func newDeploymentCreatedPayload(
	params CreateDeploymentParams,
) deployment.DeploymentCreatedPayload {
	return deployment.DeploymentCreatedPayload{
		RequestID:       params.RequestID,
		ProjectID:       params.ProjectID,
		ApplicationID:   params.ApplicationID,
		Image:           params.Image,
		Replicas:        params.Replicas,
		ContainerPort:   params.ContainerPort,
		CPURequestM:     params.CPURequestM,
		CPULimitM:       params.CPULimitM,
		MemoryRequestMi: params.MemoryRequestMi,
		MemoryLimitMi:   params.MemoryLimitMi,
		Environment:     params.Environment,
	}
}
