// Package platform holds the non-business plumbing shared by the Ledger
// Relay binaries: logging, lifecycle options, HTTP servers, the admin
// server, the Postgres pool service, the NATS connection and a small
// state-change logger. Everything here is counted in the extra-code ledger.
package platform

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"runtime/debug"
	"strings"
	"sync"
	"time"

	"github.com/Izmno/groundwork/app"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/nats-io/nats.go"
)

// Lifecycle is the part of every config that tunes groundwork and logging.
type Lifecycle struct {
	LogLevel     slog.Level    `desc:"Log level (debug, info, warn, error)"`
	StartTimeout time.Duration `desc:"Per-service start timeout (0 means none)"`
	StopTimeout  time.Duration `default:"15s" desc:"Per-service stop timeout"`
	DrainDelay   time.Duration `desc:"Wait between the shutdown request and stopping services, while /readyz reports 503"`
}

// Setup builds the JSON logger and applies the config-driven options to an
// App that app.Main already built.
func Setup(a *app.App, lc Lifecycle) *slog.Logger {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: lc.LogLevel}))
	slog.SetDefault(logger)
	for _, opt := range []app.Option{
		app.WithLogger(logger),
		app.WithStartTimeout(lc.StartTimeout),
		app.WithStopTimeout(lc.StopTimeout),
		app.WithDrainDelay(lc.DrainDelay),
	} {
		opt(a)
	}
	return logger
}

// ---- HTTP ----

// HTTPServer adapts http.Server to app.Service: listen in Start, serve on
// a goroutine, Shutdown in Stop.
type HTTPServer struct {
	name, addr string
	handler    http.Handler
	srv        *http.Server
}

func NewHTTPServer(name, addr string, h http.Handler) *HTTPServer {
	return &HTTPServer{name: name, addr: addr, handler: Recover(h)}
}

func (s *HTTPServer) Name() string { return s.name }

func (s *HTTPServer) Start(ctx context.Context) error {
	ln, err := net.Listen("tcp", s.addr)
	if err != nil {
		return err
	}
	logger := app.Logger(ctx)
	s.srv = &http.Server{
		Handler:           s.handler,
		ReadHeaderTimeout: 5 * time.Second,
		ErrorLog:          slog.NewLogLogger(logger.Handler(), slog.LevelError),
		BaseContext:       func(net.Listener) context.Context { return context.WithoutCancel(ctx) },
	}
	go func() {
		if err := s.srv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			app.Fail(ctx, fmt.Errorf("%s: %w", s.name, err))
		}
	}()
	return nil
}

func (s *HTTPServer) Stop(ctx context.Context) error { return s.srv.Shutdown(ctx) }

// Recover logs a handler panic as one structured line with the stack and
// then aborts the response the way net/http would.
func Recover(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if v := recover(); v != nil {
				if v == http.ErrAbortHandler {
					panic(v)
				}
				slog.Error("handler panic", "method", r.Method, "path", r.URL.Path,
					"panic", fmt.Sprint(v), "stack", string(debug.Stack()))
				panic(http.ErrAbortHandler)
			}
		}()
		h.ServeHTTP(w, r)
	})
}

// Check is one readiness dependency.
type Check func(context.Context) error

// Admin returns the admin mux: /healthz, /readyz (app state plus checks)
// and whatever the caller adds (/stats, /debug/).
func Admin(a *app.App, checks map[string]Check) *http.ServeMux {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("ok\n")) })
	mux.HandleFunc("GET /readyz", func(w http.ResponseWriter, r *http.Request) {
		if s := a.State(); s != app.StateRunning {
			http.Error(w, s.String(), http.StatusServiceUnavailable)
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), time.Second)
		defer cancel()
		for name, c := range checks {
			if err := c(ctx); err != nil {
				http.Error(w, name+": "+err.Error(), http.StatusServiceUnavailable)
				return
			}
		}
		_, _ = w.Write([]byte("ready\n"))
	})
	return mux
}

// ---- Postgres ----

// DB is the Postgres part of a config.
type DB struct {
	DSN            string        `conf:"required,secret" desc:"Postgres connection string"`
	ConnectTimeout time.Duration `default:"5s" desc:"Timeout for opening one connection, and for the startup ping"`
	MaxConns       int32         `default:"20" desc:"Maximum pool size"`
}

