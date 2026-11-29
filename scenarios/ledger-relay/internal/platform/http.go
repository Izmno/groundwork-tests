// Package platform holds the non-business code every ledger-relay binary
// needs: an http.Server service, a pgx pool service, a NATS connection,
// logger setup, readiness handlers, and a context-aware backoff. All of it
// is counted in the extra-code ledger (LEDGER.md).
package platform

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"time"

	"github.com/Izmno/groundwork/app"
)

// HTTPServer adapts http.Server to app.Service: it listens in Start so a
// port error fails startup, serves on a goroutine that reports unexpected
// errors with app.Fail, and shuts down gracefully in Stop.
type HTTPServer struct {
	name    string
	addr    string
	handler http.Handler
	logger  *slog.Logger
	srv     *http.Server
}

// NewHTTPServer returns an HTTP service. The handler may be filled in after
// this call, as long as it happens before Run.
func NewHTTPServer(name, addr string, handler http.Handler, logger *slog.Logger) *HTTPServer {
	return &HTTPServer{name: name, addr: addr, handler: handler, logger: logger}
}

func (s *HTTPServer) Name() string { return s.name }

func (s *HTTPServer) Start(ctx context.Context) error {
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

func (s *HTTPServer) Stop(ctx context.Context) error {
	return s.srv.Shutdown(ctx)
}

// Check is one readiness dependency.
type Check func(ctx context.Context) error

// AdminMux returns a mux with /healthz and /readyz. /readyz is 200 only
// when the app is running and every check passes within one second.
func AdminMux(a *app.App, checks map[string]Check) *http.ServeMux {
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
