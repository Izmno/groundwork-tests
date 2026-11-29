package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"math/rand/v2"
	"net/http"
	"os"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/Izmno/groundwork/app"
	"github.com/redis/go-redis/v9"

	"github.com/Izmno/groundwork-tests/scenarios/live-feed/internal/svc"
)

type gateway struct {
	cfg      Config
	log      *slog.Logger
	hub      *hub
	rdb      *redis.Client
	draining *svc.Draining

	open      atomic.Int64 // streams currently open
	handlers  sync.WaitGroup
	rejected  atomic.Int64 // 503s for saturation
	refused   atomic.Int64 // 503s while draining
	slowDrops atomic.Int64 // write timeouts
	served    atomic.Int64 // streams accepted since start
}

func (g *gateway) readiness(a *app.App) (int, string) {
	switch {
	case a.State() != app.StateRunning:
		return http.StatusServiceUnavailable, a.State().String()
	case g.draining.Is():
		return http.StatusServiceUnavailable, "draining"
	case g.open.Load() >= int64(g.cfg.MaxConns):
		return http.StatusServiceUnavailable, "saturated"
	}
	redisState := "subscribed"
	if !g.hub.subscribed.Load() {
		redisState = "resubscribing"
	}
	return http.StatusOK, "ready (redis " + redisState + ")"
}

func (g *gateway) stats(w http.ResponseWriter, _ *http.Request) {
	var ms runtime.MemStats
	runtime.ReadMemStats(&ms)
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"replica":       g.cfg.ReplicaID,
		"open_streams":  g.open.Load(),
		"served":        g.served.Load(),
		"rejected_full": g.rejected.Load(),
		"refused_drain": g.refused.Load(),
		"dropped_queue": g.hub.dropped.Load(),
		"dropped_write": g.slowDrops.Load(),
		"backfilled":    g.hub.backfilled.Load(),
		"subscribed":    g.hub.subscribed.Load(),
		"rss_bytes":     rss(),
		"heap_inuse":    ms.HeapInuse,
		"stack_inuse":   ms.StackInuse,
		"goroutines":    runtime.NumGoroutine(),
	})
}

// rss reads the resident set size of this process from /proc.
func rss() int64 {
	b, err := os.ReadFile("/proc/self/status")
	if err != nil {
		return 0
	}
	for _, l := range strings.Split(string(b), "\n") {
		if v, ok := strings.CutPrefix(l, "VmRSS:"); ok {
			kb, _ := strconv.ParseInt(strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(v), "kB")), 10, 64)
			return kb * 1024
		}
	}
	return 0
}

