package kubernetes

import (
	"context"
	"fmt"

	"example.com/trest/services/deployment-service/internal/deployment"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

type DeploymentStatus string

const (
	DeploymentNotFound DeploymentStatus = "NOT_FOUND"
	DeploymentPending  DeploymentStatus = "PENDING"
	DeploymentReady    DeploymentStatus = "READY"
)

func (e *Executor) GetDeploymentStatus(
	ctx context.Context,
	message deployment.DeploymentRequestedMessage,
) (DeploymentStatus, error) {
	name := deploymentName(message.DeploymentID)

	deploymentClient := e.client.AppsV1().Deployments(e.namespace)

	existing, err := deploymentClient.Get(
		ctx,
		name,
		metav1.GetOptions{},
	)
	if apierrors.IsNotFound(err) {
		return DeploymentNotFound, nil
	}

	if err != nil {
		return "", fmt.Errorf("get kubernetes deployment: %w", err)
	}

	secretName := secretName(message.DeploymentID)
	desired := newDeployment(message, secretName)

	if !sameDeploymentConfig(existing, desired) {
		return "", ErrDeploymentMismatch
	}

	if existing.Status.ObservedGeneration >= existing.Generation &&
		existing.Status.AvailableReplicas >= message.Replicas &&
		existing.Status.UpdatedReplicas >= message.Replicas {
		return DeploymentReady, nil
	}

	return DeploymentPending, nil
}
