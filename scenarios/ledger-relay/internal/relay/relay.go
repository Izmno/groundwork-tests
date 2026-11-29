// Package relay moves outbox rows to JetStream: lock a batch with
// SELECT ... FOR UPDATE SKIP LOCKED, publish it, wait for every ack, mark
// the rows sent and commit.
package relay

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"sync/atomic"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/nats-io/nats.go"
	"github.com/nats-io/nats.go/jetstream"

	"github.com/Izmno/groundwork-tests/scenarios/ledger-relay/internal/events"
	"github.com/Izmno/groundwork-tests/scenarios/ledger-relay/internal/platform"
)

// Config is the relay part of a config. It is inlined in the relay binary
// (RELAY_*) and nested in the combined binary (LEDGER_RELAY_*).
type Config struct {
	platform.Broker `env:",inline"`

	PollInterval   time.Duration `default:"100ms" desc:"Wait after an empty poll (minimum 10ms)"`
	BatchSize      int           `default:"100" desc:"Rows per batch (1 to 1000)"`
	PublishTimeout time.Duration `default:"5s" desc:"How long a batch waits for broker acks"`
	ShutdownGrace  time.Duration `default:"5s" desc:"How long an in-flight batch may keep going after shutdown begins before it is rolled back"`
	BackoffMax     time.Duration `default:"5s" desc:"Longest wait between failed batches"`
}

// Validate rejects a poll interval below 10ms and a batch size outside
// 1..1000. conf does not say which variable a Validate error belongs to,
// so the messages name the relay binary's variables themselves.
func (c Config) Validate() error {
	var errs []error
	if c.PollInterval < 10*time.Millisecond {
		errs = append(errs, fmt.Errorf("RELAY_POLL_INTERVAL: poll interval %s is below the 10ms minimum", c.PollInterval))
	}
	if c.BatchSize < 1 || c.BatchSize > 1000 {
		errs = append(errs, fmt.Errorf("RELAY_BATCH_SIZE: batch size %d is outside 1..1000", c.BatchSize))
	}
	return errors.Join(errs...)
}

// Producer is the JetStream publisher. Close waits for outstanding publish
// acks (bounded by the publish timeout) and then closes the connection.
type Producer struct {
	NC     *nats.Conn
	JS     jetstream.JetStream
	Logger *slog.Logger
}

// NewProducer wraps an open connection.
func NewProducer(nc *nats.Conn, publishTimeout time.Duration, logger *slog.Logger) (*Producer, error) {
	js, err := jetstream.New(nc, jetstream.WithPublishAsyncTimeout(publishTimeout), jetstream.WithPublishAsyncMaxPending(4096))
	if err != nil {
		return nil, err
	}
	return &Producer{NC: nc, JS: js, Logger: logger}, nil
}

// Close flushes and closes. It cannot see a stop deadline: app.FromCloser
// calls it without one.
func (p *Producer) Close() error {
	p.Logger.Info("producer flushing", "pending_acks", p.JS.PublishAsyncPending())
	<-p.JS.PublishAsyncComplete()
	p.NC.Close()
	p.Logger.Info("producer closed")
	return nil
}

// EnsureStream creates or updates the LEDGER stream.
func EnsureStream(ctx context.Context, js jetstream.JetStream) error {
	_, err := js.CreateOrUpdateStream(ctx, jetstream.StreamConfig{
		Name:     events.Stream,
		Subjects: []string{events.Subjects},
		Storage:  jetstream.FileStorage,
		MaxAge:   7 * 24 * time.Hour,
	})
	return err
}

// Relay is the polling loop, run with app.RunFunc.
type Relay struct {
	Cfg      Config
	DB       *pgxpool.Pool
	Producer *Producer
	Logger   *slog.Logger

	// Debug: freeze after the next publish, before marking rows sent.
	crashArmed atomic.Bool

	batches, published, failed atomic.Int64
}

// Run polls until ctx is canceled. A batch that is in flight when shutdown
// begins gets ShutdownGrace to finish; if it fails, Run returns an error so
// the process should exit non-zero.
func (r *Relay) Run(ctx context.Context) error {
	flap := platform.NewFlapper(r.Logger, "relay batches failing", "relay batches succeeding again")
	bo := platform.Backoff{Min: 100 * time.Millisecond, Max: r.Cfg.BackoffMax}
	streamOK := false
	for {
		if ctx.Err() != nil {
			r.Logger.Info("relay loop stopped between batches")
			return nil
		}
		if !streamOK {
			sctx, cancel := context.WithTimeout(ctx, r.Cfg.PublishTimeout)
			err := EnsureStream(sctx, r.Producer.JS)
			cancel()
			if err != nil {
				r.failed.Add(1)
				flap.Fail(fmt.Errorf("ensure stream: %w", err))
				platform.Sleep(ctx, bo.Next())
				continue
			}
			streamOK = true
		}
		n, err := r.batch(ctx)
		if ctx.Err() != nil {
			// Shutdown began while the batch was in flight.
			if err != nil {
				r.Logger.Error("relay: in-flight batch failed during shutdown", "err", err.Error())
				return fmt.Errorf("relay: in-flight batch failed during shutdown: %w", err)
			}
			if n > 0 {
				r.Logger.Info("relay: in-flight batch completed during shutdown", "rows", n)
			} else {
				r.Logger.Info("relay loop stopped between batches")
			}
			return nil
		}
		if err != nil {
			r.failed.Add(1)
			flap.Fail(err)
			platform.Sleep(ctx, bo.Next())
			continue
		}
		flap.OK()
		bo.Reset()
		if n == 0 {
			platform.Sleep(ctx, r.Cfg.PollInterval)
		}
	}
}

