package query

import (
	"time"
	"uuid"

	"example.com/trest/services/deployment-service/internal/deployment"
)

type DeploymentDetails struct {
	ID            uuid.UUID
	ApplicationID uuid.UUID

	Image         string
	Replicas      int32
	ContainerPort int32

	CPURequestM     int32
	CPULimitM       int32
	MemoryRequestMi int32
	MemoryLimitMi   int32

	Status    deployment.Status
	CreatedAt time.Time
	UpdatedAt time.Time
}
