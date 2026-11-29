package main

// Non-business plumbing: HTTP server adapter, rate-limited error logging,
// a hand-written metrics endpoint and the freshness tracker. Everything in
// this file is counted in the extra-code ledger.

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"net"
	"net/http"
	"sort"
	"sync"
	"sync/atomic"
	"time"

	"github.com/Izmno/groundwork/app"
)

// ---- HTTP server adapter ----

type httpServer struct {
	name    string
	addr    string
	handler http.Handler
	logger  *slog.Logger
	srv     *http.Server
}

func (s *httpServer) Name() string { return s.name }

func (s *httpServer) Start(ctx context.Context) error {
	ln, err := net.Listen("tcp", s.addr)
	if err != nil {
		return err
	}
	s.srv = &http.Server{
		Handler:           s.handler,
		ReadHeaderTimeout: 5 * time.Second,
		IdleTimeout:       60 * time.Second,
		ErrorLog:          slog.NewLogLogger(s.logger.Handler(), slog.LevelError),
		BaseContext:       func(net.Listener) context.Context { return context.WithoutCancel(ctx) },
	}
	go func() {
		if err := s.srv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			app.Fail(ctx, err)
		}
	}()
	return nil
}

func (s *httpServer) Stop(ctx context.Context) error { return s.srv.Shutdown(ctx) }

// ---- rate-limited error logger ----

// rateLimitedLogger logs an error kind at most once per interval and
// reports how many were suppressed in between.
type rateLimitedLogger struct {
	logger   *slog.Logger
	interval time.Duration
	mu       sync.Mutex
	last     map[string]time.Time
	dropped  map[string]int
}

func newRateLimitedLogger(l *slog.Logger, every time.Duration) *rateLimitedLogger {
	return &rateLimitedLogger{logger: l, interval: every, last: map[string]time.Time{}, dropped: map[string]int{}}
}

func (r *rateLimitedLogger) Error(kind, msg string, args ...any) {
	r.mu.Lock()
	now := time.Now()
	if now.Sub(r.last[kind]) < r.interval {
		r.dropped[kind]++
		r.mu.Unlock()
		return
	}
	n := r.dropped[kind]
	r.last[kind], r.dropped[kind] = now, 0
	r.mu.Unlock()
	r.logger.Error(msg, append(args, "kind", kind, "suppressed", n)...)
}

// ---- metrics ----

type metrics struct {
	dataAge        func() float64
	refreshSkipped atomic.Int64
	redisErrors    atomic.Int64
	mu             sync.Mutex
	runs           map[string]int64
	sources        map[string]*atomic.Int64
}

func newMetrics() *metrics {
	m := &metrics{runs: map[string]int64{}, sources: map[string]*atomic.Int64{}}
	for _, s := range []string{"redis", "lru", "miss", "none"} {
		m.sources[s] = new(atomic.Int64)
	}
	return m
}

func (m *metrics) refreshRuns(result string) {
	m.mu.Lock()
	m.runs[result]++
	m.mu.Unlock()
}

func (m *metrics) served(source string) { m.sources[source].Add(1) }

func (m *metrics) ServeHTTP(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/plain; version=0.0.4")
	age := m.dataAge()
	ageStr := fmt.Sprintf("%.0f", age)
	if math.IsInf(age, 1) {
		ageStr = "+Inf"
	}
	fmt.Fprintf(w, "# HELP price_data_age_seconds Seconds since the last complete refresh.\n# TYPE price_data_age_seconds gauge\nprice_data_age_seconds %s\n", ageStr)
	fmt.Fprintf(w, "# TYPE price_refresh_skipped_total counter\nprice_refresh_skipped_total %d\n", m.refreshSkipped.Load())
	fmt.Fprintf(w, "# TYPE price_redis_errors_total counter\nprice_redis_errors_total %d\n", m.redisErrors.Load())
	m.mu.Lock()
	keys := make([]string, 0, len(m.runs))
	for k := range m.runs {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	fmt.Fprintf(w, "# TYPE price_refresh_runs_total counter\n")
	for _, k := range keys {
		fmt.Fprintf(w, "price_refresh_runs_total{result=%q} %d\n", k, m.runs[k])
	}
	m.mu.Unlock()
	fmt.Fprintf(w, "# TYPE price_requests_total counter\n")
	for _, s := range []string{"redis", "lru", "miss", "none"} {
		fmt.Fprintf(w, "price_requests_total{source=%q} %d\n", s, m.sources[s].Load())
	}
}

// ---- freshness tracker ----

// freshness polls the time of the last complete refresh so the age gauge
// keeps growing even while Redis is down.
type freshness struct {
	store  *store
	last   atomic.Int64 // unix seconds; 0 = unknown
	errLog *rateLimitedLogger
}

func (f *freshness) Age() float64 {
	l := f.last.Load()
	if l == 0 {
		return math.Inf(1)
	}
	return time.Since(time.Unix(l, 0)).Seconds()
}

func (f *freshness) Loop(ctx context.Context) error {
	t := time.NewTicker(2 * time.Second)
	defer t.Stop()
	for {
		qctx, cancel := context.WithTimeout(ctx, time.Second)
		at, err := f.store.RefreshedAt(qctx)
		cancel()
		if err != nil && ctx.Err() == nil {
			f.errLog.Error("freshness", "cannot read refresh time", "err", err)
		} else if !at.IsZero() {
			f.last.Store(at.Unix())
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-t.C:
		}
	}
}
