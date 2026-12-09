package app

import (
	"fmt"
	"net"

	deploymentv1 "example.com/trest/contracts/deployment/v1"
	"example.com/trest/services/deployment-service/internal/platform/monitoring"

	"google.golang.org/grpc"
)

func newGRPCServer(address string, handler deploymentv1.DeploymentServiceServer) (*grpc.Server, net.Listener, error) {
	listener, err := net.Listen("tcp", address)
	if err != nil {
		return nil, nil, fmt.Errorf("listen on gRPC address: %w", err)
	}

	server := grpc.NewServer(
		grpc.UnaryInterceptor(monitoring.UnaryMetrics),
	)

	deploymentv1.RegisterDeploymentServiceServer(server, handler)

	return server, listener, nil
}
