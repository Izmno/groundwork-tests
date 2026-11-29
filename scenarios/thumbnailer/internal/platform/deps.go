package platform

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"
	"github.com/nats-io/nats.go"
	"github.com/nats-io/nats.go/jetstream"
)

// Deps are the backing pieces both services share. The names are absolute so
// both services read the same variables.
type Deps struct {
	DatabaseURL string `env:"/DATABASE_URL" conf:"required,secret" desc:"Postgres connection URL"`
	NATSURL     string `env:"/NATS_URL" conf:"required" desc:"NATS server URL (JetStream enabled)"`
	S3Endpoint  string `env:"/S3_ENDPOINT" conf:"required" desc:"S3 endpoint host:port (MinIO)"`
	S3Bucket    string `env:"/S3_BUCKET" default:"thumbnailer" desc:"Bucket for originals and thumbnails"`
	S3AccessKey string `env:"/S3_ACCESS_KEY" conf:"required,secret" desc:"S3 access key"`
	S3SecretKey string `env:"/S3_SECRET_KEY" conf:"required,secret" desc:"S3 secret key"`
	// DependencyWait bounds how long Start waits for each dependency.
	DependencyWait time.Duration `env:"DEPENDENCY_WAIT" default:"60s" desc:"How long Start waits for each dependency to become reachable"`
}

// Stream and subject names.
const (
	Stream     = "THUMBS"
	DLQStream  = "THUMBS_DLQ"
	JobSubject = "thumbs.jobs"
	DLQSubject = "thumbs.dlq"
	Consumer   = "thumb-worker"
)

const schema = `
CREATE TABLE IF NOT EXISTS images (
	id           text PRIMARY KEY,
	status       text NOT NULL,
	reason       text,
	content_type text NOT NULL,
	size_bytes   bigint NOT NULL,
	attempts     int NOT NULL DEFAULT 0,
	completions  int NOT NULL DEFAULT 0,
	created_at   timestamptz NOT NULL DEFAULT now(),
	updated_at   timestamptz NOT NULL DEFAULT now()
)`

// DB is a pgx pool as an app.Service.
type DB struct {
	url       string
	limit     time.Duration
	logger    *slog.Logger
	Pool      *pgxpool.Pool
}

// NewDB returns the Postgres service.
func NewDB(d Deps, logger *slog.Logger) *DB {
	return &DB{url: d.DatabaseURL, limit: d.DependencyWait, logger: logger}
}

func (d *DB) Name() string { return "postgres" }

func (d *DB) Start(ctx context.Context) error {
	cfg, err := pgxpool.ParseConfig(d.url)
	if err != nil {
		// pgx echoes the URL in parse errors; never pass it on.
		return errors.New("postgres: invalid DATABASE_URL")
	}
	cfg.MaxConns = 16
	pool, err := pgxpool.NewWithConfig(context.WithoutCancel(ctx), cfg)
	if err != nil {
		return errors.New("postgres: cannot create pool")
	}
	err = Retry(ctx, d.logger, "postgres", d.limit, func(ctx context.Context) error {
		tx, err := pool.Begin(ctx)
		if err != nil {
			return err
		}
		defer tx.Rollback(ctx)
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(4242)`); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, schema); err != nil {
			return err
		}
		return tx.Commit(ctx)
	})
	if err != nil {
		pool.Close()
		return err
	}
	d.Pool = pool
	return nil
}

func (d *DB) Stop(context.Context) error {
	d.Pool.Close()
	return nil
}

// Ping is a readiness check.
func (d *DB) Ping(ctx context.Context) error { return d.Pool.Ping(ctx) }

// Store is a MinIO client as an app.Service.
type Store struct {
	deps   Deps
	logger *slog.Logger
	Client *minio.Client
	Bucket string
}

// NewStore returns the object storage service.
func NewStore(d Deps, logger *slog.Logger) *Store {
	return &Store{deps: d, logger: logger, Bucket: d.S3Bucket}
}

func (s *Store) Name() string { return "minio" }

func (s *Store) Start(ctx context.Context) error {
	c, err := minio.New(s.deps.S3Endpoint, &minio.Options{
		Creds: credentials.NewStaticV4(s.deps.S3AccessKey, s.deps.S3SecretKey, ""),
	})
	if err != nil {
		return fmt.Errorf("minio: %w", err)
	}
	s.Client = c
	return Retry(ctx, s.logger, "minio", s.deps.DependencyWait, func(ctx context.Context) error {
		ok, err := c.BucketExists(ctx, s.Bucket)
		if err != nil || ok {
			return err
		}
		err = c.MakeBucket(ctx, s.Bucket, minio.MakeBucketOptions{})
		if r := minio.ToErrorResponse(err); r.Code == "BucketAlreadyOwnedByYou" {
			return nil
		}
		return err
	})
}

func (s *Store) Stop(context.Context) error { return nil }

// Ping is a readiness check.
func (s *Store) Ping(ctx context.Context) error {
	_, err := s.Client.BucketExists(ctx, s.Bucket)
	return err
}

// Queue is a NATS connection with JetStream as an app.Service.
type Queue struct {
	url    string
	limit  time.Duration
	logger *slog.Logger
	NC     *nats.Conn
	JS     jetstream.JetStream
}

// NewQueue returns the NATS service.
func NewQueue(d Deps, logger *slog.Logger) *Queue {
	return &Queue{url: d.NATSURL, limit: d.DependencyWait, logger: logger}
}

func (q *Queue) Name() string { return "nats" }

func (q *Queue) Start(ctx context.Context) error {
	err := Retry(ctx, q.logger, "nats", q.limit, func(ctx context.Context) error {
		nc, err := nats.Connect(q.url,
			nats.Name("thumbnailer"),
			nats.Timeout(2*time.Second),
			nats.MaxReconnects(-1),
			nats.ReconnectWait(500*time.Millisecond),
			nats.PingInterval(2*time.Second),
			nats.MaxPingsOutstanding(2),
			nats.DisconnectErrHandler(func(_ *nats.Conn, err error) {
				q.logger.Warn("nats disconnected", "err", err)
			}),
			nats.ReconnectHandler(func(*nats.Conn) { q.logger.Info("nats reconnected") }),
		)
		if err != nil {
			return err
		}
		js, err := jetstream.New(nc)
		if err != nil {
			nc.Close()
			return err
		}
		if err := ensureStreams(ctx, js); err != nil {
			nc.Close()
			return err
		}
		q.NC, q.JS = nc, js
		return nil
	})
	return err
}

func ensureStreams(ctx context.Context, js jetstream.JetStream) error {
	if _, err := js.CreateOrUpdateStream(ctx, jetstream.StreamConfig{
		Name:       Stream,
		Subjects:   []string{JobSubject},
		Retention:  jetstream.WorkQueuePolicy,
		Storage:    jetstream.FileStorage,
		Duplicates: 2 * time.Minute,
	}); err != nil {
		return err
	}
	_, err := js.CreateOrUpdateStream(ctx, jetstream.StreamConfig{
		Name:     DLQStream,
		Subjects: []string{DLQSubject},
		Storage:  jetstream.FileStorage,
	})
	return err
}

func (q *Queue) Stop(ctx context.Context) error {
	err := q.NC.FlushWithContext(ctx)
	q.NC.Close()
	if errors.Is(err, nats.ErrConnectionClosed) {
		err = nil
	}
	return err
}

// Ping is a readiness check: connected and JetStream answers.
func (q *Queue) Ping(ctx context.Context) error {
	if !q.NC.IsConnected() {
		return errors.New(q.NC.Status().String())
	}
	_, err := q.JS.AccountInfo(ctx)
	return err
}
