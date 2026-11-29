// Package ledger is the business code of ledger-api: charges and refunds
// that update a card balance and write an outbox event in one transaction.
package ledger

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"sync/atomic"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// API serves the card endpoints.
type API struct {
	Pool   func() *pgxpool.Pool
	TTL    time.Duration
	Logger *slog.Logger

	Stats struct {
		Charges, Refunds, Replays, Rejected, Errors atomic.Int64
	}
}

type chargeReq struct {
	Amount     int64  `json:"amount"`
	MerchantID string `json:"merchant_id"`
}

type refundReq struct {
	ChargeID int64 `json:"charge_id"`
	Amount   int64 `json:"amount"`
}

// Operation is the response body of a charge or refund.
type Operation struct {
	OperationID int64  `json:"operation_id"`
	CardID      string `json:"card_id"`
	Kind        string `json:"kind"`
	Amount      int64  `json:"amount"`
	MerchantID  string `json:"merchant_id"`
	ChargeID    int64  `json:"charge_id,omitempty"`
	Balance     int64  `json:"balance"`
}

// Event is the outbox payload.
type Event struct {
	EventID     string `json:"event_id"`
	Type        string `json:"type"`
	CardID      string `json:"card_id"`
	MerchantID  string `json:"merchant_id"`
	Amount      int64  `json:"amount"`
	OperationID int64  `json:"operation_id"`
	Day         string `json:"day"`
}

// Handler returns the API routes.
func (a *API) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /cards/{id}/charges", func(w http.ResponseWriter, r *http.Request) {
		var req chargeReq
		if !decode(w, r, &req) {
			return
		}
		if req.Amount <= 0 || req.MerchantID == "" {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "amount > 0 and merchant_id are required"})
			return
		}
		a.do(w, r, "charge", func(ctx context.Context, tx pgx.Tx, card string) (int, any, error) {
			return a.charge(ctx, tx, card, req)
		})
	})
	mux.HandleFunc("POST /cards/{id}/refunds", func(w http.ResponseWriter, r *http.Request) {
		var req refundReq
		if !decode(w, r, &req) {
			return
		}
		if req.Amount <= 0 || req.ChargeID <= 0 {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "amount > 0 and charge_id are required"})
			return
		}
		a.do(w, r, "refund", func(ctx context.Context, tx pgx.Tx, card string) (int, any, error) {
			return a.refund(ctx, tx, card, req)
		})
	})
	mux.HandleFunc("GET /cards/{id}", func(w http.ResponseWriter, r *http.Request) {
		var bal int64
		err := a.Pool().QueryRow(r.Context(), `SELECT balance FROM cards WHERE id = $1`, r.PathValue("id")).Scan(&bal)
		if errors.Is(err, pgx.ErrNoRows) {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "no such card"})
			return
		}
		if err != nil {
			a.fail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"card_id": r.PathValue("id"), "balance": bal})
	})
	return mux
}

// do runs op in a transaction guarded by the idempotency key. The first
// request with a key inserts the key row; concurrent requests with the same
// key block on that row until the first commits and then replay its
// stored response.
func (a *API) do(w http.ResponseWriter, r *http.Request, kind string, op func(context.Context, pgx.Tx, string) (int, any, error)) {
	key := strings.TrimSpace(r.Header.Get("Idempotency-Key"))
	if key == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Idempotency-Key header is required"})
		return
	}
	card := r.PathValue("id")
	ctx := r.Context()
	for attempt := 0; attempt < 3; attempt++ {
		tx, err := a.Pool().Begin(ctx)
		if err != nil {
			a.fail(w, err)
			return
		}
		var fresh bool
		err = tx.QueryRow(ctx, `
			INSERT INTO idempotency_keys (card_id, key, kind) VALUES ($1, $2, $3)
			ON CONFLICT (card_id, key) DO UPDATE
			  SET created_at = now(), status = NULL, response = NULL, kind = EXCLUDED.kind
			  WHERE idempotency_keys.created_at < now() - make_interval(secs => $4)
			RETURNING true`, card, key, kind, a.TTL.Seconds()).Scan(&fresh)
		if errors.Is(err, pgx.ErrNoRows) {
			_ = tx.Rollback(ctx)
			var status *int
			var body []byte
			err = a.Pool().QueryRow(ctx, `SELECT status, response FROM idempotency_keys WHERE card_id = $1 AND key = $2`, card, key).Scan(&status, &body)
			if errors.Is(err, pgx.ErrNoRows) {
				continue // the first request rolled back; try to be the first
			}
			if err != nil {
				a.fail(w, err)
				return
			}
			if status == nil {
				writeJSON(w, http.StatusConflict, map[string]string{"error": "request with this key is in progress"})
				return
			}
			a.Stats.Replays.Add(1)
			w.Header().Set("Idempotent-Replayed", "true")
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(*status)
			_, _ = w.Write(body)
			return
		}
		if err != nil {
			_ = tx.Rollback(ctx)
			a.fail(w, err)
			return
		}
		status, resp, err := op(ctx, tx, card)
		if err != nil {
			_ = tx.Rollback(ctx)
			a.fail(w, err)
			return
		}
		body, _ := json.Marshal(resp)
		if _, err := tx.Exec(ctx, `UPDATE idempotency_keys SET status = $3, response = $4 WHERE card_id = $1 AND key = $2`, card, key, status, body); err != nil {
			_ = tx.Rollback(ctx)
			a.fail(w, err)
			return
		}
		if err := tx.Commit(ctx); err != nil {
			a.fail(w, err)
			return
		}
		switch {
		case status >= 400:
			a.Stats.Rejected.Add(1)
		case kind == "charge":
			a.Stats.Charges.Add(1)
		default:
			a.Stats.Refunds.Add(1)
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = w.Write(body)
		return
	}
	writeJSON(w, http.StatusConflict, map[string]string{"error": "could not settle idempotency key"})
}

