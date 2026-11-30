package monitoring

import "github.com/prometheus/client_golang/prometheus"

var workerMessages = prometheus.NewCounter(
	prometheus.CounterOpts{
		Name: "trest_worker_messages_acked_total",
		Help: "Total worker messages acknowledged.",
	},
)

var workerRetries = prometheus.NewCounter(
	prometheus.CounterOpts{
		Name: "trest_worker_retries_total",
		Help: "Total worker retry messages published.",
	},
)

var workerRejected = prometheus.NewCounter(
	prometheus.CounterOpts{
		Name: "trest_worker_rejected_total",
		Help: "Total messages rejected without requeue.",
	},
)

func init() {
	prometheus.MustRegister(
		workerMessages,
		workerRetries,
		workerRejected,
	)
}

func RecordWorkerAck() {
	workerMessages.Inc()
}

func RecordWorkerRetry() {
	workerRetries.Inc()
}

func RecordWorkerRejected() {
	workerRejected.Inc()
}
