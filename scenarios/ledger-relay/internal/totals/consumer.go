// Package totals keeps per-merchant daily totals from ledger events. Events
// are applied in batches inside one transaction and acked only after the
// commit; event ids are deduplicated so redelivery is harmless.
package totals

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
	"sync/atomic"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/nats-io/nats.go/jetstream"

	"github.com/Izmno/groundwork-tests/scenarios/ledger-relay/internal/platform"
)

// Config is the consumer loop configuration (TOTALS_*).
type Config struct {
	platform.Broker `env:",inline"`

	Durable      string        `default:"totals" desc:"Durable JetStream consumer name"`
	FetchBatch   int           `default:"100" desc:"Messages per fetch; also the consumer's max ack pending, which keeps per-card order across redeliveries"`
	FetchWait    time.Duration `default:"1s" desc:"Longest wait for a fetch to fill"`
	AckWait      time.Duration `default:"10s" desc:"Broker redelivers a message not acked within this time"`
	ApplyTimeout time.Duration `default:"5s" desc:"Bound on one database transaction"`
	BackoffMin   time.Duration `default:"100ms" desc:"First retry wait after a failed apply"`
	BackoffMax   time.Duration `default:"5s" desc:"Longest retry wait after failed applies"`
}

// Stats are exposed on the admin port.
type Stats struct {
	Fetched, Applied, Duplicates, Violations, ApplyAttempts, ApplyFailures, Acked atomic.Int64
}

// Consumer is the loop. Run it with app.RunFunc.
type Consumer struct {
	Cfg    Config
	Pool   func() *pgxpool.Pool
	JS     jetstream.JetStream
	Logger *slog.Logger
	Stats  Stats

	state *platform.StateLogger
}

// Failing reports whether applying is currently failing.
func (c *Consumer) Failing() bool { return c.state != nil && c.state.Failing() }

// Run fetches and applies until ctx is canceled. While the database is
// failing it keeps retrying the same batch (with backoff) and tells the
// broker the batch is still in progress, so nothing is acked or skipped.
func (c *Consumer) Run(ctx context.Context) error {
	c.state = platform.NewStateLogger(c.Logger, "totals apply failing", "totals apply succeeding again")
	brokerState := platform.NewStateLogger(c.Logger, "totals fetch failing", "totals fetch succeeding again")
	var cons jetstream.Consumer
	err := platform.Retry(ctx, c.Cfg.BackoffMin, c.Cfg.BackoffMax, func(ctx context.Context) error {
		cctx, cancel := context.WithTimeout(ctx, 5*time.Second)
		defer cancel()
		if _, err := c.JS.CreateOrUpdateStream(cctx, platform.StreamConfig(c.Cfg.Broker)); err != nil {
			return fmt.Errorf("ensure stream: %w", err)
		}
		var err error
		cons, err = c.JS.CreateOrUpdateConsumer(cctx, c.Cfg.Stream, jetstream.ConsumerConfig{
			Durable:       c.Cfg.Durable,
			AckPolicy:     jetstream.AckExplicitPolicy,
			AckWait:       c.Cfg.AckWait,
			MaxAckPending: c.Cfg.FetchBatch,
			MaxDeliver:    -1,
			DeliverPolicy: jetstream.DeliverAllPolicy,
		})
		return err
	}, brokerState)
	if err != nil {
		if ctx.Err() != nil {
			return nil
		}
		return err
	}
	b := platform.Backoff{Min: c.Cfg.BackoffMin, Max: c.Cfg.BackoffMax}
	for ctx.Err() == nil {
		batch, err := cons.Fetch(c.Cfg.FetchBatch, jetstream.FetchMaxWait(c.Cfg.FetchWait))
		if err != nil {
			brokerState.Failed(err)
			platform.Sleep(ctx, b.Next())
			continue
		}
		var msgs []jetstream.Msg
		for m := range batch.Messages() {
			msgs = append(msgs, m)
		}
		if err := batch.Error(); err != nil && !errors.Is(err, context.DeadlineExceeded) && len(msgs) == 0 {
			brokerState.Failed(err)
			platform.Sleep(ctx, b.Next())
			continue
		}
		brokerState.OK()
		b.Reset()
		if len(msgs) == 0 {
			continue
		}
		c.Stats.Fetched.Add(int64(len(msgs)))
		if err := c.applyUntilDone(ctx, msgs); err != nil {
			// Shutdown while the database was failing: the batch was not
			// acked and the broker will redeliver it to the next instance.
			c.Logger.Warn("totals: stopping with an unapplied batch; it will be redelivered", "messages", len(msgs))
			return nil
		}
		for _, m := range msgs {
			if err := m.Ack(); err == nil {
				c.Stats.Acked.Add(1)
			}
		}
	}
	return nil
}

func (c *Consumer) applyUntilDone(ctx context.Context, msgs []jetstream.Msg) error {
	b := platform.Backoff{Min: c.Cfg.BackoffMin, Max: c.Cfg.BackoffMax}
	lastProgress := time.Now()
	for {
		c.Stats.ApplyAttempts.Add(1)
		err := c.apply(ctx, msgs)
		if err == nil {
			c.state.OK()
			return nil
		}
		c.Stats.ApplyFailures.Add(1)
		c.state.Failed(err)
		if time.Since(lastProgress) > c.Cfg.AckWait/3 {
			for _, m := range msgs {
				_ = m.InProgress()
			}
			lastProgress = time.Now()
		}
		if !platform.Sleep(ctx, b.Next()) {
			return ctx.Err()
		}
	}
}