func (a *API) charge(ctx context.Context, tx pgx.Tx, card string, req chargeReq) (int, any, error) {
	var bal int64
	err := tx.QueryRow(ctx, `UPDATE cards SET balance = balance - $2 WHERE id = $1 AND balance >= $2 RETURNING balance`, card, req.Amount).Scan(&bal)
	if errors.Is(err, pgx.ErrNoRows) {
		var exists bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM cards WHERE id = $1)`, card).Scan(&exists); err != nil {
			return 0, nil, err
		}
		if !exists {
			return http.StatusNotFound, map[string]string{"error": "no such card"}, nil
		}
		return http.StatusConflict, map[string]string{"error": "insufficient balance"}, nil
	}
	if err != nil {
		return 0, nil, err
	}
	op := Operation{CardID: card, Kind: "charge", Amount: req.Amount, MerchantID: req.MerchantID, Balance: bal}
	if err := tx.QueryRow(ctx, `INSERT INTO operations (card_id, merchant_id, kind, amount) VALUES ($1, $2, 'charge', $3) RETURNING id`,
		card, req.MerchantID, req.Amount).Scan(&op.OperationID); err != nil {
		return 0, nil, err
	}
	if err := outbox(ctx, tx, "card.charged", op); err != nil {
		return 0, nil, err
	}
	return http.StatusCreated, op, nil
}

func (a *API) refund(ctx context.Context, tx pgx.Tx, card string, req refundReq) (int, any, error) {
	var merchant string
	var amount, refunded int64
	err := tx.QueryRow(ctx, `SELECT merchant_id, amount, refunded FROM operations WHERE id = $1 AND card_id = $2 AND kind = 'charge' FOR UPDATE`,
		req.ChargeID, card).Scan(&merchant, &amount, &refunded)
	if errors.Is(err, pgx.ErrNoRows) {
		return http.StatusNotFound, map[string]string{"error": "no such charge on this card"}, nil
	}
	if err != nil {
		return 0, nil, err
	}
	if refunded+req.Amount > amount {
		return http.StatusConflict, map[string]string{"error": "refund exceeds the charge"}, nil
	}
	if _, err := tx.Exec(ctx, `UPDATE operations SET refunded = refunded + $2 WHERE id = $1`, req.ChargeID, req.Amount); err != nil {
		return 0, nil, err
	}
	op := Operation{CardID: card, Kind: "refund", Amount: req.Amount, MerchantID: merchant, ChargeID: req.ChargeID}
	if err := tx.QueryRow(ctx, `UPDATE cards SET balance = balance + $2 WHERE id = $1 RETURNING balance`, card, req.Amount).Scan(&op.Balance); err != nil {
		return 0, nil, err
	}
	if err := tx.QueryRow(ctx, `INSERT INTO operations (card_id, merchant_id, kind, amount, charge_id) VALUES ($1, $2, 'refund', $3, $4) RETURNING id`,
		card, merchant, req.Amount, req.ChargeID).Scan(&op.OperationID); err != nil {
		return 0, nil, err
	}
	if err := outbox(ctx, tx, "card.refunded", op); err != nil {
		return 0, nil, err
	}
	return http.StatusCreated, op, nil
}

func outbox(ctx context.Context, tx pgx.Tx, typ string, op Operation) error {
	ev := Event{Type: typ, CardID: op.CardID, MerchantID: op.MerchantID, Amount: op.Amount, OperationID: op.OperationID}
	// The event id and day come from the database so they are part of the
	// same transaction and clock as the balance change.
	_, err := tx.Exec(ctx, `
		WITH e AS (SELECT gen_random_uuid() AS id, to_char(now() AT TIME ZONE 'UTC', 'YYYY-MM-DD') AS day)
		INSERT INTO outbox (event_id, card_id, type, payload)
		SELECT e.id, $1, $2, jsonb_build_object(
		  'event_id', e.id, 'type', $2::text, 'card_id', $1::text, 'merchant_id', $3::text,
		  'amount', $4::bigint, 'operation_id', $5::bigint, 'day', e.day)
		FROM e`, ev.CardID, ev.Type, ev.MerchantID, ev.Amount, ev.OperationID)
	return err
}

func (a *API) fail(w http.ResponseWriter, err error) {
	a.Stats.Errors.Add(1)
	a.Logger.Error("request failed", "err", err)
	writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "temporarily unavailable"})
}

func decode(w http.ResponseWriter, r *http.Request, v any) bool {
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(v); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid JSON body"})
		return false
	}
	return true
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// WriteJSON is exported for the binaries' admin handlers.
func WriteJSON(w http.ResponseWriter, status int, v any) { writeJSON(w, status, v) }
