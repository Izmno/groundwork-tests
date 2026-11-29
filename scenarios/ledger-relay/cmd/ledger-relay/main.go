// Command ledger-relay publishes outbox rows to NATS JetStream. Run two or
// more replicas; SKIP LOCKED spreads the rows and per-card order holds.
package main

import (
	"context"
	"os"

	"github.com/Izmno/groundwork/app"
	"github.com/Izmno/groundwork/conf"

	"github.com/Izmno/groundwork-tests/harness/faults"
	"github.com/Izmno/groundwork-tests/scenarios/ledger-relay/internal/platform"
	"github.com/Izmno/groundwork-tests/scenarios/ledger-relay/internal/relay"
)

// Config is read from RELAY_* variables.
type Config struct {
	AdminAddr string       `default:":9090" desc:"Admin listen address (health, readiness, stats, debug)"`
	DB        platform.DB  `desc:"Ledger database (outbox)"`
	Relay     relay.Config `env:",inline"`

	platform.Lifecycle `env:",inline"`
	Debug              faults.Config `env:",inline"`
}

var confOpts = []conf.Option{conf.Prefix("RELAY"), conf.Strict()}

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
	nc, err := platform.Connect("ledger-relay", cfg.Relay.Broker, logger)
	if err != nil {
		return err
	}
	prod, err := relay.NewProducer(nc, cfg.Relay.PublishTimeout, logger)
	if err != nil {
		return err
	}
	r := &relay.Relay{Cfg: cfg.Relay, DB: pool.Pool, Producer: prod, Logger: logger}

	admin := platform.Admin(a, map[string]platform.Check{"db": pool.Ping, "broker": platform.NATSCheck(nc)})
	admin.HandleFunc("GET /stats", r.Stats)

	// Registration order is the stop order reversed: relay stops first,
	// then the producer flushes, then the pool closes, admin last.
	a.Add(platform.NewHTTPServer("admin", cfg.AdminAddr, admin))
	a.Add(pool)
	a.Add(app.FromCloser("nats-producer", prod))
	a.Add(app.RunFunc("relay", r.Run))
	admin.Handle("/debug/", faults.Register(a, cfg.Debug).Handler())
	if cfg.Debug.Faults {
		admin.HandleFunc("POST /debug/crash-after-publish", r.ArmCrash)
	}

	err = a.Run(ctx)
	faults.AfterRun(cfg.Debug, err)
	return err
}
