// Command totals-consumer applies ledger events to per-merchant daily
// totals in its own database and serves them.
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
	"github.com/Izmno/groundwork-tests/scenarios/ledger-relay/internal/totals"
)

// Config is the consumer configuration. Variables start with TOTALS_.
type Config struct {
	HTTPAddr  string `env:"HTTP_ADDR" default:":8080" desc:"Totals API listen address"`
	AdminAddr string `env:"ADMIN_ADDR" default:":9090" desc:"Admin listen address (health, readiness, stats, debug)"`

	DBDSN            string        `env:"DB_DSN" conf:"required,secret" desc:"Postgres DSN of the totals database"`
	DBMaxConns       int           `env:"DB_MAX_CONNS" default:"8" desc:"Maximum pool connections"`
	DBConnectTimeout time.Duration `env:"DB_CONNECT_TIMEOUT" default:"30s" desc:"How long Start waits for the database"`

	Totals totals.Config `env:",inline"`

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

	db := platform.NewPG("totals-db", cfg.DBDSN, cfg.DBMaxConns, cfg.DBConnectTimeout, logger)
	pool := func() *pgxpool.Pool { return db.Pool }
	nc, err := platform.Connect(cfg.Totals.Broker, "totals-consumer", logger)
	if err != nil {
		return err
	}
	js, err := jetstream.New(nc)
	if err != nil {
		return err
	}
	c := &totals.Consumer{Cfg: cfg.Totals, Pool: pool, JS: js, Logger: logger}

	admin := platform.AdminMux(a, map[string]platform.Check{
		"totals-db": db.Ping,
		"broker": func(context.Context) error {
			if !nc.IsConnected() {
				return errors.New("not connected")
			}
			return nil
		},
	})
	admin.HandleFunc("GET /stats", func(w http.ResponseWriter, _ *http.Request) {
		ledger.WriteJSON(w, http.StatusOK, map[string]any{
			"fetched": c.Stats.Fetched.Load(), "applied": c.Stats.Applied.Load(), "duplicates": c.Stats.Duplicates.Load(),
			"violations": c.Stats.Violations.Load(), "apply_attempts": c.Stats.ApplyAttempts.Load(),
			"apply_failures": c.Stats.ApplyFailures.Load(), "acked": c.Stats.Acked.Load(), "failing": c.Failing(),
		})
	})

	a.Add(platform.NewHTTPServer("admin", cfg.AdminAddr, admin, logger))
	a.Add(db)
	a.Add(app.FromCloser("nats", closerFunc(func() error { nc.Close(); return nil })))
	a.Add(app.RunFunc("consumer", c.Run))
	a.Add(platform.NewHTTPServer("api", cfg.HTTPAddr, totals.TotalsHandler(pool, logger), logger))
	inj := faults.Register(a, cfg.Debug)
	admin.Handle("/debug/", inj.Handler())

	err = a.Run(ctx)
	faults.AfterRun(cfg.Debug, err)
	return err
}

type closerFunc func() error

func (f closerFunc) Close() error { return f() }
