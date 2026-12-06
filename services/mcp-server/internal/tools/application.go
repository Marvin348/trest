package tools

import (
	"context"

	"github.com/Marvin348/trest/services/mcp-server/internal/trestclient"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type CreateApplicationInput struct {
	ProjectID string `json:"project_id" jsonschema:"The exact ID of an existing project. Do not invent an ID. Ask the user if no project ID is available."`
	trestclient.ApplicationRequest
}

func RegisterApplicationTools(
	server *mcp.Server,
	client *trestclient.Client,
) {
	mcp.AddTool(
		server,
		&mcp.Tool{
			Name:        "create_application",
			Description: "Creates a new application inside a specific Trest project. Requires a valid project_id from an existing or newly created project.",
		},

		func(
			ctx context.Context,
			req *mcp.CallToolRequest,
			input CreateApplicationInput,
		) (*mcp.CallToolResult, *trestclient.ApplicationResponse, error) {
			application, err := client.CreateApplication(
				input.ProjectID,
				input.ApplicationRequest,
			)
			if err != nil {
				return nil, nil, err
			}

			return nil, application, nil
		},
	)
}
