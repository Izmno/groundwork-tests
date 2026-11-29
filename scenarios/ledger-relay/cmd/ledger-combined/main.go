// Command ledger-combined is the L4 variant: ledger-api and the relay in
// one binary, so the stop order (HTTP server, relay, producer, DB pool)
// must come out right from registration order alone.
package main

import (
	"context"
	"errors"
	"net/http"
	"os"
	"time"

	"github.com/Izmno/groundwork/app"
	"github.com/Izmno/groundwork/conf"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/nats-io/nats.go/jetstream"

	"github.com/Izmno/groundwork-tests/harness/faults"
	"github.com/Izmno/groundwork-tests/scenarios/ledger-relay/internal/ledger"
	"github.com/Izmno/groundwork-tests/scenarios/ledger-relay/internal/platform"
	"github.com/Izmno/groundwork-tests/scenarios/ledger-relay/internal/relay"
)

// Config is the combined configuration. Variables start with LEDGER_; the
// relay's are LEDGER_RELAY_*.
type Config struct {
	HTTPAddr  string `env:"HTTP_ADDR" default:":8080" desc:"API listen address"`
	AdminAddr string `env:"ADMIN_ADDR" default:":9090" desc:"Admin listen address (health, readiness, stats, debug)"`

	DBDSN            string        `env:"DB_DSN" conf:"required,secret" desc:"Postgres DSN of the ledger database"`
	DBMaxConns       int           `env:"DB_MAX_CONNS" default:"24" desc:"Maximum pool connections"`
	DBConnectTimeout time.Duration `env:"DB_CONNECT_TIMEOUT" default:"30s" desc:"How long Start waits for the database"`

	IdempotencyTTL time.Duration `default:"24h" desc:"How long an Idempotency-Key replays its first response"`

	Relay relay.Config `env:"RELAY"`

	// WrongOrder registers the DB pool last, so it stops first. L4 uses it
	// to see whether a wrong registration order is detectable.
	WrongOrder bool `env:"DEBUG_WRONG_ORDER" desc:"Register the DB pool last (tests only)"`

	platform.Lifecycle `env:",inline"`
	Debug              faults.Config `env:",inline"`
}

var confOpts = []conf.Option{conf.Prefix("LEDGER"), conf.Strict()}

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
	logger := platform.Setup(a, cfg.Lifecycle)

	db := platform.NewPG("ledger-db", cfg.DBDSN, cfg.DBMaxConns, cfg.DBConnectTimeout, logger)
	pool := func() *pgxpool.Pool { return db.Pool }
	nc, err := platform.Connect(cfg.Relay.Broker, "ledger-combined", logger)
	if err != nil {
		return err
	}
	js, err := jetstream.New(nc, jetstream.WithPublishAsyncTimeout(cfg.Relay.PublishTimeout))
	if err != nil {
		return err
	}
	producer := &relay.Producer{NC: nc, JS: js, Logger: logger}
	r := &relay.Relay{Cfg: cfg.Relay, Pool: pool, JS: js, Logger: logger}
	api := &ledger.API{Pool: pool, TTL: cfg.IdempotencyTTL, Logger: logger}

	admin := platform.AdminMux(a, map[string]platform.Check{
		"ledger-db": db.Ping,
		"broker": func(context.Context) error {
			if !nc.IsConnected() {
				return errors.New("not connected")
			}
			return nil
		},
	})
	admin.HandleFunc("GET /stats", func(w http.ResponseWriter, _ *http.Request) {
		ledger.WriteJSON(w, http.StatusOK, map[string]any{
			"charges": api.Stats.Charges.Load(), "errors": api.Stats.Errors.Load(),
			"batches": r.Stats.Batches.Load(), "published": r.Stats.Published.Load(),
			"failed_batches": r.Stats.FailedBatches.Load(),
		})
	})

	// Desired stop order: api, relay, producer, DB pool, admin. Registration
	// order is the only tool groundwork offers, so register in reverse.
	a.Add(platform.NewHTTPServer("admin", cfg.AdminAddr, admin, logger))
	if !cfg.WrongOrder {
		a.Add(db)
	}
	a.Add(app.FromCloser("nats-producer", producer))
	a.Add(app.RunFunc("relay", r.Run))
	a.Add(platform.NewHTTPServer("api", cfg.HTTPAddr, api.Handler(), logger))
	if cfg.WrongOrder {
		a.Add(db)
	}
	inj := faults.Register(a, cfg.Debug)
	admin.Handle("/debug/", inj.Handler())

	err = a.Run(ctx)
	faults.AfterRun(cfg.Debug, err)
	return err
}
