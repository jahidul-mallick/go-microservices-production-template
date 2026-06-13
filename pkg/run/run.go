// Package run is a tiny process supervisor: it starts a set of long-running
// components, propagates SIGINT/SIGTERM as context cancellation, and shuts
// everything down within a deadline. This is the backbone of graceful shutdown
// — draining in-flight requests before the pod disappears.
package run

import (
	"context"
	"errors"
	"fmt"
	"os/signal"
	"syscall"
	"time"

	"golang.org/x/sync/errgroup"

	"github.com/jahidul-mallick/go-microservices-production-template/pkg/log"
)

// Component is a supervised unit of work. Start should block until ctx is
// cancelled or it fails; Stop is invoked (with a fresh, bounded context) to
// release resources during shutdown.
type Component struct {
	Name  string
	Start func(ctx context.Context) error
	Stop  func(ctx context.Context) error
}

// Run starts all components and blocks until a termination signal arrives or
// any component returns a non-nil error, then stops everything in parallel
// within shutdownTimeout.
func Run(ctx context.Context, shutdownTimeout time.Duration, components ...Component) error { //nolint:contextcheck // signal.NotifyContext derives the returned context from the passed ctx.
	ctx, stop := signal.NotifyContext(ctx, syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	logger := log.FromContext(ctx)
	g, gctx := errgroup.WithContext(ctx)

	for _, c := range components {
		g.Go(func() error {
			logger.Info("component starting", "component", c.Name)
			if err := c.Start(gctx); err != nil {
				return fmt.Errorf("%s: %w", c.Name, err)
			}
			return nil
		})
	}

	// Wait for cancellation (signal or first failure).
	<-gctx.Done()
	logger.Info("shutdown initiated", "reason", context.Cause(gctx))

	shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()

	var stopGroup errgroup.Group
	for _, c := range components {
		if c.Stop == nil {
			continue
		}
		stopGroup.Go(func() error {
			logger.Info("component stopping", "component", c.Name)
			if err := c.Stop(shutdownCtx); err != nil {
				logger.Error("component stop error", "component", c.Name, "error", err)
				return fmt.Errorf("stop %s: %w", c.Name, err)
			}
			return nil
		})
	}
	_ = stopGroup.Wait()

	// Components are expected to return nil on a graceful stop (e.g. translate
	// http.ErrServerClosed → nil). A leftover context.Canceled is also expected.
	if err := g.Wait(); err != nil && !errors.Is(err, context.Canceled) {
		return err
	}
	logger.Info("shutdown complete")
	return nil
}
