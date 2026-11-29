// Package ledger is the card ledger HTTP API: charges and refunds with
// idempotency keys, written together with an outbox row in one
// transaction.
package ledger

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Izmno/groundwork-tests/scenarios/ledger-relay/internal/events"
	"github.com/Izmno/groundwork-tests/scenarios/ledger-relay/internal/platform"
)

// API serves the ledger endpoints.
type API struct {
	DB  *pgxpool.Pool
	TTL time.Duration
}

// Handler returns the API routes.
func (a *API) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /cards/{id}/charges", a.charge)
	mux.HandleFunc("POST /cards/{id}/refunds", a.refund)
	mux.HandleFunc("GET /cards/{id}", a.card)
	return mux
}

type apiError struct {
	Error string `json:"error"`
}

func (a *API) card(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var initial, balance int64
	err := a.DB.QueryRow(r.Context(), `SELECT initial_balance, balance FROM cards WHERE id = $1`, id).Scan(&initial, &balance)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		platform.JSON(w, http.StatusNotFound, apiError{"card not found"})
	case err != nil:
		slog.Error("get card failed", "card_id", id, "err", err.Error())
		platform.JSON(w, http.StatusServiceUnavailable, apiError{"database unavailable"})
	default:
		platform.JSON(w, http.StatusOK, map[string]any{"id": id, "initial_balance": initial, "balance": balance})
	}
}

type chargeReq struct {
	Amount     int64  `json:"amount"`
	MerchantID string `json:"merchant_id"`
}

type refundReq struct {
	Amount   int64 `json:"amount"`
	ChargeID int64 `json:"charge_id"`
}

// result is a response that is stored with its idempotency key.
type result struct {
	status int
	body   any
}

// opFunc does the business part of an operation inside tx. A returned
// result is stored and sent; an error rolls everything back.
type opFunc func(ctx context.Context, tx pgx.Tx, card string) (result, error)

var errNotFound = errors.New("not found")

func (a *API) charge(w http.ResponseWriter, r *http.Request) {
	var req chargeReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Amount <= 0 || req.MerchantID == "" {
		platform.JSON(w, http.StatusBadRequest, apiError{"body must be {\"amount\": >0, \"merchant_id\": \"...\"}"})
		return
	}
	a.idempotent(w, r, "charge", func(ctx context.Context, tx pgx.Tx, card string) (result, error) {
		var balance int64
		err := tx.QueryRow(ctx, `UPDATE cards SET balance = balance - $2 WHERE id = $1 AND balance >= $2 RETURNING balance`, card, req.Amount).Scan(&balance)
		if errors.Is(err, pgx.ErrNoRows) {
			if exists, err := cardExists(ctx, tx, card); err != nil {
				return result{}, err
			} else if !exists {
				return result{}, errNotFound
			}
			return result{http.StatusConflict, apiError{"insufficient balance"}}, nil
		}
		if err != nil {
			return result{}, err
		}
		var opID int64
		var at time.Time
		if err := tx.QueryRow(ctx, `INSERT INTO operations (card_id, merchant_id, kind, amount) VALUES ($1, $2, 'charge', $3) RETURNING id, created_at`,
			card, req.MerchantID, req.Amount).Scan(&opID, &at); err != nil {
			return result{}, err
		}
		ev := events.Payload{OperationID: opID, MerchantID: req.MerchantID, Amount: req.Amount, Day: at.UTC().Format(time.DateOnly)}
		eventID, err := outbox(ctx, tx, card, events.Charged, ev)
		if err != nil {
			return result{}, err
		}
		return result{http.StatusCreated, map[string]any{
			"charge_id": opID, "card_id": card, "merchant_id": req.MerchantID, "amount": req.Amount,
			"balance": balance, "event_id": eventID, "created_at": at.UTC(),
		}}, nil
	})
}

func (a *API) refund(w http.ResponseWriter, r *http.Request) {
	var req refundReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Amount <= 0 || req.ChargeID <= 0 {
		platform.JSON(w, http.StatusBadRequest, apiError{"body must be {\"amount\": >0, \"charge_id\": <id>}"})
		return
	}
	a.idempotent(w, r, "refund", func(ctx context.Context, tx pgx.Tx, card string) (result, error) {
		var merchant string
		var amount, refunded int64
		err := tx.QueryRow(ctx, `SELECT merchant_id, amount, refunded FROM operations WHERE id = $1 AND card_id = $2 AND kind = 'charge' FOR UPDATE`,
			req.ChargeID, card).Scan(&merchant, &amount, &refunded)
		if errors.Is(err, pgx.ErrNoRows) {
			return result{http.StatusNotFound, apiError{"charge " + strconv.FormatInt(req.ChargeID, 10) + " not found on this card"}}, nil
		}
		if err != nil {
			return result{}, err
		}
		if refunded+req.Amount > amount {
			return result{http.StatusConflict, apiError{"refund exceeds the charge's remaining amount"}}, nil
		}
		if _, err := tx.Exec(ctx, `UPDATE operations SET refunded = refunded + $2 WHERE id = $1`, req.ChargeID, req.Amount); err != nil {
			return result{}, err
		}
		var balance int64
		if err := tx.QueryRow(ctx, `UPDATE cards SET balance = balance + $2 WHERE id = $1 RETURNING balance`, card, req.Amount).Scan(&balance); err != nil {
			return result{}, err
		}
		var opID int64
		var at time.Time
		if err := tx.QueryRow(ctx, `INSERT INTO operations (card_id, merchant_id, kind, amount, charge_id) VALUES ($1, $2, 'refund', $3, $4) RETURNING id, created_at`,
			card, merchant, req.Amount, req.ChargeID).Scan(&opID, &at); err != nil {
			return result{}, err
		}
		ev := events.Payload{OperationID: opID, MerchantID: merchant, Amount: req.Amount, ChargeID: req.ChargeID, Day: at.UTC().Format(time.DateOnly)}
		eventID, err := outbox(ctx, tx, card, events.Refunded, ev)
		if err != nil {
			return result{}, err
		}
		return result{http.StatusCreated, map[string]any{
			"refund_id": opID, "charge_id": req.ChargeID, "card_id": card, "merchant_id": merchant,
			"amount": req.Amount, "balance": balance, "event_id": eventID, "created_at": at.UTC(),
		}}, nil
	})
}

