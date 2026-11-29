package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync/atomic"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// database is the Postgres pool as an app.Service. Start retries an
// unreachable database with backoff for DBConnectRetry.
type database struct {
	cfg    Config
	logger *slog.Logger
	pool   atomic.Pointer[pgxpool.Pool]
}

var errNoPool = errors.New("database pool not started")

func (d *database) Name() string { return "postgres" }

func (d *database) Start(ctx context.Context) error {
	pcfg, err := pgxpool.ParseConfig(d.cfg.DBURL)
	if err != nil {
		// pgx's parse error can quote the URL; do not wrap it.
		return errors.New("PARCEL_DB_URL is not a valid Postgres URL")
	}
	pcfg.MaxConns = d.cfg.DBMaxConns
	pcfg.ConnConfig.ConnectTimeout = d.cfg.DBConnectTimeout
	pool, err := pgxpool.NewWithConfig(context.WithoutCancel(ctx), pcfg)
	if err != nil {
		return fmt.Errorf("create pool: %w", err)
	}

	deadline := time.Now().Add(d.cfg.DBConnectRetry)
	backoff := 250 * time.Millisecond
	for attempt := 1; ; attempt++ {
		pctx, cancel := context.WithTimeout(ctx, d.cfg.DBConnectTimeout)
		err = pool.Ping(pctx)
		cancel()
		if err == nil {
			if attempt > 1 {
				d.logger.Info("database reachable", "attempt", attempt)
			}
			d.pool.Store(pool)
			return nil
		}
		if time.Now().Add(backoff).After(deadline) {
			pool.Close()
			return fmt.Errorf("database unreachable after %d attempts over %s: %w", attempt, d.cfg.DBConnectRetry, err)
		}
		d.logger.Warn("database unreachable, retrying", "attempt", attempt, "retry_in", backoff.String(), "err", err)
		select {
		case <-ctx.Done():
			pool.Close()
			return ctx.Err()
		case <-time.After(backoff):
		}
		backoff = min(backoff*2, 5*time.Second)
	}
}

func (d *database) Stop(ctx context.Context) error {
	pool := d.pool.Load()
	if pool == nil {
		return nil
	}
	// pgxpool.Close blocks until every acquired connection is released and
	// takes no context, so run it on a goroutine to honour the stop deadline.
	done := make(chan struct{})
	go func() {
		pool.Close()
		close(done)
	}()
	select {
	case <-done:
		return nil
	case <-ctx.Done():
		st := pool.Stat()
		return fmt.Errorf("pool close: %d connections still acquired: %w", st.AcquiredConns(), ctx.Err())
	}
}

// Pool returns the pool or errNoPool before Start succeeded.
func (d *database) Pool() (*pgxpool.Pool, error) {
	pool := d.pool.Load()
	if pool == nil {
		return nil, errNoPool
	}
	return pool, nil
}

// migrations creates the schema. It is a service, not a BeforeStart hook,
// because hooks run before any service and the pool is a service.
type migrations struct {
	db     *database
	logger *slog.Logger
}

func (m *migrations) Name() string { return "migrations" }

const schema = `
CREATE TABLE IF NOT EXISTS parcels (
	id           bigserial PRIMARY KEY,
	code         text NOT NULL UNIQUE,
	sender       text NOT NULL,
	recipient    text NOT NULL,
	weight_g     integer NOT NULL CHECK (weight_g BETWEEN 1 AND 30000),
	postcode     char(4) NOT NULL,
	status       text NOT NULL DEFAULT 'registered',
	created_at   timestamptz NOT NULL DEFAULT now(),
	delivered_at timestamptz
);
CREATE INDEX IF NOT EXISTS parcels_delivered_at ON parcels (delivered_at, id) WHERE status = 'delivered';
CREATE TABLE IF NOT EXISTS scans (
	id         bigserial PRIMARY KEY,
	parcel_id  bigint NOT NULL REFERENCES parcels (id),
	depot      text NOT NULL,
	status     text NOT NULL,
	scanned_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS scans_parcel ON scans (parcel_id, id);
CREATE MATERIALIZED VIEW IF NOT EXISTS daily_counts AS
	SELECT date_trunc('day', created_at)::date AS day, status, count(*) AS parcels
	FROM parcels GROUP BY 1, 2;
`

func (m *migrations) Start(ctx context.Context) error {
	pool, err := m.db.Pool()
	if err != nil {
		return err
	}
	// Concurrent starts (several replicas) serialize on an advisory lock.
	conn, err := pool.Acquire(ctx)
	if err != nil {
		return fmt.Errorf("migrations: %w", err)
	}
	defer conn.Release()
	if _, err := conn.Exec(ctx, `SELECT pg_advisory_lock(7271)`); err != nil {
		return fmt.Errorf("migrations: lock: %w", err)
	}
	defer conn.Exec(context.WithoutCancel(ctx), `SELECT pg_advisory_unlock(7271)`)
	if _, err := conn.Exec(ctx, schema); err != nil {
		return fmt.Errorf("migrations: %w", err)
	}
	m.logger.Info("migrations applied")
	return nil
}

func (m *migrations) Stop(context.Context) error { return nil }

// refreshLoop refreshes the daily counts view every RefreshInterval. A
// failed refresh is logged and retried on the next tick; it does not stop
// the app.
func (d *database) refreshLoop(ctx context.Context) error {
	t := time.NewTicker(d.cfg.RefreshInterval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-t.C:
		}
		pool, err := d.Pool()
		if err != nil {
			continue
		}
		rctx, cancel := context.WithTimeout(ctx, d.cfg.RefreshInterval/2)
		start := time.Now()
		_, err = pool.Exec(rctx, `REFRESH MATERIALIZED VIEW daily_counts`)
		cancel()
		if err != nil && ctx.Err() == nil {
			d.logger.Warn("daily counts refresh failed", "err", err)
			continue
		}
		d.logger.Debug("daily counts refreshed", "took", time.Since(start).String())
	}
}
