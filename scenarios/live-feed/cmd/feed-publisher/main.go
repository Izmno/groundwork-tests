// Command feed-publisher accepts match events from scorers and publishes
// them to the gateways.
//
// POST /matches/{id}/events (bearer token) validates the event, assigns the
// next sequence number for the match in Postgres, appends the event to the
// Redis stream stream:match:{id} (capped at STREAM_LENGTH entries, entry ID
// "<seq>-0") and publishes it on the Redis channel match:{id}.
package main

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/Izmno/groundwork/app"
	"github.com/Izmno/groundwork/conf"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"

	"github.com/Izmno/groundwork-tests/harness/faults"
	"github.com/Izmno/groundwork-tests/scenarios/live-feed/internal/svc"
)

// Config is the publisher configuration. Variables start with PUBLISHER_.
type Config struct {
	HTTPAddr      string            `env:"HTTP_ADDR" default:":8080" desc:"API listen address"`
	AdminAddr     string            `env:"ADMIN_ADDR" default:":9090" desc:"Admin listen address (health, readiness, debug)"`
	DatabaseURL   string            `env:"DATABASE_URL" conf:"required,secret" desc:"Postgres connection string (holds the sequence numbers)"`
	RedisAddr     string            `conf:"required" desc:"Redis host:port"`
	RedisPassword string            `conf:"secret" desc:"Redis password"`
	Tokens        map[string]string `conf:"required,secret" desc:"Scorer client ID to bearer token, as id:token,id:token"`
	StreamLength  int64             `default:"500" desc:"Events kept per match in the Redis stream (replay window)"`
	WriteTimeout  time.Duration     `default:"5s" desc:"Budget for one publish (database + Redis), independent of the client connection"`
	LogLevel      slog.Level        `desc:"Log level"`

	StartTimeout time.Duration `desc:"Per-service start timeout (0 means none, the groundwork default)"`
	StopTimeout  time.Duration `default:"15s" desc:"Per-service stop timeout"`
	DrainDelay   time.Duration `default:"0s" desc:"Wait between the shutdown request and stopping services"`

	Debug faults.Config `env:",inline"`
}

var confOpts = []conf.Option{conf.Prefix("PUBLISHER"), conf.Strict()}

func main() {
	if faults.ConfigCommand[Config](os.Args, confOpts...) {
		return
	}
	app.Main(run)
}

func run(ctx context.Context, a *app.App) error {
	cfg, err := conf.Load[Config](confOpts...)
	if err != nil {
		return err
	}
	logger := svc.Logger(cfg.LogLevel)
	svc.Apply(a,
		app.WithLogger(logger),
		app.WithStartTimeout(cfg.StartTimeout),
		app.WithStopTimeout(cfg.StopTimeout),
		app.WithDrainDelay(cfg.DrainDelay),
	)

	p := &publisher{cfg: cfg, log: logger}
	admin := http.NewServeMux()
	admin.HandleFunc("GET /healthz", svc.Healthz)
	admin.HandleFunc("GET /readyz", func(w http.ResponseWriter, r *http.Request) {
		if s := a.State(); s != app.StateRunning {
			http.Error(w, s.String(), http.StatusServiceUnavailable)
			return
		}
		if err := p.ping(r.Context()); err != nil {
			http.Error(w, err.Error(), http.StatusServiceUnavailable)
			return
		}
		_, _ = w.Write([]byte("ready\n"))
	})
	api := http.NewServeMux()
	api.HandleFunc("POST /matches/{id}/events", p.postEvent)
	api.HandleFunc("GET /matches/{id}", p.getMatch)

	a.Add(&svc.HTTPServer{Service: "admin", Addr: cfg.AdminAddr, Handler: admin, Logger: logger})
	a.Add(&pgService{p: p})
	a.Add(&redisService{p: p})
	a.Add(&svc.HTTPServer{Service: "api", Addr: cfg.HTTPAddr, Handler: api, Logger: logger})
	inj := faults.Register(a, cfg.Debug)
	admin.Handle("/debug/", inj.Handler())

	err = a.Run(ctx)
	faults.AfterRun(cfg.Debug, err)
	return err
}

type publisher struct {
	cfg Config
	log *slog.Logger
	db  *pgxpool.Pool
	rdb *redis.Client
}

// pgService owns the Postgres pool.
type pgService struct{ p *publisher }

func (s *pgService) Name() string { return "postgres" }

func (s *pgService) Start(ctx context.Context) error {
	pool, err := pgxpool.New(ctx, s.p.cfg.DatabaseURL)
	if err != nil {
		// pgx parse errors can quote the connection string; keep only the
		// kind of problem.
		return errors.New("postgres: invalid DATABASE_URL")
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return fmt.Errorf("postgres: %w", err)
	}
	s.p.db = pool
	return nil
}

func (s *pgService) Stop(context.Context) error {
	s.p.db.Close()
	return nil
}

// redisService owns the Redis client.
type redisService struct{ p *publisher }

func (s *redisService) Name() string { return "redis" }

func (s *redisService) Start(ctx context.Context) error {
	c := redis.NewClient(&redis.Options{Addr: s.p.cfg.RedisAddr, Password: s.p.cfg.RedisPassword})
	if err := c.Ping(ctx).Err(); err != nil {
		_ = c.Close()
		return fmt.Errorf("redis: %w", err)
	}
	s.p.rdb = c
	return nil
}

func (s *redisService) Stop(context.Context) error { return s.p.rdb.Close() }

func (p *publisher) ping(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, time.Second)
	defer cancel()
	if p.db == nil || p.rdb == nil {
		return errors.New("not started")
	}
	if err := p.db.Ping(ctx); err != nil {
		return fmt.Errorf("postgres: %w", err)
	}
	if err := p.rdb.Ping(ctx).Err(); err != nil {
		return fmt.Errorf("redis: %w", err)
	}
	return nil
}

