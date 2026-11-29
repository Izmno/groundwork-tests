package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"runtime"
	"runtime/debug"
	"sync"
	"sync/atomic"
	"time"

	"github.com/Izmno/groundwork/app"
)

// httpServer adapts http.Server to app.Service. Stop calls Shutdown with
// most of the stop budget, then closes whatever is still open and waits
// briefly for handlers to return so they release their pool connections
// before the pool stops.
type httpServer struct {
	name              string
	addr              string
	handler           http.Handler
	readHeaderTimeout time.Duration
	writeTimeout      time.Duration
	logger            *slog.Logger

	srv      *http.Server
	inflight sync.WaitGroup
	active   atomic.Int64
	closing  atomic.Bool // Shutdown ran out of time; connections are being closed
	stopping chan struct{}
}

func (s *httpServer) Name() string { return s.name }

func (s *httpServer) Start(ctx context.Context) error {
	ln, err := net.Listen("tcp", s.addr)
	if err != nil {
		return err
	}
	s.stopping = make(chan struct{})
	s.srv = &http.Server{
		Handler:           s.track(s.handler),
		ReadHeaderTimeout: s.readHeaderTimeout,
		WriteTimeout:      s.writeTimeout,
		IdleTimeout:       60 * time.Second,
		ErrorLog:          slog.NewLogLogger(s.logger.Handler(), slog.LevelError),
		// The start context is canceled when Stop begins (and, with a start
		// timeout, right after Start returns), so requests must not inherit
		// its cancellation.
		BaseContext: func(net.Listener) context.Context { return context.WithoutCancel(ctx) },
	}
	s.srv.RegisterOnShutdown(func() { close(s.stopping) })
	go func() {
		if err := s.srv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			app.Fail(ctx, err)
		}
	}()
	return nil
}

// track counts in-flight handlers so Stop can wait for them after Close.
func (s *httpServer) track(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.inflight.Add(1)
		s.active.Add(1)
		defer func() {
			s.active.Add(-1)
			s.inflight.Done()
		}()
		next.ServeHTTP(w, r)
	})
}

// closeMargin is kept from the stop budget to close connections and let
// handlers release resources after a Shutdown that did not finish.
const closeMargin = time.Second

func (s *httpServer) Stop(ctx context.Context) error {
	if s.srv == nil {
		return nil
	}
	sctx := ctx
	if dl, ok := ctx.Deadline(); ok && time.Until(dl) > 2*closeMargin {
		var cancel context.CancelFunc
		sctx, cancel = context.WithDeadline(ctx, dl.Add(-closeMargin))
		defer cancel()
	}
	err := s.srv.Shutdown(sctx)
	if err == nil {
		return nil
	}
	n := s.active.Load()
	s.closing.Store(true)
	s.logger.Warn("http shutdown deadline reached, closing connections", "server", s.name, "active_requests", n)
	_ = s.srv.Close()
	done := make(chan struct{})
	go func() { s.inflight.Wait(); close(done) }()
	select {
	case <-done:
	case <-ctx.Done():
		return fmt.Errorf("%d handlers still running after close: %w", s.active.Load(), ctx.Err())
	}
	return fmt.Errorf("shutdown: %w (closed %d active requests)", err, n)
}

// Stopping is closed when Shutdown begins.
func (s *httpServer) Stopping() <-chan struct{} { return s.stopping }

// ---- middleware ----

type ctxKey int

const requestIDKey ctxKey = 0

func requestID(ctx context.Context) string {
	id, _ := ctx.Value(requestIDKey).(string)
	return id
}

// statusWriter records the status and size of a response.
type statusWriter struct {
	http.ResponseWriter
	status int
	bytes  int64
}

func (w *statusWriter) WriteHeader(code int) {
	if w.status == 0 {
		w.status = code
	}
	w.ResponseWriter.WriteHeader(code)
}

func (w *statusWriter) Write(b []byte) (int, error) {
	if w.status == 0 {
		w.status = http.StatusOK
	}
	n, err := w.ResponseWriter.Write(b)
	w.bytes += int64(n)
	return n, err
}

