// Command parcel-api is the Parcel Desk service: parcel registration, scan
// events, tracking lookups and a streaming CSV export of delivered parcels,
// on Postgres.
//
// Services are registered in this order: admin server (contract: first so it
// stops last), Postgres pool, migrations, API server, materialized view
// refresher, then the debug services from the harness.
package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"strings"
	"time"

	"github.com/Izmno/groundwork/app"
	"github.com/Izmno/groundwork/conf"

	"github.com/Izmno/groundwork-tests/harness/faults"
)

// Config is the parcel-api configuration. Variables start with PARCEL_.
type Config struct {
	HTTPAddr              string        `env:"HTTP_ADDR" default:":8080" desc:"API listen address"`
	HTTPReadHeaderTimeout time.Duration `env:"HTTP_READ_HEADER_TIMEOUT" default:"5s" desc:"Time allowed to read request headers"`
	HTTPWriteTimeout      time.Duration `env:"HTTP_WRITE_TIMEOUT" default:"5m" desc:"Time allowed to write a response; must cover the longest export (0 disables)"`
	AdminAddr             string        `env:"ADMIN_ADDR" default:":9090" desc:"Admin listen address (health, readiness, vars, debug)"`

	DBURL            string        `env:"DB_URL" conf:"required,secret" desc:"Postgres connection URL"`
	DBMaxConns       int32         `env:"DB_MAX_CONNS" default:"20" desc:"Maximum open connections in the pool"`
	DBConnectTimeout time.Duration `env:"DB_CONNECT_TIMEOUT" default:"5s" desc:"Timeout for one connection attempt"`
	DBConnectRetry   time.Duration `env:"DB_CONNECT_RETRY" default:"60s" desc:"How long startup keeps retrying an unreachable database before giving up"`
	DBQueryTimeout   time.Duration `env:"DB_QUERY_TIMEOUT" default:"1s" desc:"Database budget for one lookup, create or scan request"`
	DBAcquireTimeout time.Duration `env:"DB_ACQUIRE_TIMEOUT" default:"500ms" desc:"Longest wait for a free pool connection before answering 503"`

	ExportOnShutdown ExportMode    `env:"EXPORT_ON_SHUTDOWN" default:"finish" desc:"What running exports do on shutdown: finish (until the stop deadline) or cut (at once, logged)"`
	RefreshInterval  time.Duration `env:"REFRESH_INTERVAL" default:"60s" desc:"Interval between refreshes of the daily counts view"`

	LogLevel  slog.Level `env:"LOG_LEVEL" desc:"Log level"`
	LogFormat LogFormat  `env:"LOG_FORMAT" default:"json" desc:"Log format: json or text"`

	StartTimeout time.Duration `env:"START_TIMEOUT" desc:"Per-service start timeout (0 means none, the groundwork default)"`
	StopTimeout  time.Duration `env:"STOP_TIMEOUT" default:"20s" desc:"Per-service stop timeout"`
	DrainDelay   time.Duration `env:"DRAIN_DELAY" default:"5s" desc:"Wait between the shutdown request and stopping services, while readiness reports 503"`

	DebugPoolFirst bool `env:"DEBUG_POOL_FIRST" desc:"Register the API server before the pool, so the pool stops first (tests only)"`

	Debug faults.Config `env:",inline"`
}

// ExportMode is the shutdown behaviour of running exports.
type ExportMode string

const (
	ExportFinish ExportMode = "finish"
	ExportCut    ExportMode = "cut"
)

// UnmarshalText validates the mode so a typo is reported by conf.Load with
// every other problem.
func (m *ExportMode) UnmarshalText(b []byte) error {
	switch v := ExportMode(strings.ToLower(string(b))); v {
	case ExportFinish, ExportCut:
		*m = v
		return nil
	}
	return fmt.Errorf("invalid export mode %q (want finish or cut)", b)
}

// LogFormat is json or text.
type LogFormat string

// UnmarshalText validates the format.
func (f *LogFormat) UnmarshalText(b []byte) error {
	switch v := LogFormat(strings.ToLower(string(b))); v {
	case "json", "text":
		*f = v
		return nil
	}
	return fmt.Errorf("invalid log format %q (want json or text)", b)
}

var confOpts = []conf.Option{conf.Prefix("PARCEL"), conf.Strict()}

func main() {
	if faults.ConfigCommand[Config](os.Args, confOpts...) {
		return
	}
	app.Main(run)
}

func newLogger(cfg Config) *slog.Logger {
	opts := &slog.HandlerOptions{Level: cfg.LogLevel}
	if cfg.LogFormat == "text" {
		return slog.New(slog.NewTextHandler(os.Stdout, opts))
	}
	return slog.New(slog.NewJSONHandler(os.Stdout, opts))
}

func run(ctx context.Context, a *app.App) error {
	cfg, err := conf.Load[Config](confOpts...)
	if err != nil {
		return err
	}
	logger := newLogger(cfg)
	slog.SetDefault(logger)

	// app.Main builds the App before the config is loaded, so options that
	// come from config are applied to it afterwards.
	for _, opt := range []app.Option{
		app.WithLogger(logger),
		app.WithStartTimeout(cfg.StartTimeout),
		app.WithStopTimeout(cfg.StopTimeout),
		app.WithDrainDelay(cfg.DrainDelay),
	} {
		opt(a)
	}

	db := &database{cfg: cfg, logger: logger}
	api := &httpServer{
		name:              "api",
		addr:              cfg.HTTPAddr,
		readHeaderTimeout: cfg.HTTPReadHeaderTimeout,
		writeTimeout:      cfg.HTTPWriteTimeout,
		logger:            logger,
	}
	parcels := &parcelHandlers{db: db, cfg: cfg, logger: logger, server: api}
	api.handler = withDrainClose(a, withRequestLog(logger, withRecover(logger, parcels.routes())))

	adminMux := newAdminMux(a, db)
	admin := &httpServer{name: "admin", addr: cfg.AdminAddr, readHeaderTimeout: 5 * time.Second, logger: logger,
		handler: withRecover(logger, adminMux)}

	a.Add(admin)
	if cfg.DebugPoolFirst {
		// Wrong order on purpose (P2 watch item): the pool stops before the
		// API server that still uses it.
		a.Add(api)
		a.Add(db)
		a.Add(&migrations{db: db, logger: logger})
	} else {
		a.Add(db)
		a.Add(&migrations{db: db, logger: logger})
		a.Add(api)
	}
	a.Add(app.RunFunc("daily-counts-refresher", db.refreshLoop))
	inj := faults.Register(a, cfg.Debug)
	adminMux.Handle("/debug/", inj.Handler())

	err = a.Run(ctx)
	faults.AfterRun(cfg.Debug, err)
	return err
}
