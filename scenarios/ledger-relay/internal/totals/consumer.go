// Package totals applies ledger events to per-merchant daily totals,
// exactly once per event id, and serves the totals.
package totals

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"sync/atomic"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/nats-io/nats.go"
	"github.com/nats-io/nats.go/jetstream"

	"github.com/Izmno/groundwork-tests/scenarios/ledger-relay/internal/events"
	"github.com/Izmno/groundwork-tests/scenarios/ledger-relay/internal/platform"
)

// Settings is the consumer part of the config.
type Settings struct {
	Durable      string        `default:"totals" desc:"JetStream durable consumer name"`
	AckWait      time.Duration `default:"30s" desc:"Redelivery delay for an unacknowledged event"`
	FetchBatch   int           `default:"100" desc:"Events fetched at once (also the max ack pending, which keeps redeliveries in order)"`
	ApplyTimeout time.Duration `default:"2s" desc:"Timeout for applying one event to the database"`
	BackoffMax   time.Duration `default:"5s" desc:"Longest pause between attempts to apply an event while the database fails"`
}

// Consumer is the JetStream consumer loop, run with app.RunFunc.
type Consumer struct {
	S      Settings
	DB     *pgxpool.Pool
	JS     jetstream.JetStream
	Logger *slog.Logger

	attempts, acked, applied, duplicates, violations atomic.Int64
}

// Run consumes until ctx is canceled. Events are applied one at a time in
// delivery order; an event that cannot be applied is retried with backoff
// (consumption pauses) and is never acked before it is applied.
func (c *Consumer) Run(ctx context.Context) error {
	flapNATS := platform.NewFlapper(c.Logger, "totals consumer setup failing", "totals consumer setup succeeding again")
	bo := platform.Backoff{Min: 250 * time.Millisecond, Max: c.S.BackoffMax}
	var cons jetstream.Consumer
	for cons == nil {
		var err error
		cons, err = c.setup(ctx)
		if ctx.Err() != nil {
			return nil
		}
		if err != nil {
			flapNATS.Fail(err)
			platform.Sleep(ctx, bo.Next())
			cons = nil
		}
	}
	flapNATS.OK()
	bo.Reset()

	flapDB := platform.NewFlapper(c.Logger, "totals apply failing", "totals apply succeeding again")
	for ctx.Err() == nil {
		batch, err := cons.Fetch(c.S.FetchBatch, jetstream.FetchMaxWait(time.Second))
		if err != nil {
			flapNATS.Fail(fmt.Errorf("fetch: %w", err))
			platform.Sleep(ctx, bo.Next())
			continue
		}
		for msg := range batch.Messages() {
			if ctx.Err() != nil {
				break // leave the rest unacked; they are redelivered in order
			}
			if !c.handle(ctx, msg, flapDB) {
				break
			}
		}
		if err := batch.Error(); err != nil && !errors.Is(err, nats.ErrTimeout) && ctx.Err() == nil {
			flapNATS.Fail(fmt.Errorf("fetch: %w", err))
			platform.Sleep(ctx, bo.Next())
			continue
		}
		flapNATS.OK()
		bo.Reset()
	}
	return nil
}

func (c *Consumer) setup(ctx context.Context) (jetstream.Consumer, error) {
	sctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if _, err := c.JS.CreateOrUpdateStream(sctx, jetstream.StreamConfig{
		Name: events.Stream, Subjects: []string{events.Subjects}, Storage: jetstream.FileStorage, MaxAge: 7 * 24 * time.Hour,
	}); err != nil {
		return nil, fmt.Errorf("ensure stream: %w", err)
	}
	return c.JS.CreateOrUpdateConsumer(sctx, events.Stream, jetstream.ConsumerConfig{
		Durable:       c.S.Durable,
		AckPolicy:     jetstream.AckExplicitPolicy,
		AckWait:       c.S.AckWait,
		MaxAckPending: c.S.FetchBatch,
		DeliverPolicy: jetstream.DeliverAllPolicy,
		FilterSubject: events.Subjects,
	})
}

// handle applies one message, retrying while the database fails. It
// returns false when it gave up because of shutdown.
func (c *Consumer) handle(ctx context.Context, msg jetstream.Msg, flap *platform.Flapper) bool {
	var env events.Envelope
	if err := json.Unmarshal(msg.Data(), &env); err != nil {
		c.Logger.Error("dropping malformed event", "subject", msg.Subject(), "err", err.Error())
		_ = msg.Term()
		return true
	}
	var p events.Payload
	if err := json.Unmarshal(env.Payload, &p); err != nil {
		c.Logger.Error("dropping event with malformed payload", "event_id", env.EventID, "err", err.Error())
		_ = msg.Term()
		return true
	}
	bo := platform.Backoff{Min: 500 * time.Millisecond, Max: c.S.BackoffMax}
	for {
		c.attempts.Add(1)
		actx, cancel := context.WithTimeout(context.WithoutCancel(ctx), c.S.ApplyTimeout)
		err := c.apply(actx, env, p)
		cancel()
		if err == nil {
			flap.OK()
			_ = msg.Ack()
			c.acked.Add(1)
			return true
		}
		flap.Fail(err)
		_ = msg.InProgress() // keep the event from being redelivered while we retry
		if !platform.Sleep(ctx, bo.Next()) {
			return false
		}
	}
}

