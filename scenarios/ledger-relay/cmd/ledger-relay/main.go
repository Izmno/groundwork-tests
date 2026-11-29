// Command ledger-relay publishes outbox rows to NATS JetStream. Several
// replicas can run at once.
package main

import (
	"context"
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

// Config is the relay configuration. Variables start with RELAY_.
type Config struct {
	AdminAddr string `env:"ADMIN_ADDR" default:":9090" desc:"Admin listen address (health, readiness, stats, debug)"`

	DBDSN            string        `env:"DB_DSN" conf:"required,secret" desc:"Postgres DSN of the ledger database (outbox)"`
	DBMaxConns       int           `env:"DB_MAX_CONNS" default:"4" desc:"Maximum pool connections"`
	DBConnectTimeout time.Duration `env:"DB_CONNECT_TIMEOUT" default:"30s" desc:"How long Start waits for the database"`

	// A named field, not an embedded one: embedding promotes Validate to
	// Config and conf then runs it twice (see FINDINGS.md).
	Relay relay.Config `env:",inline"`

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

	db := platform.NewPG("ledger-db", cfg.DBDSN, cfg.DBMaxConns, cfg.DBConnectTimeout, logger)
	// FromCloser wants an already-open io.Closer, so the connection is made
	// here, outside the lifecycle. It does not block: it retries in the
	// background until the broker answers.
	nc, err := platform.Connect(cfg.Relay.Broker, "ledger-relay", logger)
	if err != nil {
		return err
	}
	js, err := jetstream.New(nc, jetstream.WithPublishAsyncTimeout(cfg.Relay.PublishTimeout))
	if err != nil {
		return err
	}
	producer := &relay.Producer{NC: nc, JS: js, Logger: logger}
	r := &relay.Relay{Cfg: cfg.Relay, Pool: func() *pgxpool.Pool { return db.Pool }, JS: js, Logger: logger}

	admin := platform.AdminMux(a, map[string]platform.Check{
		"ledger-db": db.Ping,
		"broker": func(context.Context) error {
			if !nc.IsConnected() {
				return errNotConnected
			}
			return nil
		},
	})
	admin.HandleFunc("GET /stats", func(w http.ResponseWriter, _ *http.Request) {
		ledger.WriteJSON(w, http.StatusOK, relayStats(r))
	})
	if cfg.Debug.Faults {
		admin.HandleFunc("POST /debug/crash-after-publish", func(w http.ResponseWriter, _ *http.Request) {
			r.ArmCrashAfterPublish()
			w.WriteHeader(http.StatusAccepted)
		})
	}

	// Stop order is the reverse: relay loop, then producer flush, then the
	// DB pool, then admin.
	a.Add(platform.NewHTTPServer("admin", cfg.AdminAddr, admin, logger))
	a.Add(db)
	a.Add(app.FromCloser("nats-producer", producer))
	a.Add(app.RunFunc("relay", r.Run))
	inj := faults.Register(a, cfg.Debug)
	admin.Handle("/debug/", inj.Handler())

	err = a.Run(ctx)
	faults.AfterRun(cfg.Debug, err)
	return err
}

type notConnected struct{}

func (notConnected) Error() string { return "not connected" }

var errNotConnected = notConnected{}

func relayStats(r *relay.Relay) map[string]any {
	return map[string]any{
		"batches": r.Stats.Batches.Load(), "published": r.Stats.Published.Load(), "marked": r.Stats.Marked.Load(),
		"failed_batches": r.Stats.FailedBatches.Load(), "empty_polls": r.Stats.Empty.Load(), "failing": r.Failing(),
	}
}
