package kubernetes

import (
	"context"
	"fmt"
	"uuid"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

func (e *Executor) Cleanup(ctx context.Context,
	deploymentID uuid.UUID) error {
	err := e.client.AppsV1().Deployments(e.namespace).Delete(
		ctx,
		deploymentName(deploymentID),
		metav1.DeleteOptions{},
	)
	if err != nil && !apierrors.IsNotFound(err) {
		return fmt.Errorf("delete kubernetes deployment: %w", err)
	}

	err = e.client.CoreV1().Secrets(e.namespace).Delete(
		ctx,
		secretName(deploymentID),
		metav1.DeleteOptions{},
	)
	if err != nil && !apierrors.IsNotFound(err) {
		return fmt.Errorf("delete kubernetes secret: %w", err)
	}

	return nil
}
