// Command canary is the smallest service that follows the harness
// fault-injection contract. It exists to test the harness itself and to
// show scenario authors what the contract looks like in a real main.
//
// It serves GET /hello on the API port (bearer token required) and checks a
// Redis dependency over plain TCP for readiness.
package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/Izmno/groundwork/app"
	"github.com/Izmno/groundwork/conf"

	"github.com/Izmno/groundwork-tests/harness/faults"
)

// Config is the canary configuration. Variables start with CANARY_.
type Config struct {
	HTTPAddr  string     `env:"HTTP_ADDR" default:":8080" desc:"API listen address"`
	AdminAddr string     `env:"ADMIN_ADDR" default:":9090" desc:"Admin listen address (health, readiness, debug)"`
	RedisAddr string     `conf:"required" desc:"Redis host:port used for the readiness check"`
	APIToken  string     `env:"API_TOKEN" conf:"required,secret" desc:"Bearer token required by GET /hello"`
	LogLevel  slog.Level `desc:"Log level"`

	StartTimeout time.Duration `desc:"Per-service start timeout (0 means none, the groundwork default)"`
	StopTimeout  time.Duration `default:"15s" desc:"Per-service stop timeout"`
	DrainDelay   time.Duration `default:"0s" desc:"Wait between the shutdown request and stopping services"`

	Debug faults.Config `env:",inline"`
}

var confOpts = []conf.Option{conf.Prefix("CANARY"), conf.Strict()}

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
	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: cfg.LogLevel}))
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

	api := http.NewServeMux()
	api.HandleFunc("GET /hello", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+cfg.APIToken {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]string{"hello": "world"})
	})
	api.HandleFunc("GET /slow", func(w http.ResponseWriter, r *http.Request) {
		d, _ := time.ParseDuration(r.URL.Query().Get("d"))
		select {
		case <-time.After(d):
		case <-r.Context().Done():
		}
		_, _ = w.Write([]byte("ok\n"))
	})

	admin := http.NewServeMux()
	admin.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("ok\n")) })
	admin.HandleFunc("GET /readyz", func(w http.ResponseWriter, r *http.Request) {
		if s := a.State(); s != app.StateRunning {
			http.Error(w, s.String(), http.StatusServiceUnavailable)
			return
		}
		if err := pingRedis(r.Context(), cfg.RedisAddr); err != nil {
			http.Error(w, "redis: "+err.Error(), http.StatusServiceUnavailable)
			return
		}
		_, _ = w.Write([]byte("ready\n"))
	})

	// Admin first so it stops last and readiness stays observable during
	// the whole shutdown. Debug services last (contract).
	a.Add(&httpServer{name: "admin", addr: cfg.AdminAddr, handler: admin, logger: logger})
	a.Add(&httpServer{name: "api", addr: cfg.HTTPAddr, handler: api, logger: logger})
	inj := faults.Register(a, cfg.Debug)
	admin.Handle("/debug/", inj.Handler())

	err = a.Run(ctx)
	faults.AfterRun(cfg.Debug, err)
	return err
}

// httpServer adapts http.Server to app.Service.
type httpServer struct {
	name    string
	addr    string
	handler http.Handler
	logger  *slog.Logger
	srv     *http.Server
}

func (s *httpServer) Name() string { return s.name }

func (s *httpServer) Start(ctx context.Context) error {
	ln, err := net.Listen("tcp", s.addr)
	if err != nil {
		return err
	}
	s.srv = &http.Server{
		Handler:           s.handler,
		ReadHeaderTimeout: 5 * time.Second,
		ErrorLog:          slog.NewLogLogger(s.logger.Handler(), slog.LevelError),
		BaseContext:       func(net.Listener) context.Context { return context.WithoutCancel(ctx) },
	}
	go func() {
		if err := s.srv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			app.Fail(ctx, err)
		}
	}()
	return nil
}

func (s *httpServer) Stop(ctx context.Context) error {
	return s.srv.Shutdown(ctx)
}

func pingRedis(ctx context.Context, addr string) error {
	ctx, cancel := context.WithTimeout(ctx, time.Second)
	defer cancel()
	var d net.Dialer
	c, err := d.DialContext(ctx, "tcp", addr)
	if err != nil {
		return err
	}
	defer c.Close()
	deadline, _ := ctx.Deadline()
	_ = c.SetDeadline(deadline)
	if _, err := c.Write([]byte("PING\r\n")); err != nil {
		return err
	}
	line, err := bufio.NewReader(c).ReadString('\n')
	if err != nil {
		return err
	}
	if !strings.HasPrefix(line, "+PONG") {
		return errors.New("unexpected reply " + strings.TrimSpace(line))
	}
	return nil
}
