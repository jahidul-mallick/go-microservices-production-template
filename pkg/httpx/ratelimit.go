package httpx

import (
	"net"
	"net/http"
	"sync"
	"time"

	"golang.org/x/time/rate"

	"github.com/jahidul-mallick/go-microservices-production-template/pkg/auth"
	apperr "github.com/jahidul-mallick/go-microservices-production-template/pkg/errors"
)

// RateLimitConfig configures the per-client token bucket.
//
// This is a single-instance limiter — correct for fairness/abuse protection at
// the pod level. Global, cluster-wide limiting belongs at the edge (Istio /
// NGINX / a Redis-backed limiter); see docs/system-design for the layering.
type RateLimitConfig struct {
	RPS   float64       // sustained requests/sec per client
	Burst int           // bucket size
	TTL   time.Duration // idle eviction window
}

type clientLimiter struct {
	limiter  *rate.Limiter
	lastSeen time.Time
}

type limiterStore struct {
	mu      sync.Mutex
	clients map[string]*clientLimiter
	cfg     RateLimitConfig
}

// RateLimit builds a per-client rate-limiting middleware. The client key is the
// authenticated subject when present, else the real client IP.
func RateLimit(cfg RateLimitConfig) func(http.Handler) http.Handler {
	if cfg.RPS <= 0 {
		cfg.RPS = 100
	}
	if cfg.Burst <= 0 {
		cfg.Burst = int(cfg.RPS) * 2
	}
	if cfg.TTL <= 0 {
		cfg.TTL = 10 * time.Minute
	}
	store := &limiterStore{clients: make(map[string]*clientLimiter), cfg: cfg}
	go store.gc()

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			key := clientKey(r)
			if !store.get(key).Allow() {
				w.Header().Set("Retry-After", "1")
				Error(w, r, apperr.New(apperr.CodeRateLimited, "rate limit exceeded"))
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

func (s *limiterStore) get(key string) *rate.Limiter {
	s.mu.Lock()
	defer s.mu.Unlock()
	cl, ok := s.clients[key]
	if !ok {
		cl = &clientLimiter{limiter: rate.NewLimiter(rate.Limit(s.cfg.RPS), s.cfg.Burst)}
		s.clients[key] = cl
	}
	cl.lastSeen = time.Now()
	return cl.limiter
}

func (s *limiterStore) gc() {
	ticker := time.NewTicker(s.cfg.TTL)
	defer ticker.Stop()
	for range ticker.C {
		cutoff := time.Now().Add(-s.cfg.TTL)
		s.mu.Lock()
		for k, cl := range s.clients {
			if cl.lastSeen.Before(cutoff) {
				delete(s.clients, k)
			}
		}
		s.mu.Unlock()
	}
}

func clientKey(r *http.Request) string {
	if p, ok := auth.PrincipalFromContext(r.Context()); ok && p.Subject != "" {
		return "sub:" + p.Subject
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return "ip:" + r.RemoteAddr
	}
	return "ip:" + host
}
