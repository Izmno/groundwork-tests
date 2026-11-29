// Package relay moves outbox rows to the broker: lock a batch with
// SELECT ... FOR UPDATE SKIP LOCKED, publish it, mark it sent, commit.
package relay

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync/atomic"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/nats-io/nats.go"
	"github.com/nats-io/nats.go/jetstream"

	"github.com/Izmno/groundwork-tests/scenarios/ledger-relay/internal/platform"
)

// Config is the relay loop configuration. It is embedded inline in the
// relay binary's config (RELAY_*) and nested in the combined binary's
// (LEDGER_RELAY_*).
type Config struct {
	platform.Broker `env:",inline"`

	BatchSize      int           `default:"100" desc:"Outbox rows per batch (1 to 1000)"`
	PollInterval   time.Duration `default:"100ms" desc:"Wait between polls when the outbox is drained (at least 10ms)"`
	PublishTimeout time.Duration `default:"5s" desc:"How long a batch waits for broker acks"`
	FinishTimeout  time.Duration `default:"5s" desc:"During shutdown, how long the in-flight batch may still take before it is rolled back"`
	BackoffMin     time.Duration `default:"100ms" desc:"First retry wait after a failed batch"`
	BackoffMax     time.Duration `default:"5s" desc:"Longest retry wait after failed batches"`
}

// Validate rejects settings the relay cannot run with.
func (c Config) Validate() error {
	var errs []error
	if c.BatchSize < 1 || c.BatchSize > 1000 {
		errs = append(errs, fmt.Errorf("batch size %d is outside 1..1000", c.BatchSize))
	}
	if c.PollInterval < 10*time.Millisecond {
		errs = append(errs, fmt.Errorf("poll interval %s is below 10ms", c.PollInterval))
	}
	return errors.Join(errs...)
}

// Stats are exposed on the admin port.
type Stats struct {
	Batches, Published, Marked, FailedBatches, Empty atomic.Int64
}

// Relay is the loop. Run it with app.RunFunc.
type Relay struct {
	Cfg    Config
	Pool   func() *pgxpool.Pool
	JS     jetstream.JetStream
	Logger *slog.Logger
	Stats  Stats

	crashArmed atomic.Bool
	state      *platform.StateLogger
	streamOK   bool
}

// ArmCrashAfterPublish makes the next batch freeze after the broker acked
// it and before the outbox rows are marked sent, so the harness can SIGKILL
// the container at exactly that point. (The process cannot SIGKILL itself:
// it is PID 1 in its container, and the kernel ignores signals that PID 1
// sends itself without a handler.)
func (r *Relay) ArmCrashAfterPublish() { r.crashArmed.Store(true) }

// Failing reports whether the last batch failed.
func (r *Relay) Failing() bool { return r.state != nil && r.state.Failing() }

// Run polls until ctx is canceled. A batch in flight when ctx is canceled
// still completes (up to FinishTimeout); if it cannot, Run returns an error
// so the failure is visible.
func (r *Relay) Run(ctx context.Context) error {
	r.state = platform.NewStateLogger(r.Logger, "relay batches failing", "relay batches succeeding again")
	b := platform.Backoff{Min: r.Cfg.BackoffMin, Max: r.Cfg.BackoffMax}
	for {
		if ctx.Err() != nil {
			r.Logger.Info("relay loop stopped between batches")
			return nil
		}
		n, err := r.batch(ctx)
		if err != nil {
			r.Stats.FailedBatches.Add(1)
			if ctx.Err() != nil {
				r.Logger.Error("relay: in-flight batch failed during shutdown", "err", err)
				return fmt.Errorf("relay: in-flight batch failed during shutdown: %w", err)
			}
			r.state.Failed(err)
			platform.Sleep(ctx, b.Next())
			continue
		}
		r.state.OK()
		b.Reset()
		if ctx.Err() != nil {
			r.Logger.Info("relay: in-flight batch completed during shutdown", "rows", n)
			return nil
		}
		if n < r.Cfg.BatchSize {
			platform.Sleep(ctx, r.Cfg.PollInterval)
		}
	}
}

type row struct {
	id      int64
	eventID string
	cardID  string
	typ     string
	payload []byte
}

