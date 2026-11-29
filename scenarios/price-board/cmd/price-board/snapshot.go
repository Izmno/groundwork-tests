package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"sync/atomic"
	"time"

	"github.com/Izmno/groundwork/app"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// pgService owns the Postgres pool. Postgres is only needed by the nightly
// snapshot, so an unreachable database at start is a warning, not a failure.
type pgService struct {
	dsn  string
	pool *pgxpool.Pool
}

func (*pgService) Name() string { return "postgres" }

func (p *pgService) Start(ctx context.Context) error {
	pool, err := pgxpool.New(ctx, p.dsn)
	if err != nil {
		// pgx parse errors can quote the DSN; never pass them on verbatim.
		return errors.New("postgres: invalid PRICE_POSTGRES_DSN")
	}
	p.pool = pool
	pctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	if err := pool.Ping(pctx); err != nil {
		app.Logger(ctx).Warn("postgres not reachable at start; the snapshot job will retry when it runs", "err", err)
	}
	return nil
}

func (p *pgService) Stop(context.Context) error {
	if p.pool != nil {
		p.pool.Close()
	}
	return nil
}

// snapshotter writes the daily snapshot at SnapshotAt in TZ, or on demand.
type snapshotter struct {
	cfg     *Config
	store   *store
	pg      *pgService
	logger  *slog.Logger
	trigger chan chan error
	running atomic.Bool
}

// Loop is the nightly scheduler, run as an app.RunFunc.
func (s *snapshotter) Loop(ctx context.Context) error {
	for {
		next := s.cfg.SnapshotAt.Next(time.Now(), s.cfg.TZ)
		s.logger.Info("snapshot scheduled", "at", next.Format(time.RFC3339))
		timer := time.NewTimer(time.Until(next))
		select {
		case <-ctx.Done():
			timer.Stop()
			return ctx.Err()
		case <-timer.C:
			_ = s.run(ctx, "schedule")
		case done := <-s.trigger:
			timer.Stop()
			done <- s.run(ctx, "manual")
		}
	}
}

// Trigger runs a snapshot on the scheduler goroutine and waits for it.
func (s *snapshotter) Trigger(ctx context.Context) error {
	done := make(chan error, 1)
	select {
	case s.trigger <- done:
	case <-ctx.Done():
		return ctx.Err()
	}
	select {
	case err := <-done:
		return err
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (s *snapshotter) run(ctx context.Context, reason string) error {
	s.running.Store(true)
	defer s.running.Store(false)
	l := &lock{c: s.store.jobs, key: keySnapLock, token: s.cfg.Replica + "/" + strconv.FormatInt(time.Now().UnixNano(), 36), ttl: 5 * time.Minute}
	ok, err := l.TryAcquire(ctx)
	if err != nil {
		s.logger.Error("snapshot lock: redis error", "err", err)
		return err
	}
	if !ok {
		s.logger.Info("snapshot lock held elsewhere", "holder", l.Holder(ctx))
		return errors.New("snapshot already running on another replica")
	}
	defer l.Release(ctx)
	start := time.Now()
	local := start.In(s.cfg.TZ)
	day := time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, time.UTC)
	stations, err := s.store.AllStations(ctx)
	if err != nil {
		s.logger.Error("snapshot failed: read redis", "err", err)
		return err
	}
	if err := s.write(ctx, day, stations); err != nil {
		s.logger.Error("snapshot failed: write postgres", "err", err)
		return err
	}
	s.logger.Info("snapshot written", "reason", reason, "day", day.Format(time.DateOnly), "stations", len(stations), "duration", time.Since(start).Round(time.Millisecond).String())
	return nil
}

func (s *snapshotter) write(ctx context.Context, day time.Time, stations []Station) error {
	tx, err := s.pg.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, `DELETE FROM price_snapshots WHERE day = $1`, day); err != nil {
		return err
	}
	rows := make([][]any, 0, len(stations))
	for _, st := range stations {
		b, err := json.Marshal(st)
		if err != nil {
			return err
		}
		rows = append(rows, []any{day, st.ID, string(b)})
	}
	n, err := tx.CopyFrom(ctx, pgx.Identifier{"price_snapshots"}, []string{"day", "station_id", "data"}, pgx.CopyFromRows(rows))
	if err != nil {
		return err
	}
	if int(n) != len(rows) {
		return fmt.Errorf("copied %d of %d rows", n, len(rows))
	}
	return tx.Commit(ctx)
}
