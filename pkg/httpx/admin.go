package httpx

import (
	"net/http"
	"net/http/pprof"

	"github.com/go-chi/chi/v5"

	"github.com/jahidul-mallick/go-microservices-production-template/pkg/health"
	"github.com/jahidul-mallick/go-microservices-production-template/pkg/telemetry"
	"github.com/jahidul-mallick/go-microservices-production-template/pkg/version"
)

// AdminMux assembles the operational endpoints that belong on the *internal*
// admin port (never exposed at the public ingress):
//
//	GET /livez      Kubernetes liveness probe
//	GET /readyz     Kubernetes readiness probe (dependency checks)
//	GET /startupz   Kubernetes startup probe
//	GET /metrics    Prometheus scrape endpoint
//	GET /version    build metadata
//	    /debug/pprof Go runtime profiling (guard at the network layer)
//
// Keeping these off the public port means health checks and profiling can't be
// reached by external clients, and /metrics never leaks cardinality to the edge.
func AdminMux(checker *health.Checker) http.Handler {
	r := chi.NewRouter()

	r.Get("/livez", checker.LivenessHandler())
	r.Get("/readyz", checker.ReadinessHandler())
	r.Get("/startupz", checker.StartupHandler())

	r.Handle("/metrics", telemetry.MetricsHandler())

	r.Get("/version", func(w http.ResponseWriter, _ *http.Request) {
		JSON(w, http.StatusOK, version.Get())
	})

	// net/http/pprof handlers.
	r.HandleFunc("/debug/pprof/", pprof.Index)
	r.HandleFunc("/debug/pprof/cmdline", pprof.Cmdline)
	r.HandleFunc("/debug/pprof/profile", pprof.Profile)
	r.HandleFunc("/debug/pprof/symbol", pprof.Symbol)
	r.HandleFunc("/debug/pprof/trace", pprof.Trace)
	r.Handle("/debug/pprof/{profile}", http.HandlerFunc(pprof.Index))

	return r
}
