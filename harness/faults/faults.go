// Package faults implements the fault-injection contract that the common
// checks rely on. A scenario service embeds Config in its own config struct,
// calls Register after adding its own services, mounts Handler on its admin
// server, and calls AfterRun when app.Run returns.
//
// Everything here is test scaffolding. It does not count towards a
// scenario's extra-code ledger.
package faults

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"runtime"
	"sync"
	"time"

	"github.com/Izmno/groundwork/app"
	"github.com/Izmno/groundwork/conf"
)

// Config holds the debug knobs. Embed it in a service config with
// `env:",inline"` so the variables become <PREFIX>_DEBUG_*.
type Config struct {
	Faults     bool          `env:"DEBUG_FAULTS" desc:"Enable fault injection endpoints and knobs (tests only)"`
	StartDelay time.Duration `env:"DEBUG_START_DELAY" desc:"A debug service whose Start blocks this long, honouring its context"`
	LateStart  time.Duration `env:"DEBUG_LATE_START" desc:"A debug service whose Start ignores its context, sleeps this long, then opens DEBUG_LATE_ADDR"`
	LateAddr   string        `env:"DEBUG_LATE_ADDR" default:":9099" desc:"Listen address opened by the late-start debug service"`
	Linger     time.Duration `env:"DEBUG_LINGER" desc:"Keep the process alive this long after app.Run returns"`
	SlowStops  int           `env:"DEBUG_SLOW_STOPS" desc:"Number of debug services whose Stop is slow"`
	SlowStop   time.Duration `env:"DEBUG_SLOW_STOP" default:"20s" desc:"How long each slow debug service takes to stop, honouring its context"`
}

// Injector is the running set of debug services. Its Handler serves the
// /debug/ endpoints.
type Injector struct {
	cfg Config

	mu        sync.Mutex
	workerCtx context.Context
	exit      chan struct{}
	fail      chan error
	panicNow  chan struct{}
}

// Register adds the debug services to a. Call it after the service's own
// Add calls, so a slow or late start happens after real services started.
// It returns nil when faults are disabled; a nil *Injector serves 404s.
func Register(a *app.App, cfg Config) *Injector {
	if !cfg.Faults {
		return nil
	}
	in := &Injector{
		cfg:      cfg,
		exit:     make(chan struct{}),
		fail:     make(chan error, 1),
		panicNow: make(chan struct{}, 1),
	}
	a.Add(app.RunFunc("debug-worker", in.work))
	for i := range cfg.SlowStops {
		a.Add(&slowStop{name: fmt.Sprintf("debug-slow-stop-%d", i+1), d: cfg.SlowStop})
	}
	if cfg.StartDelay > 0 {
		a.Add(&startDelay{d: cfg.StartDelay})
	}
	if cfg.LateStart > 0 {
		a.Add(&lateStart{d: cfg.LateStart, addr: cfg.LateAddr})
	}
	return in
}

func (in *Injector) work(ctx context.Context) error {
	in.mu.Lock()
	in.workerCtx = ctx
	in.mu.Unlock()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-in.exit:
		slog.Info("debug-worker returning nil on request")
		return nil
	case err := <-in.fail:
		return err
	case <-in.panicNow:
		panic("debug-worker: injected panic")
	}
}

func (in *Injector) ctx() context.Context {
	in.mu.Lock()
	defer in.mu.Unlock()
	return in.workerCtx
}

