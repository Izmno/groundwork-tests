package main

import (
	"context"
	"crypto/rand"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

type parcelHandlers struct {
	db     *database
	cfg    Config
	logger *slog.Logger
	server *httpServer
}

func (h *parcelHandlers) routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /parcels", h.create)
	mux.HandleFunc("GET /parcels/{code}", h.lookup)
	mux.HandleFunc("POST /parcels/{code}/scans", h.scan)
	mux.HandleFunc("GET /exports/delivered", h.export)
	return mux
}

// ---- responses ----

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

// dbError maps a database error to a response: 504 when the request's DB
// budget ran out, 503 when the database or the pool is unavailable.
func (h *parcelHandlers) dbError(w http.ResponseWriter, r *http.Request, op string, err error) {
	status, msg := http.StatusServiceUnavailable, "database unavailable"
	switch {
	case errors.Is(err, errPoolBusy):
		msg = "database busy, retry later"
	case errors.Is(err, context.DeadlineExceeded):
		status, msg = http.StatusGatewayTimeout, "database timeout"
	}
	h.logger.Warn("database error", "op", op, "status", status, "err", err, "request_id", requestID(r.Context()))
	writeErr(w, status, msg)
}

var errPoolBusy = errors.New("no free database connection")

// acquire waits at most DBAcquireTimeout for a pool connection.
func (h *parcelHandlers) acquire(ctx context.Context) (*pgxpool.Conn, error) {
	pool, err := h.db.Pool()
	if err != nil {
		return nil, err
	}
	actx, cancel := context.WithTimeout(ctx, h.cfg.DBAcquireTimeout)
	defer cancel()
	conn, err := pool.Acquire(actx)
	if err != nil {
		if actx.Err() != nil && ctx.Err() == nil {
			return nil, fmt.Errorf("%w (waited %s)", errPoolBusy, h.cfg.DBAcquireTimeout)
		}
		return nil, err
	}
	return conn, nil
}

// ---- create ----

type createReq struct {
	Sender    string `json:"sender"`
	Recipient string `json:"recipient"`
	WeightG   int    `json:"weight_g"`
	Postcode  string `json:"postcode"`
}

var postcodeRE = regexp.MustCompile(`^[0-9]{4}$`)

func (c createReq) validate() map[string]string {
	errs := map[string]string{}
	if strings.TrimSpace(c.Sender) == "" {
		errs["sender"] = "required"
	}
	if strings.TrimSpace(c.Recipient) == "" {
		errs["recipient"] = "required"
	}
	if c.WeightG < 1 || c.WeightG > 30000 {
		errs["weight_g"] = "must be 1 to 30000"
	}
	if !postcodeRE.MatchString(c.Postcode) {
		errs["postcode"] = "must be 4 digits"
	}
	return errs
}

const codeAlphabet = "ABCDEFGHJKMNPQRSTUVWXYZ23456789"

func newCode() string {
	var b [8]byte
	_, _ = rand.Read(b[:])
	out := []byte("PD-XXXX-XXXX")
	j := 0
	for i := range out {
		if out[i] == 'X' {
			out[i] = codeAlphabet[int(b[j])%len(codeAlphabet)]
			j++
		}
	}
	return string(out)
}

func (h *parcelHandlers) create(w http.ResponseWriter, r *http.Request) {
	var req createReq
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&req); err != nil {
		writeJSON(w, http.StatusUnprocessableEntity, map[string]any{"errors": map[string]string{"body": "invalid JSON"}})
		return
	}
	if errs := req.validate(); len(errs) > 0 {
		writeJSON(w, http.StatusUnprocessableEntity, map[string]any{"errors": errs})
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), h.cfg.DBQueryTimeout)
	defer cancel()
	conn, err := h.acquire(ctx)
	if err != nil {
		h.dbError(w, r, "create", err)
		return
	}
	defer conn.Release()
	for range 5 {
		code := newCode()
		var created time.Time
		err = conn.QueryRow(ctx, `INSERT INTO parcels (code, sender, recipient, weight_g, postcode)
			VALUES ($1, $2, $3, $4, $5) ON CONFLICT (code) DO NOTHING RETURNING created_at`,
			code, req.Sender, req.Recipient, req.WeightG, req.Postcode).Scan(&created)
		if errors.Is(err, pgx.ErrNoRows) {
			continue // code collision
		}
		if err != nil {
			h.dbError(w, r, "create", err)
			return
		}
		writeJSON(w, http.StatusCreated, map[string]any{"code": code, "status": "registered", "created_at": created})
		return
	}
	writeErr(w, http.StatusInternalServerError, "could not allocate a tracking code")
}

