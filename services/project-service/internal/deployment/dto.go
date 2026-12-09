package deployment

import (
	"time"
)

type DeploymentDetails struct {
	ID            string
	ApplicationID string

	Image         string
	Replicas      int32
	ContainerPort int32

	CPURequestM     int32
	CPULimitM       int32
	MemoryRequestMi int32
	MemoryLimitMi   int32

	Status    string
	CreatedAt time.Time
	UpdatedAt time.Time
}
