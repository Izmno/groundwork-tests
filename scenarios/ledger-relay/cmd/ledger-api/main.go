// Command ledger-api serves charges and refunds on prepaid cards. Each
// operation updates the balance and writes an outbox row in one
// transaction.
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
)

// Config is read from LEDGER_* variables.
type Config struct {
	HTTPAddr       string        `default:":8080" desc:"API listen address"`
	AdminAddr      string        `default:":9090" desc:"Admin listen address (health, readiness, debug)"`
	DB             platform.DB   `desc:"Ledger database"`
	IdempotencyTTL time.Duration `default:"24h" desc:"How long an Idempotency-Key replays its original response"`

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
	platform.Setup(a, cfg.Lifecycle)
	pool, err := platform.NewPool("ledger-db", cfg.DB)
	if err != nil {
		return err
	}
	api := &ledger.API{DB: pool.Pool, TTL: cfg.IdempotencyTTL}
	admin := platform.Admin(a, map[string]platform.Check{"db": pool.Ping})

	a.Add(platform.NewHTTPServer("admin", cfg.AdminAddr, admin))
	a.Add(pool)
	a.Add(platform.NewHTTPServer("api", cfg.HTTPAddr, api.Handler()))
	admin.Handle("/debug/", faults.Register(a, cfg.Debug).Handler())

	err = a.Run(ctx)
	faults.AfterRun(cfg.Debug, err)
	return err
}