// ---- scans ----

var transitions = map[string][]string{
	"registered":       {"received"},
	"received":         {"in_transit", "returned"},
	"in_transit":       {"in_transit", "out_for_delivery", "returned"},
	"out_for_delivery": {"delivered", "in_transit", "returned"},
	"returned":         {"received"},
	"delivered":        {},
}

func allowed(from, to string) bool {
	for _, s := range transitions[from] {
		if s == to {
			return true
		}
	}
	return false
}

type scanReq struct {
	Depot  string `json:"depot"`
	Status string `json:"status"`
}

func (h *parcelHandlers) scan(w http.ResponseWriter, r *http.Request) {
	code := r.PathValue("code")
	var req scanReq
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&req); err != nil {
		writeJSON(w, http.StatusUnprocessableEntity, map[string]any{"errors": map[string]string{"body": "invalid JSON"}})
		return
	}
	errs := map[string]string{}
	if strings.TrimSpace(req.Depot) == "" {
		errs["depot"] = "required"
	}
	if _, ok := transitions[req.Status]; !ok || req.Status == "registered" {
		errs["status"] = "must be one of received, in_transit, out_for_delivery, delivered, returned"
	}
	if len(errs) > 0 {
		writeJSON(w, http.StatusUnprocessableEntity, map[string]any{"errors": errs})
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), h.cfg.DBQueryTimeout)
	defer cancel()
	conn, err := h.acquire(ctx)
	if err != nil {
		h.dbError(w, r, "scan", err)
		return
	}
	defer conn.Release()
	tx, err := conn.Begin(ctx)
	if err != nil {
		h.dbError(w, r, "scan", err)
		return
	}
	defer tx.Rollback(context.WithoutCancel(ctx))
	var id int64
	var current string
	err = tx.QueryRow(ctx, `SELECT id, status FROM parcels WHERE code = $1 FOR UPDATE`, code).Scan(&id, &current)
	if errors.Is(err, pgx.ErrNoRows) {
		writeErr(w, http.StatusNotFound, "parcel not found")
		return
	}
	if err != nil {
		h.dbError(w, r, "scan", err)
		return
	}
	if !allowed(current, req.Status) {
		writeErr(w, http.StatusConflict, fmt.Sprintf("cannot go from %s to %s", current, req.Status))
		return
	}
	var at time.Time
	if err = tx.QueryRow(ctx, `INSERT INTO scans (parcel_id, depot, status) VALUES ($1, $2, $3) RETURNING scanned_at`,
		id, req.Depot, req.Status).Scan(&at); err == nil {
		_, err = tx.Exec(ctx, `UPDATE parcels SET status = $2,
			delivered_at = CASE WHEN $2 = 'delivered' THEN $3 ELSE delivered_at END WHERE id = $1`, id, req.Status, at)
	}
	if err == nil {
		err = tx.Commit(ctx)
	}
	if err != nil {
		h.dbError(w, r, "scan", err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"code": code, "status": req.Status, "depot": req.Depot, "scanned_at": at})
}

// ---- lookup ----

type scanOut struct {
	Depot     string    `json:"depot"`
	Status    string    `json:"status"`
	ScannedAt time.Time `json:"scanned_at"`
}

func (h *parcelHandlers) lookup(w http.ResponseWriter, r *http.Request) {
	code := r.PathValue("code")
	ctx, cancel := context.WithTimeout(r.Context(), h.cfg.DBQueryTimeout)
	defer cancel()
	conn, err := h.acquire(ctx)
	if err != nil {
		h.dbError(w, r, "lookup", err)
		return
	}
	defer conn.Release()
	var (
		id                                  int64
		sender, recipient, postcode, status string
		weight                              int
		created                             time.Time
		delivered                           *time.Time
	)
	err = conn.QueryRow(ctx, `SELECT id, sender, recipient, weight_g, postcode, status, created_at, delivered_at
		FROM parcels WHERE code = $1`, code).Scan(&id, &sender, &recipient, &weight, &postcode, &status, &created, &delivered)
	if errors.Is(err, pgx.ErrNoRows) {
		writeErr(w, http.StatusNotFound, "parcel not found")
		return
	}
	if err != nil {
		h.dbError(w, r, "lookup", err)
		return
	}
	rows, err := conn.Query(ctx, `SELECT depot, status, scanned_at FROM scans WHERE parcel_id = $1 ORDER BY id`, id)
	if err != nil {
		h.dbError(w, r, "lookup", err)
		return
	}
	scans, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (scanOut, error) {
		var s scanOut
		return s, row.Scan(&s.Depot, &s.Status, &s.ScannedAt)
	})
	if err != nil {
		h.dbError(w, r, "lookup", err)
		return
	}
	if scans == nil {
		scans = []scanOut{}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"code": code, "sender": sender, "recipient": recipient, "weight_g": weight, "postcode": postcode,
		"status": status, "created_at": created, "delivered_at": delivered, "scans": scans,
	})
}

