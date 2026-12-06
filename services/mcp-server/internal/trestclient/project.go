package trestclient

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
)

type ProjectResponse struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

func (c *Client) CreateProject(name string) (*ProjectResponse, error) {
	jsonBytes, err := json.Marshal(struct {
		Name string `json:"name"`
	}{Name: name})
	if err != nil {
		return nil, fmt.Errorf("marshal create project request: %w", err)
	}

	resp, err := c.httpClient.Post(
		c.baseURL+"/projects",
		"application/json",
		bytes.NewReader(jsonBytes),
	)
	if err != nil {
		return nil, fmt.Errorf("create project request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusCreated {
		return nil, fmt.Errorf(
			"create project failed: status %d",
			resp.StatusCode,
		)
	}

	var project ProjectResponse
	if err := json.NewDecoder(resp.Body).Decode(&project); err != nil {
		return nil, fmt.Errorf("decode response: %w", err)
	}

	return &project, nil
}
