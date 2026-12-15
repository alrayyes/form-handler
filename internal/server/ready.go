// SPDX-License-Identifier: GPL-3.0-or-later

package server

import (
	"context"
	"fmt"
	"net/http"
	"sync"
	"sync/atomic"
	"time"
)

const (
	// probeTimeout is how long /readyz waits on the mail servers. It sits under
	// the timeout an orchestrator gives its probe (the README's compose snippet
	// uses five seconds), so it gets an answer instead of timing out on us.
	probeTimeout = 2 * time.Second

	// probeTTL is how long one answer is reused. An orchestrator polling every
	// few seconds, plus anybody curling it, would otherwise open a mail
	// connection per request.
	probeTTL = 5 * time.Second
)

// checker is what readiness asks of a mail adapter. It is optional: an adapter
// without it is assumed to be fine, which keeps a new provider from having to
// implement it before it can ship.
type checker interface {
	Check(ctx context.Context) error
}

// Service is the built handler plus the one thing a caller may do to it while
// it runs.
type Service struct {
	handler http.Handler
	ready   *readiness
}

// Handler serves every route.
func (s *Service) Handler() http.Handler { return s.handler }

// Drain makes /readyz answer 503 from now on. Everything else keeps being
// served, because the point is to let a load balancer notice and stop sending
// traffic before the listener closes.
func (s *Service) Drain() { s.ready.draining.Store(true) }

// Stop drains, waits delay with the listener still open, then shuts srv down,
// giving requests in flight up to grace to finish. The wait is what lets a
// load balancer that polls /readyz notice before connections start being
// refused.
func (s *Service) Stop(srv *http.Server, delay, grace time.Duration) error {
	s.Drain()
	time.Sleep(delay)

	ctx, cancel := context.WithTimeout(context.Background(), grace)
	defer cancel()

	if err := srv.Shutdown(ctx); err != nil {
		return fmt.Errorf("shutdown: %w", err)
	}

	return nil
}

type readiness struct {
	checkers []checker
	draining atomic.Bool

	mu      sync.Mutex
	checked time.Time
	err     error
}

func (r *readiness) serve(w http.ResponseWriter, req *http.Request) {
	if r.draining.Load() || r.probe(req.Context()) != nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"status": "unavailable"})

		return
	}

	writeJSON(w, http.StatusOK, map[string]string{"status": "ready"})
}

// probe checks every mail dependency, or returns the answer from the last few
// seconds. The lock is held across the check on purpose: concurrent requests
// then wait for one probe rather than each starting their own.
func (r *readiness) probe(ctx context.Context) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	if !r.checked.IsZero() && time.Since(r.checked) < probeTTL {
		return r.err
	}

	// Cut loose from the request: the answer is shared and cached, so a caller
	// who hangs up mid-probe must not turn it into a failure for everyone else
	// for the next few seconds.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), probeTimeout)
	defer cancel()

	errs := make(chan error, len(r.checkers))
	for _, c := range r.checkers {
		go func() { errs <- c.Check(ctx) }()
	}

	r.err = nil
	for range r.checkers {
		// Select on the deadline too, so a Check that ignores its context
		// can't hold every waiting request past the timeout.
		select {
		case err := <-errs:
			if err != nil && r.err == nil {
				r.err = err
			}
		case <-ctx.Done():
			r.err = ctx.Err()
		}

		if r.err != nil {
			break
		}
	}
	r.checked = time.Now()

	return r.err
}