// ---- export ----

// export streams every parcel delivered in a month as CSV. Rows go straight
// from the cursor to the client, flushed every flushEvery rows, so memory
// does not grow with the export. A complete export ends with the trailers
// X-Export-Complete: true and X-Export-Rows; an export that cannot finish is
// aborted (no terminating chunk), so a client never sees a clean EOF on a
// truncated file.
func (h *parcelHandlers) export(w http.ResponseWriter, r *http.Request) {
	const flushEvery = 1000
	month := r.URL.Query().Get("month")
	from, err := time.Parse("2006-01", month)
	if err != nil {
		writeJSON(w, http.StatusUnprocessableEntity, map[string]any{"errors": map[string]string{"month": "must be YYYY-MM"}})
		return
	}
	to := from.AddDate(0, 1, 0)
	ctx := r.Context()
	log := h.logger.With("request_id", requestID(ctx), "month", month)

	conn, err := h.acquire(ctx)
	if err != nil {
		h.dbError(w, r, "export", err)
		return
	}
	defer conn.Release()
	// Canceling qctx before rows.Close stops the query; otherwise Close
	// reads every remaining row of an aborted export.
	qctx, qcancel := context.WithCancel(ctx)
	rows, err := conn.Query(qctx, `SELECT code, sender, recipient, weight_g, postcode, created_at, delivered_at
		FROM parcels WHERE status = 'delivered' AND delivered_at >= $1 AND delivered_at < $2
		ORDER BY delivered_at, id`, from, to)
	if err != nil {
		qcancel()
		h.dbError(w, r, "export", err)
		return
	}
	defer rows.Close()
	defer qcancel()

	w.Header().Set("Content-Type", "text/csv")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="delivered-%s.csv"`, month))
	w.Header().Set("Trailer", "X-Export-Complete, X-Export-Rows")
	rc := http.NewResponseController(w)
	cw := csv.NewWriter(w)
	_ = cw.Write([]string{"code", "sender", "recipient", "weight_g", "postcode", "created_at", "delivered_at"})

	start := time.Now()
	var n int64
	abort := func(reason string, err error) {
		log.Error("export aborted", "reason", reason, "rows_sent", n, "duration", time.Since(start).String(), "err", err)
		panic(http.ErrAbortHandler)
	}
	stopping := h.server.Stopping()
	var (
		code, sender, recipient, postcode string
		weight                            int
		created, delivered                time.Time
		rec                               = make([]string, 7)
	)
	for rows.Next() {
		if h.cfg.ExportOnShutdown == ExportCut {
			select {
			case <-stopping:
				abort("shutdown (PARCEL_EXPORT_ON_SHUTDOWN=cut)", nil)
			default:
			}
		}
		if err := rows.Scan(&code, &sender, &recipient, &weight, &postcode, &created, &delivered); err != nil {
			abort("scan", err)
		}
		rec[0], rec[1], rec[2], rec[3], rec[4] = code, sender, recipient, strconv.Itoa(weight), postcode
		rec[5], rec[6] = created.UTC().Format(time.RFC3339), delivered.UTC().Format(time.RFC3339)
		_ = cw.Write(rec)
		n++
		if n%flushEvery == 0 {
			cw.Flush()
			if err := cw.Error(); err != nil {
				abort(h.writeFailReason(), err)
			}
			if err := rc.Flush(); err != nil {
				abort(h.writeFailReason(), err)
			}
		}
	}
	if err := rows.Err(); err != nil {
		reason := "database error"
		var pgErr *pgconn.PgError
		if ctx.Err() != nil {
			reason = h.writeFailReason()
		} else if errors.As(err, &pgErr) {
			reason = "database error " + pgErr.Code
		}
		abort(reason, err)
	}
	cw.Flush()
	if err := cw.Error(); err != nil {
		abort(h.writeFailReason(), err)
	}
	w.Header().Set("X-Export-Complete", "true")
	w.Header().Set("X-Export-Rows", strconv.FormatInt(n, 10))
	log.Info("export finished", "rows_sent", n, "duration", time.Since(start).String())
}

func (h *parcelHandlers) writeFailReason() string {
	if h.server.closing.Load() {
		return "stop deadline reached, connection closed by the server"
	}
	return "client disconnected or write failed"
}
