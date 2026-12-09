package tools

import (
	"context"

	"github.com/Marvin348/trest/services/mcp-server/internal/trestclient"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type CreateDeploymentInput struct {
	ApplicationID  string `json:"application_id" jsonschema:"The exact ID of an existing application. Do not invent an ID. Ask the user if no application ID is available."`
	IdempotencyKey string `json:"idempotency_key" jsonschema:"A valid non-zero UUID sent as the Idempotency-Key HTTP header. Use a new UUID for each new deployment. Reuse the same UUID when retrying the same deployment request."`
}

type ListDeploymentsInput struct {
	ApplicationID string `json:"application_id" jsonschema:"ID of an existing application. Never guess or generate an ID. Ask the user if the ID cannot be determined."`
}

func RegisterDeploymentTools(
	server *mcp.Server,
	client *trestclient.Client,
) {
	mcp.AddTool(
		server,
		&mcp.Tool{
			Name:        "create_deployment",
			Description: "Creates a new deployment inside a specific Trest application. Requires a valid application_id from an existing or newly created application.",
		},

		func(
			ctx context.Context,
			req *mcp.CallToolRequest,
			input CreateDeploymentInput,
		) (*mcp.CallToolResult, *trestclient.DeploymentResponse, error) {
			deployment, err := client.CreateDeployment(
				input.ApplicationID,
				input.IdempotencyKey,
			)
			if err != nil {
				return nil, nil, err
			}

			return nil, deployment, nil
		},
	)

	mcp.AddTool(
		server,
		&mcp.Tool{
			Name:        "list_deployments",
			Description: "Lists all deployments of an existing application, including their current status. Returns an empty list if no deployments exist. Never creates applications or deployments.",
		},

		func(ctx context.Context,
			req *mcp.CallToolRequest,
			input ListDeploymentsInput,
		) (*mcp.CallToolResult, *trestclient.ListDeploymentsOutput, error) {
			deployments, err := client.ListDeployments(input.ApplicationID)
			if err != nil {
				return nil, nil, err
			}

			return nil, &trestclient.ListDeploymentsOutput{
				Deployments: deployments,
			}, nil
		},
	)
}