// Handler serves the fault endpoints under /debug/. Mount it on the admin
// server: mux.Handle("/debug/", injector.Handler()).
func (in *Injector) Handler() http.Handler {
	mux := http.NewServeMux()
	if in == nil {
		mux.HandleFunc("/debug/", http.NotFound)
		return mux
	}
	mux.HandleFunc("POST /debug/panic", func(http.ResponseWriter, *http.Request) {
		panic("debug: injected handler panic")
	})
	mux.HandleFunc("POST /debug/panic-go", func(w http.ResponseWriter, _ *http.Request) {
		go func() { panic("debug: injected bare goroutine panic") }()
		w.WriteHeader(http.StatusAccepted)
	})
	mux.HandleFunc("POST /debug/panic-appgo", func(w http.ResponseWriter, _ *http.Request) {
		ctx := in.ctx()
		if ctx == nil {
			http.Error(w, "worker not running", http.StatusConflict)
			return
		}
		app.Go(ctx, func() error { panic("debug: injected app.Go panic") })
		w.WriteHeader(http.StatusAccepted)
	})
	mux.HandleFunc("POST /debug/panic-worker", func(w http.ResponseWriter, _ *http.Request) {
		select {
		case in.panicNow <- struct{}{}:
		default:
		}
		w.WriteHeader(http.StatusAccepted)
	})
	mux.HandleFunc("POST /debug/worker-exit", func(w http.ResponseWriter, _ *http.Request) {
		in.mu.Lock()
		select {
		case <-in.exit:
		default:
			close(in.exit)
		}
		in.mu.Unlock()
		w.WriteHeader(http.StatusAccepted)
	})
	mux.HandleFunc("POST /debug/fail", func(w http.ResponseWriter, _ *http.Request) {
		select {
		case in.fail <- errors.New("debug: injected worker failure"):
		default:
		}
		w.WriteHeader(http.StatusAccepted)
	})
	mux.HandleFunc("POST /debug/fail-after", func(w http.ResponseWriter, r *http.Request) {
		d, err := time.ParseDuration(r.URL.Query().Get("d"))
		if err != nil {
			http.Error(w, "d must be a duration", http.StatusBadRequest)
			return
		}
		ctx := in.ctx()
		if ctx == nil {
			http.Error(w, "worker not running", http.StatusConflict)
			return
		}
		time.AfterFunc(d, func() {
			app.Fail(ctx, errors.New("debug: injected failure via app.Fail"))
		})
		w.WriteHeader(http.StatusAccepted)
	})
	return mux
}

// AfterRun logs the exit line the checks look for (with the goroutine
// count) and lingers when DEBUG_LINGER is set. Call it right after
// app.Run returns, before returning from the app.Main function.
func AfterRun(cfg Config, runErr error) {
	slog.Info("exit", "goroutines", runtime.NumGoroutine(), "err", runErr)
	if cfg.Faults && cfg.Linger > 0 {
		time.Sleep(cfg.Linger)
	}
}

// ConfigCommand handles `<binary> config markdown|dotenv`. It prints the
// generated documentation and returns true when it handled the command.
func ConfigCommand[T any](args []string, opts ...conf.Option) bool {
	if len(args) < 3 || args[1] != "config" {
		return false
	}
	var (
		out string
		err error
	)
	switch args[2] {
	case "markdown":
		out, err = conf.Markdown[T](opts...)
	case "dotenv":
		out, err = conf.DotEnv[T](opts...)
	default:
		err = fmt.Errorf("unknown config format %q (want markdown or dotenv)", args[2])
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	fmt.Print(out)
	return true
}

type startDelay struct{ d time.Duration }

func (s *startDelay) Name() string { return "debug-start-delay" }

func (s *startDelay) Start(ctx context.Context) error {
	t := time.NewTimer(s.d)
	defer t.Stop()
	select {
	case <-t.C:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (s *startDelay) Stop(context.Context) error { return nil }

type lateStart struct {
	d    time.Duration
	addr string
	ln   net.Listener
}

func (s *lateStart) Name() string { return "debug-late-start" }

func (s *lateStart) Start(context.Context) error {
	time.Sleep(s.d) // deliberately ignores ctx
	ln, err := net.Listen("tcp", s.addr)
	if err != nil {
		return err
	}
	s.ln = ln
	slog.Info("debug-late-start opened listener", "addr", s.addr)
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			_ = c.Close()
		}
	}()
	return nil
}

func (s *lateStart) Stop(context.Context) error {
	if s.ln == nil {
		return nil
	}
	return s.ln.Close()
}

type slowStop struct {
	name string
	d    time.Duration
}

func (s *slowStop) Name() string                { return s.name }
func (s *slowStop) Start(context.Context) error { return nil }

func (s *slowStop) Stop(ctx context.Context) error {
	t := time.NewTimer(s.d)
	defer t.Stop()
	select {
	case <-t.C:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}