// Pool is the pool as a service. The pool object exists from NewPool on
// (pgxpool connects lazily) so other services can hold it whatever the
// registration order; Start pings it and Stop closes it.
type Pool struct {
	name    string
	timeout time.Duration
	*pgxpool.Pool
}

func NewPool(name string, c DB) (*Pool, error) {
	pc, err := pgxpool.ParseConfig(c.DSN)
	if err != nil {
		// pgx's parse errors can quote the DSN; never pass them on.
		return nil, errors.New("invalid DB_DSN (not shown, it is secret)")
	}
	pc.MaxConns = c.MaxConns
	pc.ConnConfig.ConnectTimeout = c.ConnectTimeout
	p, err := pgxpool.NewWithConfig(context.Background(), pc)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", name, err)
	}
	return &Pool{name: name, timeout: c.ConnectTimeout, Pool: p}, nil
}

func (p *Pool) Name() string { return p.name }

func (p *Pool) Start(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, p.timeout)
	defer cancel()
	if err := p.Ping(ctx); err != nil {
		return fmt.Errorf("%s: %w", p.name, err)
	}
	return nil
}

func (p *Pool) Stop(context.Context) error {
	p.Close()
	return nil
}

// ---- NATS ----

// Broker is the NATS part of a config.
type Broker struct {
	Brokers     []string `conf:"required" desc:"NATS servers as host:port, comma-separated"`
	BrokerToken string   `conf:"secret" desc:"NATS auth token"`
}

// Connect opens a NATS connection that keeps retrying in the background,
// so it never fails at startup and can be registered with app.FromCloser.
// Publishing while disconnected fails at once instead of buffering.
func Connect(name string, b Broker, logger *slog.Logger) (*nats.Conn, error) {
	urls := make([]string, len(b.Brokers))
	for i, h := range b.Brokers {
		urls[i] = "nats://" + strings.TrimSpace(h)
	}
	opts := []nats.Option{
		nats.Name(name),
		nats.RetryOnFailedConnect(true),
		nats.MaxReconnects(-1),
		nats.ReconnectWait(250 * time.Millisecond),
		nats.ReconnectBufSize(-1),
		nats.Timeout(2 * time.Second),
		nats.DisconnectErrHandler(func(_ *nats.Conn, err error) {
			logger.Warn("broker disconnected", "err", errString(err))
		}),
		nats.ReconnectHandler(func(*nats.Conn) { logger.Info("broker reconnected") }),
	}
	if b.BrokerToken != "" {
		opts = append(opts, nats.Token(b.BrokerToken))
	}
	return nats.Connect(strings.Join(urls, ","), opts...)
}

func errString(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

// NATSCheck is a readiness check for a connection.
func NATSCheck(nc *nats.Conn) Check {
	return func(context.Context) error {
		if !nc.IsConnected() {
			return errors.New("not connected")
		}
		return nil
	}
}

// ---- logging state changes ----

// Flapper logs once when an operation starts failing and once when it
// succeeds again, instead of once per attempt.
type Flapper struct {
	mu                 sync.Mutex
	failing            bool
	since              time.Time
	count              int
	failMsg, recovered string
	logger             *slog.Logger
}

func NewFlapper(logger *slog.Logger, failMsg, recoveredMsg string) *Flapper {
	return &Flapper{logger: logger, failMsg: failMsg, recovered: recoveredMsg}
}

func (f *Flapper) Fail(err error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.count++
	if !f.failing {
		f.failing, f.since = true, time.Now()
		f.logger.Error(f.failMsg, "err", err.Error())
	}
}

func (f *Flapper) OK() {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.failing {
		f.logger.Info(f.recovered, "failed_attempts", f.count, "after", time.Since(f.since).Round(time.Millisecond).String())
		f.failing, f.count = false, 0
	}
}

// Backoff is an exponential backoff with a cap.
type Backoff struct {
	Min, Max time.Duration
	cur      time.Duration
}

func (b *Backoff) Next() time.Duration {
	if b.cur == 0 {
		b.cur = b.Min
	} else {
		b.cur = min(b.cur*2, b.Max)
	}
	return b.cur
}

func (b *Backoff) Reset() { b.cur = 0 }

// Sleep waits d or until ctx is done; it reports whether d elapsed.
func Sleep(ctx context.Context, d time.Duration) bool {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-t.C:
		return true
	case <-ctx.Done():
		return false
	}
}

// JSON writes v as a JSON response.
func JSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = jsonEncode(w, v)
}
