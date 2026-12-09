package deployment

import deploymentv1 "example.com/trest/contracts/deployment/v1"

func mapDeploymentsToDTO(
	deployments []*deploymentv1.DeploymentDetails,
) []DeploymentDetails {

	result := make([]DeploymentDetails, 0, len(deployments))

	for _, d := range deployments {
		result = append(result, DeploymentDetails{
			ID:              d.Id,
			ApplicationID:   d.ApplicationId,
			Status:          d.Status,
			Image:           d.Image,
			Replicas:        d.Replicas,
			ContainerPort:   d.ContainerPort,
			CPURequestM:     d.CpuRequestM,
			CPULimitM:       d.CpuLimitM,
			MemoryRequestMi: d.MemoryRequestMi,
			MemoryLimitMi:   d.MemoryLimitMi,
			CreatedAt:       d.CreatedAt.AsTime(),
			UpdatedAt:       d.UpdatedAt.AsTime(),
		})
	}

	return result
}
