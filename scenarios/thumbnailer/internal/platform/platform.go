// Package platform is the non-business code both Thumbnailer services share:
// logger setup, applying config-driven app options, an http.Server service,
// health and readiness handlers, and a retry helper for dependencies that are
// not up yet. Every piece is listed in the extra-code ledger.
package platform

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"os"
	"sort"
	"strings"
	"time"

	"github.com/Izmno/groundwork/app"
)

// Lifecycle holds the contract fields every service config embeds.
type Lifecycle struct {
	StartTimeout time.Duration `desc:"Per-service start timeout (0 means none, the groundwork default)"`
	StopTimeout  time.Duration `default:"15s" desc:"Per-service stop timeout"`
	DrainDelay   time.Duration `default:"0s" desc:"Wait between the shutdown request and stopping services"`
}

// Setup builds the JSON logger, makes it the default, and applies the
// config-driven options to an App that app.Main already built.
func Setup(a *app.App, level slog.Level, lc Lifecycle) *slog.Logger {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: level}))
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

// HTTPServer adapts http.Server to app.Service: listen in Start so a port
// error fails startup, serve on a goroutine, Shutdown in Stop.
type HTTPServer struct {
	name    string
	addr    string
	handler http.Handler
	logger  *slog.Logger
	srv     *http.Server
}

// NewHTTPServer returns an HTTP service.
func NewHTTPServer(name, addr string, h http.Handler, logger *slog.Logger) *HTTPServer {
	return &HTTPServer{name: name, addr: addr, handler: h, logger: logger}
}

func (s *HTTPServer) Name() string { return s.name }

func (s *HTTPServer) Start(ctx context.Context) error {
	ln, err := net.Listen("tcp", s.addr)
	if err != nil {
		return err
	}
	// The start context is canceled when Start returns if a start timeout
	// is set (groundwork bug C13), so keep only its values.
	base := context.WithoutCancel(ctx)
	s.srv = &http.Server{
		Handler:           s.handler,
		ReadHeaderTimeout: 5 * time.Second,
		ErrorLog:          slog.NewLogLogger(s.logger.Handler(), slog.LevelError),
		BaseContext:       func(net.Listener) context.Context { return base },
	}
	go func() {
		if err := s.srv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			app.Fail(base, err)
		}
	}()
	return nil
}

func (s *HTTPServer) Stop(ctx context.Context) error { return s.srv.Shutdown(ctx) }

// Check reports whether one dependency is usable.
type Check func(ctx context.Context) error

// Health registers /healthz and /readyz on mux. Readiness requires the app to
// be running and every check to pass within 800ms.
func Health(mux *http.ServeMux, a *app.App, checks map[string]Check) {
	names := make([]string, 0, len(checks))
	for n := range checks {
		names = append(names, n)
	}
	sort.Strings(names)
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("ok\n")) })
	mux.HandleFunc("GET /readyz", func(w http.ResponseWriter, r *http.Request) {
		if s := a.State(); s != app.StateRunning {
			http.Error(w, s.String(), http.StatusServiceUnavailable)
			return
		}
		// Run the checks in parallel and stop waiting at the deadline: a
		// client that ignores its context (nats.go's IsConnected waits on the
		// connection lock while a write to a frozen server is stuck) must not
		// hang the probe.
		ctx, cancel := context.WithTimeout(r.Context(), 800*time.Millisecond)
		defer cancel()
		type result struct {
			name string
			err  error
		}
		results := make(chan result, len(names))
		for _, n := range names {
			go func() { results <- result{n, checks[n](ctx)} }()
		}
		pending := map[string]bool{}
		for _, n := range names {
			pending[n] = true
		}
		var bad []string
	collect:
		for len(pending) > 0 {
			select {
			case res := <-results:
				delete(pending, res.name)
				if res.err != nil {
					bad = append(bad, res.name+": "+res.err.Error())
				}
			case <-ctx.Done():
				for n := range pending {
					bad = append(bad, n+": no answer within 800ms")
				}
				break collect
			}
		}
		sort.Strings(bad)
		if len(bad) > 0 {
			http.Error(w, strings.Join(bad, "\n"), http.StatusServiceUnavailable)
			return
		}
		_, _ = w.Write([]byte("ready\n"))
	})
}

// Retry calls fn until it succeeds, ctx ends, or limit passes. It is used in
// Start so a service can come up before its dependencies are reachable.
func Retry(ctx context.Context, logger *slog.Logger, what string, limit time.Duration, fn func(ctx context.Context) error) error {
	ctx, cancel := context.WithTimeout(ctx, limit)
	defer cancel()
	wait := 250 * time.Millisecond
	for attempt := 1; ; attempt++ {
		err := fn(ctx)
		if err == nil {
			return nil
		}
		if ctx.Err() != nil {
			return errors.Join(errors.New(what+": giving up"), err)
		}
		logger.Warn("dependency not ready, retrying", "dependency", what, "attempt", attempt, "err", err)
		select {
		case <-ctx.Done():
		case <-time.After(wait):
		}
		wait = min(wait*2, 4*time.Second)
	}
}