func (c *Consumer) apply(ctx context.Context, env events.Envelope, p events.Payload) error {
	tx, err := c.DB.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(context.WithoutCancel(ctx))
	var deliveries int
	if err := tx.QueryRow(ctx, `
		INSERT INTO processed_events (event_id, card_id, outbox_id) VALUES ($1, $2, $3)
		ON CONFLICT (event_id) DO UPDATE SET deliveries = processed_events.deliveries + 1
		RETURNING deliveries`, env.EventID, env.CardID, env.OutboxID).Scan(&deliveries); err != nil {
		return err
	}
	if deliveries > 1 {
		if err := tx.Commit(ctx); err != nil {
			return err
		}
		c.duplicates.Add(1)
		return nil
	}
	var last int64
	err = tx.QueryRow(ctx, `SELECT last_outbox_id FROM card_progress WHERE card_id = $1 FOR UPDATE`, env.CardID).Scan(&last)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
	case err != nil:
		return err
	case env.OutboxID < last:
		c.violations.Add(1)
		if _, err := tx.Exec(ctx, `INSERT INTO order_violations (card_id, outbox_id, after_outbox_id) VALUES ($1, $2, $3)`, env.CardID, env.OutboxID, last); err != nil {
			return err
		}
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO card_progress (card_id, last_outbox_id) VALUES ($1, $2)
		ON CONFLICT (card_id) DO UPDATE SET last_outbox_id = GREATEST(card_progress.last_outbox_id, EXCLUDED.last_outbox_id)`,
		env.CardID, env.OutboxID); err != nil {
		return err
	}
	var charged, refunded, charges, refunds int64
	switch env.Type {
	case events.Charged:
		charged, charges = p.Amount, 1
	case events.Refunded:
		refunded, refunds = p.Amount, 1
	default:
		c.Logger.Warn("unknown event type, recorded as processed", "type", env.Type, "event_id", env.EventID)
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO merchant_daily_totals (merchant_id, day, charged, refunded, charges, refunds) VALUES ($1, $2, $3, $4, $5, $6)
		ON CONFLICT (merchant_id, day) DO UPDATE SET
		  charged = merchant_daily_totals.charged + EXCLUDED.charged,
		  refunded = merchant_daily_totals.refunded + EXCLUDED.refunded,
		  charges = merchant_daily_totals.charges + EXCLUDED.charges,
		  refunds = merchant_daily_totals.refunds + EXCLUDED.refunds`,
		p.MerchantID, p.Day, charged, refunded, charges, refunds); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	c.applied.Add(1)
	return nil
}

// Stats serves GET /stats.
func (c *Consumer) Stats(w http.ResponseWriter, _ *http.Request) {
	platform.JSON(w, http.StatusOK, map[string]int64{
		"apply_attempts": c.attempts.Load(), "acked": c.acked.Load(), "applied": c.applied.Load(),
		"duplicates": c.duplicates.Load(), "order_violations": c.violations.Load(),
	})
}

// Handler serves GET /merchants/{id}/totals?date=YYYY-MM-DD (default today, UTC).
func Handler(db *pgxpool.Pool) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /merchants/{id}/totals", func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("id")
		day := r.URL.Query().Get("date")
		if day == "" {
			day = time.Now().UTC().Format(time.DateOnly)
		}
		if _, err := time.Parse(time.DateOnly, day); err != nil {
			platform.JSON(w, http.StatusBadRequest, map[string]string{"error": "date must be YYYY-MM-DD"})
			return
		}
		var charged, refunded, charges, refunds int64
		err := db.QueryRow(r.Context(), `SELECT charged, refunded, charges, refunds FROM merchant_daily_totals WHERE merchant_id = $1 AND day = $2`,
			id, day).Scan(&charged, &refunded, &charges, &refunds)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			slog.Error("totals query failed", "err", err.Error())
			platform.JSON(w, http.StatusServiceUnavailable, map[string]string{"error": "database unavailable"})
			return
		}
		platform.JSON(w, http.StatusOK, map[string]any{
			"merchant_id": id, "date": day, "charged": charged, "refunded": refunded,
			"charges": charges, "refunds": refunds, "net": charged - refunded,
		})
	})
	return mux
}
