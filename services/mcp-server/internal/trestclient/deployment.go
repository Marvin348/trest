package trestclient

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
)

type DeploymentResponse struct {
	DeploymentId string `json:"deployment_id"`
	Status       string `json:"status"`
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
