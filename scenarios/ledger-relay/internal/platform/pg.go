package platform

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// PG is a pgx pool as an app.Service. Start opens the pool and waits for
// the database (retrying until ConnectTimeout or ctx ends). Stop closes the
// pool, bounded by the stop context because pgxpool.Close has none.
type PG struct {
	name           string
	dsn            string
	maxConns       int32
	connectTimeout time.Duration
	logger         *slog.Logger

	Pool *pgxpool.Pool
}

// NewPG returns an unopened pool service.
func NewPG(name, dsn string, maxConns int, connectTimeout time.Duration, logger *slog.Logger) *PG {
	return &PG{name: name, dsn: dsn, maxConns: int32(maxConns), connectTimeout: connectTimeout, logger: logger}
}

func (p *PG) Name() string { return p.name }

func (p *PG) Start(ctx context.Context) error {
	cfg, err := pgxpool.ParseConfig(p.dsn)
	if err != nil {
		// pgx's parse errors can quote the DSN; never pass them on.
		return fmt.Errorf("%s: invalid DSN", p.name)
	}
	if p.maxConns > 0 {
		cfg.MaxConns = p.maxConns
	}
	cfg.ConnConfig.ConnectTimeout = 3 * time.Second
	pool, err := pgxpool.NewWithConfig(context.WithoutCancel(ctx), cfg)
	if err != nil {
		return fmt.Errorf("%s: %w", p.name, err)
	}
	cctx, cancel := context.WithTimeout(ctx, p.connectTimeout)
	defer cancel()
	err = Retry(cctx, 200*time.Millisecond, 2*time.Second, func(ctx context.Context) error {
		pctx, cancel := context.WithTimeout(ctx, 3*time.Second)
		defer cancel()
		return pool.Ping(pctx)
	}, NewStateLogger(p.logger, p.name+" not reachable yet", p.name+" reachable"))
	if err != nil {
		pool.Close()
		return fmt.Errorf("%s: %w", p.name, err)
	}
	p.Pool = pool
	return nil
}

func (p *PG) Stop(ctx context.Context) error {
	done := make(chan struct{})
	go func() {
		p.Pool.Close()
		close(done)
	}()
	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return fmt.Errorf("%s: close abandoned: %w", p.name, ctx.Err())
	}
}

// Ping is a readiness check.
func (p *PG) Ping(ctx context.Context) error {
	if p.Pool == nil {
		return fmt.Errorf("not open")
	}
	return p.Pool.Ping(ctx)
}