func cardExists(ctx context.Context, tx pgx.Tx, card string) (bool, error) {
	var ok bool
	err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM cards WHERE id = $1)`, card).Scan(&ok)
	return ok, err
}

func outbox(ctx context.Context, tx pgx.Tx, card, typ string, p events.Payload) (string, error) {
	body, _ := json.Marshal(p)
	var id string
	err := tx.QueryRow(ctx, `INSERT INTO outbox (event_id, card_id, type, payload) VALUES (gen_random_uuid(), $1, $2, $3) RETURNING event_id::text`,
		card, typ, body).Scan(&id)
	return id, err
}

// idempotent runs op once per (card, Idempotency-Key). Concurrent requests
// with the same key wait on the key row and then replay the stored
// response with Idempotent-Replayed: true.
func (a *API) idempotent(w http.ResponseWriter, r *http.Request, kind string, op opFunc) {
	key := r.Header.Get("Idempotency-Key")
	if key == "" || len(key) > 200 {
		platform.JSON(w, http.StatusBadRequest, apiError{"Idempotency-Key header is required (at most 200 characters)"})
		return
	}
	card := r.PathValue("id")
	ctx := r.Context()
	tx, err := a.DB.Begin(ctx)
	if err != nil {
		a.dbError(w, "begin", err)
		return
	}
	defer tx.Rollback(context.WithoutCancel(ctx))

	tag, err := tx.Exec(ctx, `INSERT INTO idempotency_keys (card_id, key, kind) VALUES ($1, $2, $3) ON CONFLICT DO NOTHING`, card, key, kind)
	if err != nil {
		a.dbError(w, "idempotency key", err)
		return
	}
	if tag.RowsAffected() == 0 {
		var storedKind string
		var status *int
		var body []byte
		var created time.Time
		if err := tx.QueryRow(ctx, `SELECT kind, status, response, created_at FROM idempotency_keys WHERE card_id = $1 AND key = $2 FOR UPDATE`,
			card, key).Scan(&storedKind, &status, &body, &created); err != nil {
			a.dbError(w, "idempotency lookup", err)
			return
		}
		if time.Since(created) <= a.TTL || status == nil {
			_ = tx.Rollback(ctx)
			if storedKind != kind {
				platform.JSON(w, http.StatusUnprocessableEntity, apiError{"Idempotency-Key was already used for a " + storedKind})
				return
			}
			if status == nil {
				platform.JSON(w, http.StatusConflict, apiError{"a request with this Idempotency-Key is still in progress"})
				return
			}
			w.Header().Set("Content-Type", "application/json")
			w.Header().Set("Idempotent-Replayed", "true")
			w.WriteHeader(*status)
			_, _ = w.Write(body)
			return
		}
		// Expired: reuse the key as if it were new.
		if _, err := tx.Exec(ctx, `UPDATE idempotency_keys SET kind = $3, status = NULL, response = NULL, created_at = now() WHERE card_id = $1 AND key = $2`,
			card, key, kind); err != nil {
			a.dbError(w, "idempotency reuse", err)
			return
		}
	}

	res, err := op(ctx, tx, card)
	if errors.Is(err, errNotFound) {
		platform.JSON(w, http.StatusNotFound, apiError{"card not found"})
		return
	}
	if err != nil {
		a.dbError(w, kind, err)
		return
	}
	body, _ := json.Marshal(res.body)
	body = append(body, '\n')
	if _, err := tx.Exec(ctx, `UPDATE idempotency_keys SET status = $3, response = $4 WHERE card_id = $1 AND key = $2`, card, key, res.status, body); err != nil {
		a.dbError(w, "idempotency store", err)
		return
	}
	if err := tx.Commit(ctx); err != nil {
		a.dbError(w, "commit", err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(res.status)
	_, _ = w.Write(body)
}

func (a *API) dbError(w http.ResponseWriter, step string, err error) {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "40001" {
		platform.JSON(w, http.StatusConflict, apiError{"concurrent update, retry"})
		return
	}
	slog.Error("request failed", "step", step, "err", err.Error())
	platform.JSON(w, http.StatusServiceUnavailable, apiError{"database unavailable"})
}