type event struct {
	EventID    string `json:"event_id"`
	Type       string `json:"type"`
	CardID     string `json:"card_id"`
	MerchantID string `json:"merchant_id"`
	Amount     int64  `json:"amount"`
	Day        string `json:"day"`
}

func (c *Consumer) apply(ctx context.Context, msgs []jetstream.Msg) error {
	actx, cancel := context.WithTimeout(context.WithoutCancel(ctx), c.Cfg.ApplyTimeout)
	defer cancel()
	tx, err := c.Pool().Begin(actx)
	if err != nil {
		return err
	}
	defer tx.Rollback(context.WithoutCancel(actx)) //nolint:errcheck
	var applied, dups, viol int64
	for _, m := range msgs {
		var ev event
		if err := json.Unmarshal(m.Data(), &ev); err != nil {
			// A poison message cannot be fixed by retrying; record and skip.
			c.Logger.Error("totals: undecodable event skipped", "subject", m.Subject(), "err", err)
			continue
		}
		outboxID, _ := strconv.ParseInt(m.Headers().Get("Outbox-Id"), 10, 64)
		var inserted bool
		if err := tx.QueryRow(actx, `
			INSERT INTO processed_events (event_id, card_id, outbox_id) VALUES ($1, $2, $3)
			ON CONFLICT (event_id) DO UPDATE SET deliveries = processed_events.deliveries + 1
			RETURNING xmax = 0`, ev.EventID, ev.CardID, outboxID).Scan(&inserted); err != nil {
			return err
		}
		if !inserted {
			dups++
			continue
		}
		var prev *int64
		if err := tx.QueryRow(actx, `
			WITH prev AS (SELECT last_outbox_id FROM card_progress WHERE card_id = $1)
			INSERT INTO card_progress (card_id, last_outbox_id) VALUES ($1, $2)
			ON CONFLICT (card_id) DO UPDATE SET last_outbox_id = GREATEST(card_progress.last_outbox_id, EXCLUDED.last_outbox_id)
			RETURNING (SELECT last_outbox_id FROM prev)`, ev.CardID, outboxID).Scan(&prev); err != nil {
			return err
		}
		if prev != nil && *prev > outboxID {
			viol++
			if _, err := tx.Exec(actx, `INSERT INTO order_violations (card_id, outbox_id, after_outbox_id) VALUES ($1, $2, $3)`, ev.CardID, outboxID, *prev); err != nil {
				return err
			}
		}
		charged, refunded, nc, nr := ev.Amount, int64(0), 1, 0
		if ev.Type == "card.refunded" {
			charged, refunded, nc, nr = 0, ev.Amount, 0, 1
		}
		if _, err := tx.Exec(actx, `
			INSERT INTO merchant_daily_totals (merchant_id, day, charged, refunded, charges, refunds)
			VALUES ($1, $2, $3, $4, $5, $6)
			ON CONFLICT (merchant_id, day) DO UPDATE SET
			  charged = merchant_daily_totals.charged + EXCLUDED.charged,
			  refunded = merchant_daily_totals.refunded + EXCLUDED.refunded,
			  charges = merchant_daily_totals.charges + EXCLUDED.charges,
			  refunds = merchant_daily_totals.refunds + EXCLUDED.refunds`,
			ev.MerchantID, ev.Day, charged, refunded, nc, nr); err != nil {
			return err
		}
		applied++
	}
	if err := tx.Commit(actx); err != nil {
		return err
	}
	c.Stats.Applied.Add(applied)
	c.Stats.Duplicates.Add(dups)
	c.Stats.Violations.Add(viol)
	return nil
}

// TotalsHandler serves GET /merchants/{id}/totals?date=YYYY-MM-DD.
func TotalsHandler(pool func() *pgxpool.Pool, logger *slog.Logger) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /merchants/{id}/totals", func(w http.ResponseWriter, r *http.Request) {
		day := r.URL.Query().Get("date")
		if day == "" {
			day = time.Now().UTC().Format(time.DateOnly)
		}
		if _, err := time.Parse(time.DateOnly, day); err != nil {
			http.Error(w, `{"error":"date must be YYYY-MM-DD"}`, http.StatusBadRequest)
			return
		}
		var charged, refunded, charges, refunds int64
		err := pool().QueryRow(r.Context(), `SELECT charged, refunded, charges, refunds FROM merchant_daily_totals WHERE merchant_id = $1 AND day = $2`,
			r.PathValue("id"), day).Scan(&charged, &refunded, &charges, &refunds)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			logger.Error("totals query failed", "err", err)
			http.Error(w, `{"error":"temporarily unavailable"}`, http.StatusServiceUnavailable)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"merchant_id": r.PathValue("id"), "date": day,
			"charged": charged, "refunded": refunded, "net": charged - refunded,
			"charges": charges, "refunds": refunds,
		})
	})
	return mux
}