// batch locks, publishes and marks one batch. Only the oldest unsent row of
// each card is eligible, so a card's events are never in flight on two
// replicas at once and per-card order survives retries and crashes.
func (r *Relay) batch(ctx context.Context) (int, error) {
	bctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), r.Cfg.PublishTimeout+5*time.Second)
	defer cancel()
	stop := context.AfterFunc(ctx, func() {
		t := time.AfterFunc(r.Cfg.FinishTimeout, cancel)
		context.AfterFunc(bctx, func() { t.Stop() })
	})
	defer stop()

	if !r.streamOK {
		if _, err := r.JS.CreateOrUpdateStream(bctx, platform.StreamConfig(r.Cfg.Broker)); err != nil {
			return 0, fmt.Errorf("ensure stream: %w", err)
		}
		r.streamOK = true
	}

	pool := r.Pool()
	if pool == nil {
		return 0, errors.New("ledger pool not open")
	}
	tx, err := pool.Begin(bctx)
	if err != nil {
		return 0, fmt.Errorf("begin: %w", err)
	}
	defer tx.Rollback(context.WithoutCancel(bctx)) //nolint:errcheck // no-op after commit
	rows, err := tx.Query(bctx, `
		SELECT o.id, o.event_id::text, o.card_id, o.type, o.payload::text
		FROM outbox o
		WHERE o.sent_at IS NULL
		  AND NOT EXISTS (
		    SELECT 1 FROM outbox p
		    WHERE p.card_id = o.card_id AND p.sent_at IS NULL AND p.id < o.id)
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
		if err := rows.Scan(&x.id, &x.eventID, &x.cardID, &x.typ, &payload); err != nil {
			rows.Close()
			return 0, fmt.Errorf("scan: %w", err)
		}
		x.payload = []byte(payload)
		batch = append(batch, x)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, fmt.Errorf("select: %w", err)
	}
	if len(batch) == 0 {
		r.Stats.Empty.Add(1)
		return 0, tx.Commit(bctx)
	}

	futures := make([]jetstream.PubAckFuture, 0, len(batch))
	for _, x := range batch {
		msg := &nats.Msg{Subject: r.Cfg.Subject + "." + x.cardID, Data: x.payload, Header: nats.Header{}}
		msg.Header.Set("Event-Id", x.eventID)
		msg.Header.Set("Outbox-Id", fmt.Sprint(x.id))
		msg.Header.Set("Event-Type", x.typ)
		f, err := r.JS.PublishMsgAsync(msg)
		if err != nil {
			return 0, fmt.Errorf("publish: %w", err)
		}
		futures = append(futures, f)
	}
	for _, f := range futures {
		select {
		case <-f.Ok():
		case err := <-f.Err():
			return 0, fmt.Errorf("publish ack: %w", err)
		case <-bctx.Done():
			return 0, fmt.Errorf("publish ack: %w", bctx.Err())
		}
	}
	r.Stats.Published.Add(int64(len(batch)))

	if r.crashArmed.Load() {
		r.Logger.Warn("debug: batch published, freezing before marking it sent", "rows", len(batch), "first_outbox_id", batch[0].id)
		select {}
	}

	ids := make([]int64, len(batch))
	for i, x := range batch {
		ids[i] = x.id
	}
	if _, err := tx.Exec(bctx, `UPDATE outbox SET sent_at = now() WHERE id = ANY($1)`, ids); err != nil {
		return 0, fmt.Errorf("mark sent: %w", err)
	}
	if err := tx.Commit(bctx); err != nil {
		return 0, fmt.Errorf("commit: %w", err)
	}
	r.Stats.Batches.Add(1)
	r.Stats.Marked.Add(int64(len(batch)))
	return len(batch), nil
}

// Producer owns the NATS connection the relay publishes on. Close waits for
// every outstanding async publish to be acked (the "flush"), then closes
// the connection. io.Closer has no context, so the wait is unbounded from
// the producer's side.
type Producer struct {
	NC     *nats.Conn
	JS     jetstream.JetStream
	Logger *slog.Logger
}

func (p *Producer) Close() error {
	pending := p.JS.PublishAsyncPending()
	p.Logger.Info("producer flushing", "pending_acks", pending)
	start := time.Now()
	<-p.JS.PublishAsyncComplete()
	p.NC.Close()
	p.Logger.Info("producer closed", "flush_took", time.Since(start).Round(time.Millisecond).String())
	return nil
}
