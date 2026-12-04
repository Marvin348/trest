package worker

import "errors"

var ErrDeploymentTimeout = errors.New("deployment did not become ready within 15 minutes")
