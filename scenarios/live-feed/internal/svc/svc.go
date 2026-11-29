// Package svc holds the non-business glue both Live Feed binaries share:
// logger setup, applying config-driven app options, an http.Server adapter
// and readiness helpers. All of it is listed in the extra-code ledger.
package svc

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"os"
	"sync/atomic"
	"time"

	"github.com/Izmno/groundwork/app"
)

// Logger builds the JSON logger, sets it as the default and returns it.
func Logger(level slog.Level) *slog.Logger {
	l := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: level}))
	slog.SetDefault(l)
	return l
}

// Apply applies options to an App that app.Main already built. Config is
// loaded inside the Main function, so config-driven options come late.
func Apply(a *app.App, opts ...app.Option) {
	for _, o := range opts {
		o(a)
	}
}

// HTTPServer adapts http.Server to app.Service: listen in Start (so port
// errors fail startup), Serve on a goroutine, Shutdown in Stop.
type HTTPServer struct {
	Service string
	Addr    string
	Handler http.Handler
	Logger  *slog.Logger
	// BeforeShutdown runs at the start of Stop, before Shutdown. The Live
	// Feed gateway uses it to end its streams; Shutdown never ends them.
	BeforeShutdown func(ctx context.Context)

	srv *http.Server
}

func (s *HTTPServer) Name() string { return s.Service }

func (s *HTTPServer) Start(ctx context.Context) error {
	ln, err := net.Listen("tcp", s.Addr)
	if err != nil {
		return err
	}
	s.srv = &http.Server{
		Handler:           s.Handler,
		ReadHeaderTimeout: 5 * time.Second,
		ErrorLog:          slog.NewLogLogger(s.Logger.Handler(), slog.LevelError),
		BaseContext:       func(net.Listener) context.Context { return context.WithoutCancel(ctx) },
	}
	go func() {
		if err := s.srv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			app.Fail(ctx, err)
		}
	}()
	return nil
}

// Stop runs BeforeShutdown, then Shutdown. If Shutdown runs out of time,
// the remaining connections are closed so Stop does not leave them open.
func (s *HTTPServer) Stop(ctx context.Context) error {
	if s.BeforeShutdown != nil {
		s.BeforeShutdown(ctx)
	}
	err := s.srv.Shutdown(ctx)
	if err != nil {
		_ = s.srv.Close()
	}
	return err
}

// Draining closes a channel once the app leaves StateRunning after having
// reached it. groundwork has no "shutdown started" broadcast, so this polls
// app.State().
type Draining struct {
	ch   chan struct{}
	flag atomic.Bool
}

// WatchDraining starts the poller. It returns immediately.
func WatchDraining(a *app.App, every time.Duration, onDrain func()) *Draining {
	d := &Draining{ch: make(chan struct{})}
	go func() {
		t := time.NewTicker(every)
		defer t.Stop()
		seen := false
		for range t.C {
			st := a.State()
			if st == app.StateRunning {
				seen = true
				continue
			}
			if seen && st >= app.StateDraining {
				d.Trigger(onDrain)
				return
			}
		}
	}()
	return d
}

// Trigger marks draining (idempotent) and runs fn the first time.
func (d *Draining) Trigger(fn func()) {
	if d.flag.CompareAndSwap(false, true) {
		close(d.ch)
		if fn != nil {
			fn()
		}
	}
}

// Done is closed when draining starts.
func (d *Draining) Done() <-chan struct{} { return d.ch }

// Is reports whether draining started.
func (d *Draining) Is() bool { return d.flag.Load() }

// Healthz is the liveness handler.
func Healthz(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("ok\n")) }
