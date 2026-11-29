// Command ledger-combined runs the ledger API and the outbox relay in one
// process (check L4). The stop order api, relay, nats-producer, ledger-db,
// admin comes from registration order alone.
package main

import (
	"context"
	"os"
	"time"

	"github.com/Izmno/groundwork/app"
	"github.com/Izmno/groundwork/conf"

	"github.com/Izmno/groundwork-tests/harness/faults"
	"github.com/Izmno/groundwork-tests/scenarios/ledger-relay/internal/ledger"
	"github.com/Izmno/groundwork-tests/scenarios/ledger-relay/internal/platform"
	"github.com/Izmno/groundwork-tests/scenarios/ledger-relay/internal/relay"
)

// Config is read from LEDGER_* variables; the relay's are LEDGER_RELAY_*.
type Config struct {
	HTTPAddr       string        `default:":8080" desc:"API listen address"`
	AdminAddr      string        `default:":9090" desc:"Admin listen address (health, readiness, stats, debug)"`
	DB             platform.DB   `desc:"Ledger database"`
	IdempotencyTTL time.Duration `default:"24h" desc:"How long an Idempotency-Key replays its original response"`
	Relay          relay.Config  `desc:"Outbox relay"`

	platform.Lifecycle `env:",inline"`
	Debug              faults.Config `env:",inline"`
	WrongOrder         bool          `env:"DEBUG_WRONG_ORDER" desc:"Register the DB pool last (check L4b, tests only)"`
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
	pool, err := platform.NewPool("ledger-db", cfg.DB)
	if err != nil {
		return err
	}
	nc, err := platform.Connect("ledger-combined", cfg.Relay.Broker, logger)
	if err != nil {
		return err
	}
	prod, err := relay.NewProducer(nc, cfg.Relay.PublishTimeout, logger)
	if err != nil {
		return err
	}
	r := &relay.Relay{Cfg: cfg.Relay, DB: pool.Pool, Producer: prod, Logger: logger}
	api := &ledger.API{DB: pool.Pool, TTL: cfg.IdempotencyTTL}

	admin := platform.Admin(a, map[string]platform.Check{"db": pool.Ping, "broker": platform.NATSCheck(nc)})
	admin.HandleFunc("GET /stats", r.Stats)

	a.Add(platform.NewHTTPServer("admin", cfg.AdminAddr, admin))
	if !cfg.WrongOrder {
		a.Add(pool)
	}
	a.Add(app.FromCloser("nats-producer", prod))
	a.Add(app.RunFunc("relay", r.Run))
	a.Add(platform.NewHTTPServer("api", cfg.HTTPAddr, api.Handler()))
	if cfg.WrongOrder {
		a.Add(pool) // wrong: stops first, while api and relay still use it
	}
	admin.Handle("/debug/", faults.Register(a, cfg.Debug).Handler())

	err = a.Run(ctx)
	faults.AfterRun(cfg.Debug, err)
	return err
}
