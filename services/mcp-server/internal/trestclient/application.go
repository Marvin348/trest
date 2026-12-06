package trestclient

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"
)

type ApplicationRequest struct {
	Name          string `json:"name"`
	Image         string `json:"image"`
	PlanID        string `json:"plan_id"`
	ContainerPort int    `json:"container_port"`
}

type ApplicationResponse struct {
	ID              string    `json:"id"`
	ProjectID       string    `json:"project_id"`
	PlanID          string    `json:"plan_id"`
	Image           string    `json:"image"`
	Name            string    `json:"name"`
	Replicas        int       `json:"replicas"`
	CPURequestM     int       `json:"cpu_request_m"`
	CPULimitM       int       `json:"cpu_limit_m"`
	MemoryRequestMi int       `json:"memory_request_mi"`
	MemoryLimitMi   int       `json:"memory_limit_mi"`
	ContainerPort   int       `json:"container_port"`
	CreatedAt       time.Time `json:"created_at"`
	UpdatedAt       time.Time `json:"updated_at"`
}

func (c *Client) CreateApplication(
	projectID string,
	request ApplicationRequest) (*ApplicationResponse, error) {
	jsonBytes, err := json.Marshal(request)
	if err != nil {
		return nil, fmt.Errorf("marshal create application request: %w", err)
	}

	url := fmt.Sprintf("%s/projects/%s/applications", c.baseURL, projectID)

	resp, err := c.httpClient.Post(
		url,
		"application/json",
		bytes.NewReader(jsonBytes),
	)
	if err != nil {
		return nil, fmt.Errorf("create application request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusCreated {
		bodyBytes, _ := io.ReadAll(resp.Body)

		return nil, fmt.Errorf(
			"create application failed: status %d: %s",
			resp.StatusCode,
			string(bodyBytes),
		)
	}

	var application ApplicationResponse
	if err := json.NewDecoder(resp.Body).Decode(&application); err != nil {
		return nil, fmt.Errorf("decode response: %w", err)
	}

	return &application, nil
}
