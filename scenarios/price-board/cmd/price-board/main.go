// Command price-board serves current fuel prices for petrol stations from
// Redis, refreshes them from a slow partner API on an interval, and writes
// a nightly snapshot to Postgres. See the scenario README.
package main

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"os"
	"time"
	_ "time/tzdata" // the image has no zoneinfo; PRICE_TZ needs it

	"github.com/Izmno/groundwork/app"
	"github.com/Izmno/groundwork/conf"

	"github.com/Izmno/groundwork-tests/harness/faults"
)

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
	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: cfg.LogLevel})).With("replica", cfg.Replica)
	slog.SetDefault(logger)
	for _, opt := range []app.Option{
		app.WithLogger(logger),
		app.WithStartTimeout(cfg.StartTimeout),
		app.WithStopTimeout(cfg.StopTimeout),
		app.WithDrainDelay(cfg.DrainDelay),
	} {
		opt(a)
	}

	// conf consumed PRICE_PARTNER_KEY_FILE and does not expose where a secret
	// came from, so the path for rotation is read from the environment again.
	key := newRotatingSecret(cfg.PartnerKey, os.Getenv("PRICE_PARTNER_KEY_FILE"))

	m := newMetrics()
	st := newStore(cfg.RedisAddr, cfg.RedisTimeout)
	pg := &pgService{dsn: cfg.PostgresDSN}
	fresh := &freshness{store: st, errLog: newRateLimitedLogger(logger, cfg.ErrorLogInterval)}
	m.dataAge = fresh.Age
	draining := func() bool { return a.State() >= app.StateDraining }
	ref := newRefresher(&cfg, st, key, logger, m, draining)
	snap := &snapshotter{cfg: &cfg, store: st, pg: pg, logger: logger, trigger: make(chan chan error)}
	pub, err := newAPI(&cfg, st, logger, m)
	if err != nil {
		return err
	}

	admin := http.NewServeMux()
	admin.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("ok\n")) })
	// Readiness only follows the app state. A Redis outage does not make the
	// replica unready: it can still answer from the fallback cache, and
	// taking every replica out of rotation at once would turn a degraded
	// service into a full outage.
	admin.HandleFunc("GET /readyz", func(w http.ResponseWriter, _ *http.Request) {
		if s := a.State(); s != app.StateRunning {
			http.Error(w, s.String(), http.StatusServiceUnavailable)
			return
		}
		_, _ = w.Write([]byte("ready\n"))
	})
	admin.Handle("GET /metrics", m)
	admin.HandleFunc("GET /admin/jobs", func(w http.ResponseWriter, r *http.Request) {
		l := &lock{c: st.jobs, key: keyRefLock}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"replica":          cfg.Replica,
			"refresh_running":  ref.running.Load(),
			"refresh_page":     ref.page.Load(),
			"refresh_lock":     l.Holder(r.Context()),
			"snapshot_running": snap.running.Load(),
			"data_age_seconds": fresh.Age(),
		})
	})
	admin.HandleFunc("POST /admin/jobs/refresh", func(w http.ResponseWriter, _ *http.Request) {
		ref.Trigger()
		w.WriteHeader(http.StatusAccepted)
	})
	admin.HandleFunc("POST /admin/jobs/snapshot", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Minute)
		defer cancel()
		if err := snap.Trigger(ctx); err != nil {
			http.Error(w, err.Error(), http.StatusConflict)
			return
		}
		_, _ = w.Write([]byte("snapshot written\n"))
	})

	// Admin first so it stops last; schedulers after the API so they stop
	// before it (and release their locks while Redis is still open).
	a.Add(&httpServer{name: "admin", addr: cfg.AdminAddr, handler: admin, logger: logger})
	a.Add(storeService{st})
	a.Add(pg)
	a.Add(&httpServer{name: "api", addr: cfg.HTTPAddr, handler: pub.routes(), logger: logger})
	a.Add(app.RunFunc("freshness", fresh.Loop))
	a.Add(ref.Service())
	a.Add(app.RunFunc("snapshot-scheduler", snap.Loop))
	inj := faults.Register(a, cfg.Debug)
	admin.Handle("/debug/", inj.Handler())

	err = a.Run(ctx)
	faults.AfterRun(cfg.Debug, err)
	return err
}
