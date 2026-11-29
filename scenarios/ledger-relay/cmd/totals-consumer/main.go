// Command totals-consumer applies ledger events to per-merchant daily
// totals in its own database and serves them.
package main

import (
	"context"
	"os"

	"github.com/Izmno/groundwork/app"
	"github.com/Izmno/groundwork/conf"
	"github.com/nats-io/nats.go/jetstream"

	"github.com/Izmno/groundwork-tests/harness/faults"
	"github.com/Izmno/groundwork-tests/scenarios/ledger-relay/internal/platform"
	"github.com/Izmno/groundwork-tests/scenarios/ledger-relay/internal/totals"
)

// Config is read from TOTALS_* variables.
type Config struct {
	HTTPAddr  string          `default:":8080" desc:"API listen address"`
	AdminAddr string          `default:":9090" desc:"Admin listen address (health, readiness, stats, debug)"`
	DB        platform.DB     `desc:"Totals database"`
	Broker    platform.Broker `env:",inline"`
	Consumer  totals.Settings `env:",inline"`

	platform.Lifecycle `env:",inline"`
	Debug              faults.Config `env:",inline"`
}

var confOpts = []conf.Option{conf.Prefix("TOTALS"), conf.Strict()}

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
	pool, err := platform.NewPool("totals-db", cfg.DB)
	if err != nil {
		return err
	}
	nc, err := platform.Connect("totals-consumer", cfg.Broker, logger)
	if err != nil {
		return err
	}
	js, err := jetstream.New(nc)
	if err != nil {
		return err
	}
	c := &totals.Consumer{S: cfg.Consumer, DB: pool.Pool, JS: js, Logger: logger}

	admin := platform.Admin(a, map[string]platform.Check{"db": pool.Ping, "broker": platform.NATSCheck(nc)})
	admin.HandleFunc("GET /stats", c.Stats)

	a.Add(platform.NewHTTPServer("admin", cfg.AdminAddr, admin))
	a.Add(pool)
	a.Add(app.FromCloser("nats", closer{nc}))
	a.Add(app.RunFunc("consumer", c.Run))
	a.Add(platform.NewHTTPServer("api", cfg.HTTPAddr, totals.Handler(pool.Pool)))
	admin.Handle("/debug/", faults.Register(a, cfg.Debug).Handler())

	err = a.Run(ctx)
	faults.AfterRun(cfg.Debug, err)
	return err
}

// closer adapts *nats.Conn (whose Close returns nothing) to io.Closer.
type closer struct{ nc interface{ Close() } }

func (c closer) Close() error { c.nc.Close(); return nil }
