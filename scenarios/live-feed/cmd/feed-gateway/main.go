// Command feed-gateway fans match events out to browsers over Server-Sent
// Events.
//
// GET /matches/{id}/stream is the SSE stream. Events come from the Redis
// channel match:{id}; a reconnecting client sends Last-Event-ID and gets the
// missed events from the Redis stream stream:match:{id}. On shutdown every
// client gets `event: reconnect` with a retry hint, spread over
// CLOSE_WINDOW, so they move to another replica without a reconnect storm.
package main

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"time"

	"github.com/Izmno/groundwork/app"
	"github.com/Izmno/groundwork/conf"
	"github.com/redis/go-redis/v9"

	"github.com/Izmno/groundwork-tests/harness/faults"
	"github.com/Izmno/groundwork-tests/scenarios/live-feed/internal/svc"
)

// Config is the gateway configuration. Variables start with GATEWAY_.
type Config struct {
	HTTPAddr       string        `env:"HTTP_ADDR" default:":8080" desc:"Stream listen address"`
	AdminAddr      string        `env:"ADMIN_ADDR" default:":9090" desc:"Admin listen address (health, readiness, debug)"`
	ReplicaID      string        `env:"REPLICA_ID" default:"gateway" desc:"Name of this replica, sent to clients and logged"`
	RedisAddr      string        `conf:"required" desc:"Redis host:port"`
	RedisPassword  string        `conf:"secret" desc:"Redis password"`
	Heartbeat      time.Duration `default:"15s" desc:"Interval of the SSE heartbeat comment"`
	MaxConns       int           `default:"20000" desc:"Open streams above which new streams get 503 with Retry-After"`
	ReplaySize     int64         `default:"500" desc:"Most events replayed to a client that reconnects with Last-Event-ID"`
	ClientBuffer   int           `default:"256" desc:"Events queued per client before it counts as slow and is dropped"`
	WriteTimeout   time.Duration `default:"10s" desc:"A write to one client that takes longer drops that client"`
	CloseWindow    time.Duration `default:"10s" desc:"On shutdown, streams are ended over this window to spread reconnects"`
	ReconnectRetry time.Duration `default:"1s" desc:"Base retry hint sent with the reconnect event; each client gets up to twice this, with jitter"`
	LogLevel       slog.Level    `desc:"Log level"`

	StartTimeout time.Duration `desc:"Per-service start timeout (0 means none, the groundwork default)"`
	StopTimeout  time.Duration `default:"15s" desc:"Per-service stop timeout"`
	DrainDelay   time.Duration `default:"2s" desc:"Wait between the shutdown request and stopping services; new streams get 503 meanwhile"`

	Debug faults.Config `env:",inline"`
}

var confOpts = []conf.Option{conf.Prefix("GATEWAY"), conf.Strict()}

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
	if cfg.MaxConns <= 0 || cfg.ClientBuffer <= 0 || cfg.Heartbeat <= 0 {
		return fmt.Errorf("GATEWAY_MAX_CONNS, GATEWAY_CLIENT_BUFFER and GATEWAY_HEARTBEAT must be positive")
	}
	logger := svc.Logger(cfg.LogLevel).With("replica", cfg.ReplicaID)
	slog.SetDefault(logger)
	svc.Apply(a,
		app.WithLogger(logger),
		app.WithStartTimeout(cfg.StartTimeout),
		app.WithStopTimeout(cfg.StopTimeout),
		app.WithDrainDelay(cfg.DrainDelay),
	)

	g := &gateway{cfg: cfg, log: logger}
	g.hub = newHub(cfg, logger)
	g.draining = svc.WatchDraining(a, 50*time.Millisecond, func() {
		logger.Info("draining: new streams are refused", "open_streams", g.open.Load())
	})

	admin := http.NewServeMux()
	admin.HandleFunc("GET /healthz", svc.Healthz)
	admin.HandleFunc("GET /readyz", func(w http.ResponseWriter, r *http.Request) {
		status, body := g.readiness(a)
		w.WriteHeader(status)
		_, _ = fmt.Fprintln(w, body)
	})
	admin.HandleFunc("GET /stats", g.stats)
	api := http.NewServeMux()
	api.HandleFunc("GET /matches/{id}/stream", g.stream)
	api.HandleFunc("GET /matches/{id}/latest", g.latest)

	a.Add(&svc.HTTPServer{Service: "admin", Addr: cfg.AdminAddr, Handler: admin, Logger: logger})
	a.Add(&redisService{g: g})
	a.Add(g.hub)
	a.Add(&svc.HTTPServer{Service: "streams", Addr: cfg.HTTPAddr, Handler: api, Logger: logger, BeforeShutdown: g.endStreams})
	inj := faults.Register(a, cfg.Debug)
	admin.Handle("/debug/", inj.Handler())

	err = a.Run(ctx)
	faults.AfterRun(cfg.Debug, err)
	return err
}

// redisService owns the Redis client used for replay (the hub has its own
// pub/sub connection).
type redisService struct{ g *gateway }

func (s *redisService) Name() string { return "redis" }

func (s *redisService) Start(ctx context.Context) error {
	c := redis.NewClient(&redis.Options{
		Addr: s.g.cfg.RedisAddr, Password: s.g.cfg.RedisPassword,
		PoolSize: 64, MaxRetries: 2,
	})
	if err := c.Ping(ctx).Err(); err != nil {
		_ = c.Close()
		return fmt.Errorf("redis: %w", err)
	}
	s.g.rdb = c
	s.g.hub.rdb = c
	return nil
}

func (s *redisService) Stop(context.Context) error { return s.g.rdb.Close() }