type row struct {
	id                  int64
	eventID, card, kind string
	payload             []byte
}

// batch relays at most BatchSize rows. Only the oldest unsent row of each
// card is eligible, so two replicas never publish one card's events out of
// order.
func (r *Relay) batch(runCtx context.Context) (int, error) {
	// The batch must not be torn down the instant shutdown begins: it gets
	// its own context, canceled ShutdownGrace after runCtx.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(runCtx), r.Cfg.PublishTimeout+5*time.Second)
	defer cancel()
	stop := context.AfterFunc(runCtx, func() {
		t := time.NewTimer(r.Cfg.ShutdownGrace)
		defer t.Stop()
		select {
		case <-t.C:
			cancel()
		case <-ctx.Done():
		}
	})
	defer stop()

	tx, err := r.DB.Begin(ctx)
	if err != nil {
		return 0, fmt.Errorf("begin: %w", err)
	}
	defer tx.Rollback(context.WithoutCancel(ctx))
	rows, err := tx.Query(ctx, `
		SELECT o.id, o.event_id::text, o.card_id, o.type, o.payload::text
		FROM outbox o
		WHERE o.sent_at IS NULL
		  AND NOT EXISTS (SELECT 1 FROM outbox p WHERE p.card_id = o.card_id AND p.sent_at IS NULL AND p.id < o.id)
		ORDER BY o.id
		LIMIT $1
		FOR UPDATE SKIP LOCKED`, r.Cfg.BatchSize)
	if err != nil {
		return 0, fmt.Errorf("select: %w", err)
	}
	var batch []row
	for rows.Next() {
		var x row
		var payload string
		if err := rows.Scan(&x.id, &x.eventID, &x.card, &x.kind, &payload); err != nil {
			rows.Close()
			return 0, fmt.Errorf("scan: %w", err)
		}
		x.payload = []byte(payload)
		batch = append(batch, x)
	}
	if err := rows.Err(); err != nil {
		return 0, fmt.Errorf("select: %w", err)
	}
	if len(batch) == 0 {
		return 0, tx.Commit(ctx)
	}
	r.batches.Add(1)

	futures := make([]jetstream.PubAckFuture, 0, len(batch))
	ids := make([]int64, 0, len(batch))
	for _, x := range batch {
		data, _ := jsonMarshal(events.Envelope{OutboxID: x.id, EventID: x.eventID, Type: x.kind, CardID: x.card, Payload: x.payload})
		f, err := r.Producer.JS.PublishMsgAsync(&nats.Msg{Subject: events.SubjectPrefix + x.card, Data: data})
		if err != nil {
			return 0, fmt.Errorf("publish: %w", err)
		}
		futures = append(futures, f)
		ids = append(ids, x.id)
	}
	for _, f := range futures {
		select {
		case <-f.Ok():
		case err := <-f.Err():
			return 0, fmt.Errorf("publish ack: %w", err)
		case <-ctx.Done():
			return 0, fmt.Errorf("publish ack: %w", ctx.Err())
		}
	}
	r.published.Add(int64(len(batch)))

	if r.crashArmed.Load() {
		r.Logger.Warn("debug: batch published, freezing before marking it sent", "rows", len(batch))
		select {} // wait for SIGKILL
	}

	if _, err := tx.Exec(ctx, `UPDATE outbox SET sent_at = now() WHERE id = ANY($1)`, ids); err != nil {
		return 0, fmt.Errorf("mark sent: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return 0, fmt.Errorf("commit: %w", err)
	}
	return len(batch), nil
}

// Stats serves GET /stats.
func (r *Relay) Stats(w http.ResponseWriter, _ *http.Request) {
	platform.JSON(w, http.StatusOK, map[string]int64{
		"batches": r.batches.Load(), "published": r.published.Load(), "failed_batches": r.failed.Load(),
	})
}

// ArmCrash serves POST /debug/crash-after-publish (only mounted with
// DEBUG_FAULTS).
func (r *Relay) ArmCrash(w http.ResponseWriter, _ *http.Request) {
	r.crashArmed.Store(true)
	w.WriteHeader(http.StatusAccepted)
}
