// Command partner-fake is the slow, flaky partner price API the price-board
// refreshes from. It is a test fixture: latency, error rate and slow pages
// are adjustable at runtime through POST /control, and accepted API keys
// are re-read from a file on every request so tests can rotate them.
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"math/rand/v2"
	"net"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/Izmno/groundwork/app"
	"github.com/Izmno/groundwork/conf"

	"github.com/Izmno/groundwork-tests/harness/faults"
)

// Config is the fake's configuration. Variables start with PARTNER_.
type Config struct {
	HTTPAddr    string        `env:"HTTP_ADDR" default:":8080" desc:"Listen address for the API and /control"`
	KeysFile    string        `conf:"required" desc:"File with the accepted API keys, one per line; re-read on every request"`
	Stations    int           `default:"3000" desc:"Number of stations"`
	PageSize    int           `default:"100" desc:"Stations per page"`
	LatencyMin  time.Duration `default:"1s" desc:"Minimum page latency"`
	LatencyMax  time.Duration `default:"8s" desc:"Maximum page latency"`
	ErrorRate   float64       `default:"0" desc:"Share of pages answered with 500"`
	SlowRate    float64       `default:"0" desc:"Share of pages answered after SlowLatency"`
	SlowLatency time.Duration `default:"10s" desc:"Latency of a slow page"`
}

var confOpts = []conf.Option{conf.Prefix("PARTNER"), conf.Strict()}

// control is the runtime-adjustable behaviour.
type control struct {
	LatencyMin  string  `json:"latency_min"`
	LatencyMax  string  `json:"latency_max"`
	ErrorRate   float64 `json:"error_rate"`
	SlowRate    float64 `json:"slow_rate"`
	SlowLatency string  `json:"slow_latency"`
}

type stats struct {
	Requests     int64            `json:"requests"`
	OK           int64            `json:"ok"`
	Unauthorized int64            `json:"unauthorized"`
	Errors       int64            `json:"errors"`
	Slow         int64            `json:"slow"`
	ByReplica    map[string]int64 `json:"by_replica"`
}

type fake struct {
	cfg  Config
	mu   sync.Mutex
	ctl  control
	st   stats
	gen  atomic.Int64
	base []station
}

type station struct {
	ID        int                `json:"id"`
	Name      string             `json:"name"`
	Lat       float64            `json:"lat"`
	Lon       float64            `json:"lon"`
	Prices    map[string]float64 `json:"prices"`
	UpdatedAt time.Time          `json:"updated_at"`
}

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
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	slog.SetDefault(logger)
	app.WithLogger(logger)(a)

	f := &fake{cfg: cfg, ctl: control{
		LatencyMin: cfg.LatencyMin.String(), LatencyMax: cfg.LatencyMax.String(),
		ErrorRate: cfg.ErrorRate, SlowRate: cfg.SlowRate, SlowLatency: cfg.SlowLatency.String(),
	}, st: stats{ByReplica: map[string]int64{}}}
	f.seed()

	mux := http.NewServeMux()
	mux.HandleFunc("GET /v1/stations", f.page)
	mux.HandleFunc("GET /control", f.getControl)
	mux.HandleFunc("POST /control", f.setControl)
	mux.HandleFunc("POST /control/reset-stats", func(w http.ResponseWriter, _ *http.Request) {
		f.mu.Lock()
		f.st = stats{ByReplica: map[string]int64{}}
		f.mu.Unlock()
	})
	a.Add(&server{addr: cfg.HTTPAddr, handler: mux})
	return a.Run(ctx)
}

// seed builds stations spread over Belgium, deterministically.
func (f *fake) seed() {
	r := rand.New(rand.NewPCG(42, 7))
	f.base = make([]station, f.cfg.Stations)
	for i := range f.base {
		f.base[i] = station{
			ID:   i + 1,
			Name: fmt.Sprintf("Station %04d", i+1),
			Lat:  49.5 + r.Float64()*2.0,
			Lon:  2.6 + r.Float64()*3.7,
		}
	}
}

