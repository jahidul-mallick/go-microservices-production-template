// Package health implements Kubernetes-style probes:
//
//   - Liveness  (/livez)   — is the process healthy enough to keep running?
//     Fails only on unrecoverable state; a failed liveness probe ⇒ restart.
//   - Readiness (/readyz)  — can we serve traffic right now? Runs dependency
//     checks (DB, cache, broker). A failed readiness probe ⇒ pulled from the
//     Service endpoints, but NOT restarted.
//   - Startup   (/startupz)— gate slow boots so liveness doesn't kill us early.
//
// Getting this distinction right is what prevents restart storms and cascading
// failures during a dependency blip. See docs/runbooks for the on-call view.
package health

import (
	"context"
	"encoding/json"
	"net/http"
	"sync"
	"sync/atomic"
	"time"
)

// Check is a named dependency probe. It must respect ctx cancellation/timeout.
type Check func(ctx context.Context) error

type namedCheck struct {
	name  string
	check Check
}

// Checker aggregates readiness/startup checks and tracks a "shutting down" flag
// so that, during graceful termination, readiness flips to false (draining)
// while liveness stays true until the process actually exits.
type Checker struct {
	mu           sync.RWMutex
	readiness    []namedCheck
	startup      []namedCheck
	timeout      time.Duration
	shuttingDown atomic.Bool
}

// New creates a Checker. perCheckTimeout bounds each individual probe.
func New(perCheckTimeout time.Duration) *Checker {
	if perCheckTimeout <= 0 {
		perCheckTimeout = 2 * time.Second
	}
	return &Checker{timeout: perCheckTimeout}
}

// AddReadiness registers a readiness check (run on /readyz).
func (c *Checker) AddReadiness(name string, check Check) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.readiness = append(c.readiness, namedCheck{name, check})
}

// AddStartup registers a startup check (run on /startupz).
func (c *Checker) AddStartup(name string, check Check) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.startup = append(c.startup, namedCheck{name, check})
}

// SetShuttingDown marks the process as draining so readiness reports NOT ready.
func (c *Checker) SetShuttingDown() { c.shuttingDown.Store(true) }

type response struct {
	Status  string            `json:"status"`
	Details map[string]string `json:"details,omitempty"`
}

// LivenessHandler always reports OK unless the process is fundamentally broken.
// (We deliberately do NOT check dependencies here — that's readiness's job.)
func (c *Checker) LivenessHandler() http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, response{Status: "ok"})
	}
}

// ReadinessHandler runs all readiness checks in parallel and reports 200 only
// if every check passes and we're not shutting down.
func (c *Checker) ReadinessHandler() http.HandlerFunc {
	return c.runHandler(func() []namedCheck { return c.readiness }, true)
}

// StartupHandler runs the startup checks (does not consider the drain flag).
func (c *Checker) StartupHandler() http.HandlerFunc {
	return c.runHandler(func() []namedCheck { return c.startup }, false)
}

func (c *Checker) runHandler(get func() []namedCheck, honourDrain bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if honourDrain && c.shuttingDown.Load() {
			writeJSON(w, http.StatusServiceUnavailable,
				response{Status: "draining", Details: map[string]string{"server": "shutting down"}})
			return
		}

		c.mu.RLock()
		checks := get()
		timeout := c.timeout
		c.mu.RUnlock()

		details := make(map[string]string, len(checks))
		var mu sync.Mutex
		var wg sync.WaitGroup
		healthy := true

		reqCtx := r.Context()
		for _, nc := range checks {
			wg.Add(1)
			go func(ctx context.Context, nc namedCheck) {
				defer wg.Done()
				ctx, cancel := context.WithTimeout(ctx, timeout)
				defer cancel()
				status := "ok"
				if err := nc.check(ctx); err != nil {
					status = "error: " + err.Error()
					mu.Lock()
					healthy = false
					mu.Unlock()
				}
				mu.Lock()
				details[nc.name] = status
				mu.Unlock()
			}(reqCtx, nc)
		}
		wg.Wait()

		code := http.StatusOK
		status := "ok"
		if !healthy {
			code = http.StatusServiceUnavailable
			status = "unhealthy"
		}
		writeJSON(w, code, response{Status: status, Details: details})
	}
}

func writeJSON(w http.ResponseWriter, code int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(body)
}
