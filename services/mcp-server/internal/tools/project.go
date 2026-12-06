package tools

import (
	"context"

	"github.com/Marvin348/trest/services/mcp-server/internal/trestclient"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type CreateProjectInput struct {
	Name string `json:"name" jsonschema:"Name of the project"`
}

func RegisterProjectTools(
	server *mcp.Server,
	client *trestclient.Client,
) {
	mcp.AddTool(
		server,
		&mcp.Tool{
			Name:        "create_project",
			Description: "Creates a new project in Trest",
		},

		func(
			ctx context.Context,
			req *mcp.CallToolRequest,
			input CreateProjectInput,
		) (*mcp.CallToolResult, any, error) {
			project, err := client.CreateProject(input.Name)
			if err != nil {
				return nil, nil, err
			}

			return nil, project, nil
		},
	)
}