// Event is what a scorer posts.
type Event struct {
	Type   string `json:"type"`
	Minute int    `json:"minute"`
	Team   string `json:"team,omitempty"`
	Player string `json:"player,omitempty"`
	Detail string `json:"detail,omitempty"`
}

var (
	validTypes = map[string]bool{"kickoff": true, "goal": true, "card": true, "substitution": true, "period": true, "final": true, "comment": true}
	matchID    = regexp.MustCompile(`^[a-z0-9-]{1,40}$`)
)

func (e Event) validate() error {
	var errs []string
	if !validTypes[e.Type] {
		errs = append(errs, "type must be one of kickoff, goal, card, substitution, period, final, comment")
	}
	if e.Minute < 0 || e.Minute > 130 {
		errs = append(errs, "minute must be between 0 and 130")
	}
	if len(e.Team) > 64 || len(e.Player) > 64 || len(e.Detail) > 1024 {
		errs = append(errs, "team and player are at most 64 bytes, detail at most 1024")
	}
	if len(errs) > 0 {
		return errors.New(strings.Join(errs, "; "))
	}
	return nil
}

// published is the JSON the gateways forward as SSE data.
type published struct {
	Match string `json:"match"`
	Seq   int64  `json:"seq"`
	TS    int64  `json:"ts"` // publish time, unix nanoseconds
	Event
}

func (p *publisher) auth(r *http.Request) (string, bool) {
	tok, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	if !ok || tok == "" {
		return "", false
	}
	for id, want := range p.cfg.Tokens {
		if subtle.ConstantTimeCompare([]byte(tok), []byte(want)) == 1 {
			return id, true
		}
	}
	return "", false
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func (p *publisher) postEvent(w http.ResponseWriter, r *http.Request) {
	client, ok := p.auth(r)
	if !ok {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "unauthorized"})
		return
	}
	match := r.PathValue("id")
	if !matchID.MatchString(match) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid match id"})
		return
	}
	var ev Event
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&ev); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid JSON: " + err.Error()})
		return
	}
	if err := ev.validate(); err != nil {
		writeJSON(w, http.StatusUnprocessableEntity, map[string]string{"error": err.Error()})
		return
	}
	// The publish must not be cut in half by the client going away or by
	// the server shutting down, so it gets its own budget.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), p.cfg.WriteTimeout)
	defer cancel()
	seq, err := p.publish(ctx, match, ev)
	if err != nil {
		p.log.Error("publish failed", "match", match, "client", client, "err", err)
		w.Header().Set("Retry-After", "1")
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "publish failed"})
		return
	}
	writeJSON(w, http.StatusCreated, map[string]int64{"seq": seq})
}

// publish assigns the next sequence number and appends to the stream while
// holding the match row lock, so stream order equals sequence order. The
// stream append happens before the commit: if it fails, the sequence number
// is rolled back and no gap appears. The next number is one above both the
// stored value and the stream's last ID, so a commit that failed after a
// successful append cannot wedge the match.
func (p *publisher) publish(ctx context.Context, match string, ev Event) (int64, error) {
	tx, err := p.db.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback(context.WithoutCancel(ctx))
	var stored int64
	err = tx.QueryRow(ctx, `INSERT INTO match_seq (match_id, seq) VALUES ($1, 0)
		ON CONFLICT (match_id) DO UPDATE SET match_id = EXCLUDED.match_id
		RETURNING seq`, match).Scan(&stored)
	if err != nil {
		return 0, err
	}
	stream := "stream:match:" + match
	top, err := p.streamTop(ctx, stream)
	if err != nil {
		return 0, err
	}
	seq := max(stored, top) + 1
	data, _ := json.Marshal(published{Match: match, Seq: seq, TS: time.Now().UnixNano(), Event: ev})
	err = p.rdb.XAdd(ctx, &redis.XAddArgs{
		Stream: stream, ID: strconv.FormatInt(seq, 10) + "-0",
		MaxLen: p.cfg.StreamLength, Approx: true,
		Values: []any{"d", data},
	}).Err()
	if err != nil {
		return 0, fmt.Errorf("xadd: %w", err)
	}
	if _, err := tx.Exec(ctx, `UPDATE match_seq SET seq = $2 WHERE match_id = $1`, match, seq); err != nil {
		return 0, err
	}
	if err := tx.Commit(ctx); err != nil {
		return 0, err
	}
	// Pub/sub is the fast path only; gateways backfill gaps from the stream,
	// so a failed PUBLISH is logged, not returned.
	if err := p.rdb.Publish(ctx, "match:"+match, data).Err(); err != nil {
		p.log.Warn("publish to channel failed; gateways will backfill from the stream", "match", match, "seq", seq, "err", err)
	}
	return seq, nil
}

func (p *publisher) streamTop(ctx context.Context, stream string) (int64, error) {
	msgs, err := p.rdb.XRevRangeN(ctx, stream, "+", "-", 1).Result()
	if err != nil || len(msgs) == 0 {
		return 0, err
	}
	ms, _, _ := strings.Cut(msgs[0].ID, "-")
	return strconv.ParseInt(ms, 10, 64)
}

func (p *publisher) getMatch(w http.ResponseWriter, r *http.Request) {
	if _, ok := p.auth(r); !ok {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "unauthorized"})
		return
	}
	var seq int64
	err := p.db.QueryRow(r.Context(), `SELECT seq FROM match_seq WHERE match_id = $1`, r.PathValue("id")).Scan(&seq)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "database unavailable"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]int64{"seq": seq})
}
