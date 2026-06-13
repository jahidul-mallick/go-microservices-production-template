package httpx

import (
	"context"
	"errors"
	"net/http"
	"runtime/debug"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/prometheus/client_golang/prometheus"

	apperr "github.com/jahidul-mallick/go-microservices-production-template/pkg/errors"
	"github.com/jahidul-mallick/go-microservices-production-template/pkg/log"
	"github.com/jahidul-mallick/go-microservices-production-template/pkg/telemetry"
)

// RequestIDHeader is the canonical correlation header propagated across hops.
const RequestIDHeader = "X-Request-ID"

type requestIDKey struct{}

// --- HTTP server metrics (registered once on the platform registry) ----------

var (
	httpRequestsTotal = prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "http_server_requests_total",
		Help: "Total HTTP requests processed, partitioned by method, route and status.",
	}, []string{"method", "route", "status"})

	httpRequestDuration = prometheus.NewHistogramVec(prometheus.HistogramOpts{
		Name:    "http_server_request_duration_seconds",
		Help:    "HTTP request latency distribution.",
		Buckets: prometheus.DefBuckets, // 5ms .. 10s; tune per SLO
	}, []string{"method", "route", "status"})

	httpInflight = prometheus.NewGauge(prometheus.GaugeOpts{
		Name: "http_server_inflight_requests",
		Help: "In-flight HTTP requests.",
	})
)

func init() {
	telemetry.MustRegister(httpRequestsTotal, httpRequestDuration, httpInflight)
}

// statusRecorder captures the status code and bytes written for logging/metrics.
type statusRecorder struct {
	http.ResponseWriter
	status int
	bytes  int
}

func (s *statusRecorder) WriteHeader(code int) {
	s.status = code
	s.ResponseWriter.WriteHeader(code)
}

func (s *statusRecorder) Write(b []byte) (int, error) {
	if s.status == 0 {
		s.status = http.StatusOK
	}
	n, err := s.ResponseWriter.Write(b)
	s.bytes += n
	return n, err
}

// RequestID ensures every request has a correlation ID, stores it on the
// context, and echoes it back to the client.
func RequestID(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := r.Header.Get(RequestIDHeader)
		if id == "" {
			id = uuid.NewString()
		}
		ctx := context.WithValue(r.Context(), requestIDKey{}, id)
		w.Header().Set(RequestIDHeader, id)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// RequestIDFromContext returns the correlation ID, or "".
func RequestIDFromContext(ctx context.Context) string {
	if id, ok := ctx.Value(requestIDKey{}).(string); ok {
		return id
	}
	return ""
}

// Logger emits a structured access log per request and binds a request-scoped
// logger (with request_id) onto the context for downstream layers.
func Logger(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w}

		reqID := RequestIDFromContext(r.Context())
		ctx, logger := log.With(
			r.Context(),
			"request_id", reqID,
			"http.method", r.Method,
			"http.path", r.URL.Path,
		)

		next.ServeHTTP(rec, r.WithContext(ctx))

		if rec.status == 0 {
			rec.status = http.StatusOK
		}
		logger.LogAttrs(
			ctx, levelForStatus(rec.status), "http request",
			attrInt("http.status", rec.status),
			attrInt("http.response_bytes", rec.bytes),
			attrDur("duration", time.Since(start)),
			attrStr("http.remote", r.RemoteAddr),
			attrStr("http.user_agent", r.UserAgent()),
		)
	})
}

// Metrics records Prometheus counters/histograms keyed by the chi route pattern
// (NOT the raw path) to keep label cardinality bounded.
func Metrics(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		httpInflight.Inc()
		defer httpInflight.Dec()

		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w}
		next.ServeHTTP(rec, r)

		route := chi.RouteContext(r.Context()).RoutePattern()
		if route == "" {
			route = "unmatched"
		}
		if rec.status == 0 {
			rec.status = http.StatusOK
		}
		status := strconv.Itoa(rec.status)
		httpRequestsTotal.WithLabelValues(r.Method, route, status).Inc()
		httpRequestDuration.WithLabelValues(r.Method, route, status).Observe(time.Since(start).Seconds())
	})
}

// Recoverer converts panics into a 500 Problem response and logs the stack,
// so one bad handler can't take down the process.
func Recoverer(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		defer func() {
			rec := recover()
			if rec == nil {
				return
			}
			// Let the server's abort sentinel propagate untouched.
			if err, ok := rec.(error); ok && errors.Is(err, http.ErrAbortHandler) {
				panic(rec)
			}
			log.FromContext(ctx).Error(
				"panic recovered",
				attrAny("panic", rec),
				attrStr("stack", string(debug.Stack())),
			)
			Error(w, r, apperr.Internal("internal server error"))
		}()
		next.ServeHTTP(w, r)
	})
}

// SecurityHeaders applies conservative, OWASP-aligned response headers.
func SecurityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Content-Security-Policy", "default-src 'none'; frame-ancestors 'none'")
		h.Set("Strict-Transport-Security", "max-age=63072000; includeSubDomains")
		next.ServeHTTP(w, r)
	})
}
