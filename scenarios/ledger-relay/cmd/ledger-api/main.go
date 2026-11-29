// Command ledger-api serves charges and refunds. Each one updates the card
// balance and inserts an outbox event in the same transaction.
package main

import (
	"context"
	"net/http"
	"os"
	"time"

	"github.com/Izmno/groundwork/app"
	"github.com/Izmno/groundwork/conf"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Izmno/groundwork-tests/harness/faults"
	"github.com/Izmno/groundwork-tests/scenarios/ledger-relay/internal/ledger"
	"github.com/Izmno/groundwork-tests/scenarios/ledger-relay/internal/platform"
)

// Config is the ledger-api configuration. Variables start with LEDGER_.
type Config struct {
	HTTPAddr  string `env:"HTTP_ADDR" default:":8080" desc:"API listen address"`
	AdminAddr string `env:"ADMIN_ADDR" default:":9090" desc:"Admin listen address (health, readiness, stats, debug)"`

	DBDSN            string        `env:"DB_DSN" conf:"required,secret" desc:"Postgres DSN of the ledger database"`
	DBMaxConns       int           `env:"DB_MAX_CONNS" default:"20" desc:"Maximum pool connections"`
	DBConnectTimeout time.Duration `env:"DB_CONNECT_TIMEOUT" default:"30s" desc:"How long Start waits for the database"`

	IdempotencyTTL time.Duration `default:"24h" desc:"How long an Idempotency-Key replays its first response"`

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
	api := &ledger.API{Pool: func() *pgxpool.Pool { return db.Pool }, TTL: cfg.IdempotencyTTL, Logger: logger}

	admin := platform.AdminMux(a, map[string]platform.Check{"ledger-db": db.Ping})
	admin.HandleFunc("GET /stats", func(w http.ResponseWriter, _ *http.Request) {
		ledger.WriteJSON(w, http.StatusOK, map[string]int64{
			"charges": api.Stats.Charges.Load(), "refunds": api.Stats.Refunds.Load(),
			"replays": api.Stats.Replays.Load(), "rejected": api.Stats.Rejected.Load(), "errors": api.Stats.Errors.Load(),
		})
	})

	// Registration order is the stop order reversed: admin stops last so
	// readiness stays observable, the API stops before the pool it uses.
	a.Add(platform.NewHTTPServer("admin", cfg.AdminAddr, admin, logger))
	a.Add(db)
	a.Add(platform.NewHTTPServer("api", cfg.HTTPAddr, api.Handler(), logger))
	inj := faults.Register(a, cfg.Debug)
	admin.Handle("/debug/", inj.Handler())

	err = a.Run(ctx)
	faults.AfterRun(cfg.Debug, err)
	return err
}
