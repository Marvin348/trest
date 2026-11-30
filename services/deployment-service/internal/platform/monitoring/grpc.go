package monitoring

import (
	"context"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"google.golang.org/grpc"
	"google.golang.org/grpc/status"
)

var grpcRequests = prometheus.NewCounterVec(
	prometheus.CounterOpts{
		Name: "trest_grpc_requests_total",
		Help: "Total number of gRPC requests.",
	},
	[]string{"method", "code"},
)

var grpcDuration = prometheus.NewHistogramVec(
	prometheus.HistogramOpts{
		Name:    "trest_grpc_request_duration_seconds",
		Help:    "Duration of gRPC requests in seconds.",
		Buckets: prometheus.DefBuckets,
	},
	[]string{"method"},
)

func init() {
	prometheus.MustRegister(grpcRequests, grpcDuration)
}

func UnaryMetrics(
	ctx context.Context,
	req any,
	info *grpc.UnaryServerInfo,
	handler grpc.UnaryHandler,
) (any, error) {
	start := time.Now()

	response, err := handler(ctx, req)

	grpcRequests.WithLabelValues(
		info.FullMethod,
		status.Code(err).String(),
	).Inc()

	grpcDuration.WithLabelValues(
		info.FullMethod,
	).Observe(time.Since(start).Seconds())

	return response, err
}