func (g *gateway) latest(w http.ResponseWriter, r *http.Request) {
	msgs, err := g.rdb.XRevRangeN(r.Context(), "stream:match:"+r.PathValue("id"), "+", "-", 1).Result()
	if err != nil {
		http.Error(w, "redis unavailable", http.StatusServiceUnavailable)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	if len(msgs) == 0 {
		_, _ = w.Write([]byte("null\n"))
		return
	}
	d, _ := msgs[0].Values["d"].(string)
	_, _ = w.Write([]byte(d + "\n"))
}

func reject(w http.ResponseWriter, why string) {
	w.Header().Set("Retry-After", "1")
	http.Error(w, why, http.StatusServiceUnavailable)
}

// stream serves one SSE client.
func (g *gateway) stream(w http.ResponseWriter, r *http.Request) {
	if g.draining.Is() {
		g.refused.Add(1)
		reject(w, "draining")
		return
	}
	if n := g.open.Add(1); n > int64(g.cfg.MaxConns) {
		g.open.Add(-1)
		if g.rejected.Add(1)%1000 == 1 {
			g.log.Warn("connection limit reached; rejecting new streams", "max", g.cfg.MaxConns, "rejected_total", g.rejected.Load())
		}
		reject(w, "too many connections")
		return
	}
	g.handlers.Add(1)
	defer g.handlers.Done()
	defer g.open.Add(-1)
	g.served.Add(1)

	match := r.PathValue("id")
	rc := http.NewResponseController(w)
	h := w.Header()
	h.Set("Content-Type", "text/event-stream")
	h.Set("Cache-Control", "no-cache")
	h.Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)

	c := newClient(g.cfg.ClientBuffer)
	g.hub.register(match, c)
	defer g.hub.unregister(match, c)

	write := func(b []byte) error {
		_ = rc.SetWriteDeadline(time.Now().Add(g.cfg.WriteTimeout))
		if _, err := w.Write(b); err != nil {
			return err
		}
		return rc.Flush()
	}
	fail := func(err error) {
		if errors.Is(err, os.ErrDeadlineExceeded) {
			g.slowDrops.Add(1)
			g.log.Warn("dropping slow client", "reason", "write timeout", "match", match)
		}
	}

	// Replay after registering, so nothing falls between the two; live
	// events at or below the replayed id are skipped.
	var sent int64
	if id, err := strconv.ParseInt(r.Header.Get("Last-Event-ID"), 10, 64); err == nil && id > 0 {
		sent = id
		evs, err := readStream(r.Context(), g.rdb, match, id+1, 0, g.cfg.ReplaySize)
		if err != nil {
			g.log.Warn("replay failed", "match", match, "err", err)
		}
		var buf []byte
		for _, e := range evs {
			buf = append(buf, e.frame...)
			sent = e.seq
		}
		buf = append(buf, ": replayed\n\n"...)
		if err := write(buf); err != nil {
			fail(err)
			return
		}
	} else if err := write([]byte(": connected to " + g.cfg.ReplicaID + "\n\n")); err != nil {
		fail(err)
		return
	}

	hb := time.NewTicker(g.cfg.Heartbeat)
	defer hb.Stop()
	var buf []byte
	for {
		select {
		case ev := <-c.ch:
			buf = buf[:0]
			for {
				switch {
				case sent != 0 && ev.seq <= sent:
				case sent != 0 && ev.seq > sent+1:
					// The hub delivers contiguously, so this only happens if
					// the hub itself missed events; fill from the stream.
					evs, _ := readStream(r.Context(), g.rdb, match, sent+1, ev.seq-1, g.cfg.ReplaySize)
					for _, e := range evs {
						buf = append(buf, e.frame...)
					}
					fallthrough
				default:
					buf = append(buf, ev.frame...)
					sent = ev.seq
				}
				select {
				case ev = <-c.ch:
					continue
				default:
				}
				break
			}
			if len(buf) > 0 {
				if err := write(buf); err != nil {
					fail(err)
					return
				}
			}
		case <-hb.C:
			if err := write([]byte(": heartbeat\n\n")); err != nil {
				fail(err)
				return
			}
		case <-c.kick:
			return
		case retry := <-c.end:
			msg := fmt.Sprintf("event: reconnect\nretry: %d\ndata: {\"replica\":%q,\"last\":%d}\n\n", retry.Milliseconds(), g.cfg.ReplicaID, sent)
			_ = write([]byte(msg))
			return
		case <-r.Context().Done():
			return
		}
	}
}

// endStreams runs at the start of the streams server's Stop. It refuses new
// streams, then tells every open stream to reconnect elsewhere, spread
// evenly over CLOSE_WINDOW (shrunk to fit the stop deadline), and waits for
// the handlers to return. http.Server.Shutdown would otherwise wait for
// streams that never end on their own.
func (g *gateway) endStreams(ctx context.Context) {
	g.draining.Trigger(nil)
	window := g.cfg.CloseWindow
	if dl, ok := ctx.Deadline(); ok {
		// Keep a quarter of the stop budget for the handlers to finish.
		window = min(window, time.Until(dl)*3/4)
	}
	clients := g.hub.clients()
	rand.Shuffle(len(clients), func(i, j int) { clients[i], clients[j] = clients[j], clients[i] })
	start := time.Now()
	g.log.Info("ending streams", "streams", len(clients), "window", window.String())
	const step = 10 * time.Millisecond
	steps := max(1, int(window/step))
	per := (len(clients) + steps - 1) / steps
	tick := time.NewTicker(step)
	defer tick.Stop()
	base := g.cfg.ReconnectRetry
	for i := 0; i < len(clients); i += per {
		for _, c := range clients[i:min(i+per, len(clients))] {
			select {
			case c.end <- base + rand.N(base+1):
			default:
			}
		}
		if i+per < len(clients) {
			select {
			case <-tick.C:
			case <-ctx.Done():
			}
		}
	}
	done := make(chan struct{})
	go func() { g.handlers.Wait(); close(done) }()
	select {
	case <-done:
		g.log.Info("streams ended", "streams", len(clients), "took", time.Since(start).Round(time.Millisecond).String())
	case <-ctx.Done():
		g.log.Warn("stop deadline reached with streams still open", "open_streams", g.open.Load())
	}
}