// Unwrap lets http.ResponseController reach Flush on the real writer.
func (w *statusWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }

// withRequestLog assigns a request ID and logs one JSON line per request.
func withRequestLog(logger *slog.Logger, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := r.Header.Get("X-Request-ID")
		if id == "" || len(id) > 64 {
			var b [8]byte
			_, _ = rand.Read(b[:])
			id = hex.EncodeToString(b[:])
		}
		w.Header().Set("X-Request-ID", id)
		sw := &statusWriter{ResponseWriter: w}
		start := time.Now()
		defer func() {
			status := sw.status
			v := recover()
			if v != nil {
				status = 0 // aborted
			}
			logger.Info("request", "method", r.Method, "path", r.URL.Path, "status", status,
				"duration_ms", float64(time.Since(start).Microseconds())/1000, "bytes", sw.bytes, "request_id", id)
			if v != nil {
				panic(v)
			}
		}()
		next.ServeHTTP(sw, r.WithContext(context.WithValue(r.Context(), requestIDKey, id)))
	})
}

// withRecover logs handler panics through slog with the stack and answers
// 500 when nothing was written. http.ErrAbortHandler passes through: it is
// how a handler aborts a response on purpose.
func withRecover(logger *slog.Logger, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			v := recover()
			if v == nil {
				return
			}
			if v == http.ErrAbortHandler {
				panic(v)
			}
			logger.Error("handler panic", "panic", fmt.Sprint(v), "method", r.Method, "path", r.URL.Path,
				"request_id", requestID(r.Context()), "stack", string(debug.Stack()))
			http.Error(w, `{"error":"internal error"}`, http.StatusInternalServerError)
		}()
		next.ServeHTTP(w, r)
	})
}

// withDrainClose asks clients to close their connection once the app is
// draining, so keep-alive connections are gone by the time Shutdown closes
// idle ones (otherwise a request racing that close sees an EOF or reset).
// groundwork has no drain notification, so this polls App.State.
func withDrainClose(a *app.App, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if a.State() != app.StateRunning {
			w.Header().Set("Connection", "close")
		}
		next.ServeHTTP(w, r)
	})
}

// ---- admin ----

func newAdminMux(a *app.App, db *database) *http.ServeMux {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("ok\n")) })
	mux.HandleFunc("GET /readyz", func(w http.ResponseWriter, r *http.Request) {
		if st := a.State(); st != app.StateRunning {
			http.Error(w, st.String(), http.StatusServiceUnavailable)
			return
		}
		pool, err := db.Pool()
		// A saturated pool is busy, not broken: pinging would queue behind
		// the exports and flip readiness under load, so skip the ping.
		if err == nil && pool.Stat().AcquiredConns() < pool.Stat().MaxConns() {
			ctx, cancel := context.WithTimeout(r.Context(), 500*time.Millisecond)
			err = pool.Ping(ctx)
			cancel()
		}
		if err != nil {
			http.Error(w, "database: "+err.Error(), http.StatusServiceUnavailable)
			return
		}
		_, _ = w.Write([]byte("ready\n"))
	})
	mux.HandleFunc("GET /vars", func(w http.ResponseWriter, _ *http.Request) {
		var ms runtime.MemStats
		runtime.ReadMemStats(&ms)
		v := map[string]any{
			"goroutines": runtime.NumGoroutine(),
			"heap_alloc": ms.HeapAlloc,
			"heap_inuse": ms.HeapInuse,
			"sys":        ms.Sys,
			"state":      a.State().String(),
		}
		if pool, err := db.Pool(); err == nil {
			st := pool.Stat()
			v["pool"] = map[string]any{
				"total": st.TotalConns(), "acquired": st.AcquiredConns(), "idle": st.IdleConns(),
				"max": st.MaxConns(), "empty_acquire": st.EmptyAcquireCount(),
			}
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(v)
	})
	return mux
}
