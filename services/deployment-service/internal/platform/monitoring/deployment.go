package monitoring

import (
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
	"time"
)

var deploymentsFinished = promauto.NewCounterVec(
	prometheus.CounterOpts{
		Name: "trest_deployments_finished_total",
		Help: "Total number of finished deployments.",
	},
	[]string{"status"},
)

var deploymentExecutionDuration = promauto.NewHistogramVec(
	prometheus.HistogramOpts{
		Name:    "trest_deployment_execution_duration_seconds",
		Help:    "Duration of Kubernetes deployment executions.",
		Buckets: []float64{0.5, 1, 2, 5, 10, 30, 60, 120},
	},
	[]string{"result"},
)

func RecordDeploymentFinished(status string) {
	deploymentsFinished.WithLabelValues(status).Inc()
}

func RecordDeploymentExecution(duration time.Duration, result string) {
	deploymentExecutionDuration.
		WithLabelValues(result).
		Observe(duration.Seconds())
}
