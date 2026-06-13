package telemetry

import (
	"net/http"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/collectors"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

// registry is a dedicated (non-default) Prometheus registry. Using our own
// registry avoids surprise metrics leaking in from third-party libraries that
// register on the global default, and keeps the /metrics surface intentional.
var registry = prometheus.NewRegistry()

func init() {
	// Standard Go runtime + process metrics — what every dashboard expects.
	registry.MustRegister(
		collectors.NewGoCollector(),
		collectors.NewProcessCollector(collectors.ProcessCollectorOpts{}),
	)
}

// Registry returns the platform Prometheus registry. Services register their
// own collectors here.
func Registry() *prometheus.Registry { return registry }

// MustRegister registers collectors on the platform registry.
func MustRegister(cs ...prometheus.Collector) { registry.MustRegister(cs...) }

// MetricsHandler returns the HTTP handler for the /metrics endpoint.
func MetricsHandler() http.Handler {
	return promhttp.HandlerFor(registry, promhttp.HandlerOpts{
		EnableOpenMetrics: true,
		Registry:          registry,
	})
}
