package trestclient

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"
)

type DeploymentResponse struct {
	DeploymentId string `json:"deployment_id"`
	Status       string `json:"status"`
}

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

type ListDeploymentsOutput struct {
	Deployments []DeploymentDetails `json:"deployments"`
}

func (c *Client) CreateDeployment(
	applicationID string,
	idempotencyKey string,
) (*DeploymentResponse, error) {
	url := fmt.Sprintf("%s/applications/%s/deploy", c.baseURL, applicationID)

	req, err := http.NewRequest(http.MethodPost, url, nil)
	if err != nil {
		return nil, fmt.Errorf("create deployment request: %w", err)
	}
	req.Header.Set("Idempotency-Key", idempotencyKey)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("create deployment request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusCreated {
		bodyBytes, _ := io.ReadAll(resp.Body)

		return nil, fmt.Errorf(
			"create deployment failed: status %d: %s",
			resp.StatusCode,
			string(bodyBytes),
		)
	}

	var deploymentRes DeploymentResponse
	if err := json.NewDecoder(resp.Body).Decode(&deploymentRes); err != nil {
		return nil, fmt.Errorf("decode response: %w", err)
	}

	return &deploymentRes, nil
}

func (c *Client) ListDeployments(
	applicationID string) ([]DeploymentDetails, error) {
	url := fmt.Sprintf("%s/applications/%s/deployments", c.baseURL, applicationID)

	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return nil, fmt.Errorf("list deployments request: %w", err)
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("list deployments request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		bodyBytes, _ := io.ReadAll(resp.Body)

		return nil, fmt.Errorf(
			"list deployments failed: status %d: %s",
			resp.StatusCode,
			string(bodyBytes),
		)
	}

	var deployments []DeploymentDetails
	if err := json.NewDecoder(resp.Body).Decode(&deployments); err != nil {
		return nil, fmt.Errorf("decode response: %w", err)
	}

	return deployments, nil
}
