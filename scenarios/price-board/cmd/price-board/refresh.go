package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math/rand/v2"
	"net/http"
	"net/url"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"github.com/Izmno/groundwork/app"
)

// partnerPage is one page of the partner API.
type partnerPage struct {
	Page       int       `json:"page"`
	TotalPages int       `json:"total_pages"`
	Stations   []Station `json:"stations"`
}

// errUnauthorized is a 401 from the partner: the key is wrong or rotated.
var errUnauthorized = errors.New("partner rejected the API key")

// refresher pulls every page from the partner into Redis on an interval.
// Only one replica refreshes at a time (Redis lock), and within a process
// runs never overlap: a tick that arrives while a run is active is skipped.
type refresher struct {
	cfg     *Config
	store   *store
	key     *rotatingSecret
	client  *http.Client
	logger  *slog.Logger
	metrics *metrics
	// draining reports whether the app has begun shutting down. groundwork
	// cancels service contexts only after the drain delay, so the job polls
	// this between pages to stop at the next page boundary.
	draining func() bool

	trigger chan struct{}
	running atomic.Bool
	page    atomic.Int32
	wg      sync.WaitGroup
}

func newRefresher(cfg *Config, st *store, key *rotatingSecret, logger *slog.Logger, m *metrics, draining func() bool) *refresher {
	return &refresher{
		cfg: cfg, store: st, key: key, logger: logger, metrics: m, draining: draining,
		client:  &http.Client{},
		trigger: make(chan struct{}, 1),
	}
}

// Trigger asks for a run now. It is a no-op when one is already queued.
func (r *refresher) Trigger() {
	select {
	case r.trigger <- struct{}{}:
	default:
	}
}

// Loop is the scheduler, run as an app.RunFunc.
func (r *refresher) Loop(ctx context.Context) error {
	t := time.NewTicker(r.cfg.RefreshInterval)
	defer t.Stop()
	defer r.wg.Wait()
	r.tick(ctx, "start")
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-t.C:
			r.tick(ctx, "interval")
		case <-r.trigger:
			r.tick(ctx, "manual")
		}
	}
}

func (r *refresher) tick(ctx context.Context, reason string) {
	if !r.running.CompareAndSwap(false, true) {
		r.metrics.refreshSkipped.Add(1)
		r.logger.Warn("refresh skipped: previous run still in progress", "reason", reason, "page", r.page.Load())
		return
	}
	r.wg.Add(1)
	go func() {
		defer r.wg.Done()
		defer r.running.Store(false)
		r.runOnce(ctx, reason)
	}()
}

func (r *refresher) runOnce(parent context.Context, reason string) {
	ctx, cancel := context.WithTimeout(parent, r.cfg.RefreshTimeout)
	defer cancel()
	l := &lock{c: r.store.jobs, key: keyRefLock, token: r.cfg.Replica + "/" + strconv.FormatInt(time.Now().UnixNano(), 36), ttl: r.cfg.LockTTL}
	ok, err := l.TryAcquire(ctx)
	if err != nil {
		r.logger.Error("refresh lock: redis error", "err", err)
		r.metrics.refreshRuns("error")
		return
	}
	if !ok {
		r.logger.Info("refresh lock held elsewhere", "holder", l.Holder(ctx), "reason", reason)
		return
	}
	start := time.Now()
	r.logger.Info("refresh started", "reason", reason, "lock", l.token)
	renewCtx, stopRenew := context.WithCancel(ctx)
	renewDone := make(chan struct{})
	go func() {
		defer close(renewDone)
		r.renew(renewCtx, l, cancel)
	}()
	pages, stations, err := r.fetchAll(ctx)
	stopRenew()
	<-renewDone
	released, relErr := l.Release(ctx)
	r.logger.Info("refresh lock released", "released", released, "err", relErr)
	r.page.Store(0)
	dur := time.Since(start).Round(time.Millisecond)
	switch {
	case err == nil:
		if err := r.store.MarkRefreshed(ctx, start); err != nil {
			r.logger.Error("refresh completed but marking it failed", "err", err)
		}
		r.metrics.refreshRuns("ok")
		r.logger.Info("refresh completed", "pages", pages, "stations", stations, "duration", dur.String())
	case errors.Is(err, errShutdown) || parent.Err() != nil:
		r.metrics.refreshRuns("canceled")
		r.logger.Warn("refresh canceled by shutdown", "pages_written", pages, "duration", dur.String())
	default:
		r.metrics.refreshRuns("failed")
		r.logger.Error("refresh failed", "pages_written", pages, "duration", dur.String(), "err", err)
	}
}

