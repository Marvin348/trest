package command

import (
	"uuid"

	"example.com/trest/services/deployment-service/internal/deployment"
)

func newDeploymentRequestedMessage(params CreateDeploymentParams,
	deploymentID uuid.UUID,
) deployment.DeploymentRequestedMessage {
	return deployment.DeploymentRequestedMessage{
		DeploymentID:    deploymentID,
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