func (f *fake) accepted(key string) bool {
	b, err := os.ReadFile(f.cfg.KeysFile)
	if err != nil {
		return false
	}
	for _, k := range strings.Split(string(b), "\n") {
		if k = strings.TrimSpace(k); k != "" && k == key {
			return true
		}
	}
	return false
}

func (f *fake) page(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	ctl := f.ctl
	f.st.Requests++
	f.st.ByReplica[r.Header.Get("X-Replica")]++
	f.mu.Unlock()
	count := func(field *int64) { f.mu.Lock(); *field++; f.mu.Unlock() }

	if !f.accepted(strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")) {
		count(&f.st.Unauthorized)
		http.Error(w, "invalid API key", http.StatusUnauthorized)
		return
	}
	p, err := strconv.Atoi(r.URL.Query().Get("page"))
	total := (f.cfg.Stations + f.cfg.PageSize - 1) / f.cfg.PageSize
	if err != nil || p < 1 || p > total {
		http.Error(w, "bad page", http.StatusBadRequest)
		return
	}
	lmin, _ := time.ParseDuration(ctl.LatencyMin)
	lmax, _ := time.ParseDuration(ctl.LatencyMax)
	delay := lmin
	if lmax > lmin {
		delay += rand.N(lmax - lmin)
	}
	roll := rand.Float64()
	fail := roll < ctl.ErrorRate
	if !fail && roll < ctl.ErrorRate+ctl.SlowRate {
		delay, _ = time.ParseDuration(ctl.SlowLatency)
		count(&f.st.Slow)
	}
	select {
	case <-time.After(delay):
	case <-r.Context().Done():
		return
	}
	if fail {
		count(&f.st.Errors)
		http.Error(w, "partner internal error", http.StatusInternalServerError)
		return
	}
	gen := f.gen.Add(1)
	now := time.Now().UTC()
	out := struct {
		Page       int       `json:"page"`
		TotalPages int       `json:"total_pages"`
		Stations   []station `json:"stations"`
	}{Page: p, TotalPages: total}
	for i := (p - 1) * f.cfg.PageSize; i < min(p*f.cfg.PageSize, len(f.base)); i++ {
		s := f.base[i]
		wobble := math.Sin(float64(gen+int64(i))) * 0.05
		s.Prices = map[string]float64{
			"e10":    round3(1.75 + wobble),
			"e5":     round3(1.82 + wobble),
			"diesel": round3(1.69 + wobble),
		}
		s.UpdatedAt = now
		out.Stations = append(out.Stations, s)
	}
	count(&f.st.OK)
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(out)
}

func round3(x float64) float64 { return math.Round(x*1000) / 1000 }

func (f *fake) getControl(w http.ResponseWriter, _ *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	_ = json.NewEncoder(w).Encode(map[string]any{"control": f.ctl, "stats": f.st})
}

func (f *fake) setControl(w http.ResponseWriter, r *http.Request) {
	var b bytes.Buffer
	_, _ = b.ReadFrom(r.Body)
	f.mu.Lock()
	defer f.mu.Unlock()
	next := f.ctl
	if err := json.Unmarshal(b.Bytes(), &next); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	for _, d := range []string{next.LatencyMin, next.LatencyMax, next.SlowLatency} {
		if _, err := time.ParseDuration(d); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
	}
	f.ctl = next
	slog.Info("control updated", "control", next)
	_ = json.NewEncoder(w).Encode(f.ctl)
}

type server struct {
	addr    string
	handler http.Handler
	srv     *http.Server
}

func (*server) Name() string { return "http" }

func (s *server) Start(ctx context.Context) error {
	ln, err := net.Listen("tcp", s.addr)
	if err != nil {
		return err
	}
	s.srv = &http.Server{Handler: s.handler, ReadHeaderTimeout: 5 * time.Second}
	go func() {
		if err := s.srv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			app.Fail(ctx, err)
		}
	}()
	return nil
}

func (s *server) Stop(ctx context.Context) error { return s.srv.Shutdown(ctx) }