// renew extends the lock every TTL/3 and cancels the run if it is lost.
func (r *refresher) renew(ctx context.Context, l *lock, cancelRun context.CancelFunc) {
	t := time.NewTicker(l.ttl / 3)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			ok, err := l.Renew(ctx)
			if err != nil && ctx.Err() == nil {
				r.logger.Warn("refresh lock renewal failed", "err", err)
				continue
			}
			if !ok && ctx.Err() == nil {
				r.logger.Error("refresh lock lost; aborting run")
				cancelRun()
				return
			}
		}
	}
}

var errShutdown = errors.New("shutdown requested")

func (r *refresher) fetchAll(ctx context.Context) (pages, stations int, err error) {
	total := 1
	for p := 1; p <= total; p++ {
		if r.draining() {
			return pages, stations, errShutdown
		}
		if err := ctx.Err(); err != nil {
			return pages, stations, err
		}
		r.page.Store(int32(p))
		pg, err := r.fetchPage(ctx, p)
		if err != nil {
			return pages, stations, fmt.Errorf("page %d: %w", p, err)
		}
		now := time.Now().UTC()
		for i := range pg.Stations {
			pg.Stations[i].FetchedAt = now
		}
		if err := r.store.WritePage(ctx, pg.Stations, r.cfg.DataTTL); err != nil {
			return pages, stations, fmt.Errorf("page %d: write: %w", p, err)
		}
		total = pg.TotalPages
		pages++
		stations += len(pg.Stations)
		r.logger.Info("refresh page written", "page", p, "total_pages", total, "stations", len(pg.Stations))
	}
	return pages, stations, nil
}

// fetchPage gets one page with a per-attempt timeout and exponential
// backoff with jitter. A 401 re-reads the key file once before retrying.
func (r *refresher) fetchPage(ctx context.Context, p int) (*partnerPage, error) {
	backoff := r.cfg.RetryBackoff
	var lastErr error
	reread := false
	for attempt := 1; attempt <= r.cfg.PageAttempts; attempt++ {
		pg, err := r.getPage(ctx, p)
		if err == nil {
			return pg, nil
		}
		lastErr = err
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if errors.Is(err, errUnauthorized) && !reread {
			reread = true
			_, changed, rerr := r.key.Get()
			r.logger.Warn("partner rejected the key; re-read key file", "changed", changed, "err", rerr)
			if changed {
				attempt-- // a rotated key gets a fresh set of attempts
				continue
			}
		}
		r.logger.Warn("partner page attempt failed", "page", p, "attempt", attempt, "err", err)
		if attempt == r.cfg.PageAttempts {
			break
		}
		sleep := backoff/2 + rand.N(backoff)
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(sleep):
		}
		backoff *= 2
	}
	return nil, lastErr
}

func (r *refresher) getPage(ctx context.Context, p int) (*partnerPage, error) {
	ctx, cancel := context.WithTimeout(ctx, r.cfg.PageTimeout)
	defer cancel()
	key, changed, err := r.key.Get()
	if err != nil {
		r.logger.Warn("cannot re-read partner key file; using the previous key", "err", err)
	}
	if changed {
		r.logger.Info("partner key rotated; using the new key")
	}
	u := r.cfg.PartnerURL
	u.Path = "/v1/stations"
	u.RawQuery = url.Values{"page": {strconv.Itoa(p)}}.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+key)
	req.Header.Set("X-Replica", r.cfg.Replica)
	resp, err := r.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	switch {
	case resp.StatusCode == http.StatusUnauthorized:
		return nil, errUnauthorized
	case resp.StatusCode != http.StatusOK:
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 200))
		return nil, fmt.Errorf("partner status %d: %s", resp.StatusCode, b)
	}
	var pg partnerPage
	if err := json.NewDecoder(resp.Body).Decode(&pg); err != nil {
		return nil, fmt.Errorf("decode: %w", err)
	}
	return &pg, nil
}

// refreshJob adapts the refresher to app.Service via RunFunc semantics but
// keeps a handle for the admin endpoints.
func (r *refresher) Service() app.Service { return app.RunFunc("refresh-scheduler", r.Loop) }
