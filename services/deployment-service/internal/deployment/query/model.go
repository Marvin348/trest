package query

import (
	"time"
	"uuid"

	"github.com/Marvin348/deployment-service/internal/deployment"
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
