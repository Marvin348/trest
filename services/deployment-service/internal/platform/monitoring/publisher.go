package monitoring

import "github.com/prometheus/client_golang/prometheus"

var publisherMessages = prometheus.NewCounterVec(
	prometheus.CounterOpts{
		Name: "trest_publisher_messages_total",
		Help: "Total RabbitMQ publish attempts.",
	},
	[]string{"result"},
)

func init() {
	prometheus.MustRegister(publisherMessages)
}

func RecordPublish(result string) {
	publisherMessages.WithLabelValues(result).Inc()
}
