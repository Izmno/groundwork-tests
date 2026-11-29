package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"

	lru "github.com/hashicorp/golang-lru/v2"
)

// cached is a response body kept in the fallback LRU.
type cached struct {
	body      []byte
	fetchedAt time.Time
}

// api serves the public read endpoints from Redis, falling back to the LRU.
type api struct {
	cfg     *Config
	store   *store
	lru     *lru.Cache[string, cached]
	brk     *breaker
	errLog  *rateLimitedLogger
	metrics *metrics
}

func newAPI(cfg *Config, st *store, logger *slog.Logger, m *metrics) (*api, error) {
	c, err := lru.New[string, cached](cfg.LRUSize)
	if err != nil {
		return nil, err
	}
	return &api{
		cfg: cfg, store: st, lru: c, metrics: m,
		brk:    &breaker{window: time.Second},
		errLog: newRateLimitedLogger(logger, cfg.ErrorLogInterval),
	}, nil
}

func (a *api) routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /stations/{id}/prices", a.stationPrices)
	mux.HandleFunc("GET /stations", a.near)
	return mux
}

func (a *api) stationPrices(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(r.PathValue("id"))
	if err != nil || id <= 0 {
		http.Error(w, "bad station id", http.StatusBadRequest)
		return
	}
	key := "s:" + strconv.Itoa(id)
	if !a.brk.Open() {
		b, err := a.store.Station(r.Context(), a.cfg.RedisTimeout, id)
		switch {
		case err == nil:
			a.brk.OK()
			var st Station
			_ = json.Unmarshal(b, &st)
			a.lru.Add(key, cached{body: b, fetchedAt: st.FetchedAt})
			a.metrics.served("redis")
			a.write(w, b, st.FetchedAt, false)
			return
		case errors.Is(err, errNotFound):
			a.brk.OK()
			a.metrics.served("miss")
			http.Error(w, "unknown station", http.StatusNotFound)
			return
		default:
			a.redisDown(err)
		}
	}
	a.fallback(w, key)
}

func (a *api) near(w http.ResponseWriter, r *http.Request) {
	lat, lon, radius, err := parseNear(r.URL.Query().Get("near"), r.URL.Query().Get("radius"))
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	key := fmt.Sprintf("n:%.4f,%.4f,%g", lat, lon, radius)
	if !a.brk.Open() {
		items, err := a.store.Near(r.Context(), a.cfg.RedisTimeout, lat, lon, radius)
		if err == nil {
			a.brk.OK()
			oldest := time.Time{}
			var buf bytes.Buffer
			buf.WriteString(`{"stations":[`)
			for i, it := range items {
				if i > 0 {
					buf.WriteByte(',')
				}
				buf.Write(it)
				var st Station
				if json.Unmarshal(it, &st) == nil && (oldest.IsZero() || st.FetchedAt.Before(oldest)) {
					oldest = st.FetchedAt
				}
			}
			buf.WriteString("]}")
			b := buf.Bytes()
			a.lru.Add(key, cached{body: b, fetchedAt: oldest})
			a.metrics.served("redis")
			a.write(w, b, oldest, false)
			return
		}
		a.redisDown(err)
	}
	a.fallback(w, key)
}

func (a *api) redisDown(err error) {
	a.brk.Trip()
	a.metrics.redisErrors.Add(1)
	a.errLog.Error("redis-read", "redis read failed; serving from the fallback cache", "err", err)
}

func (a *api) fallback(w http.ResponseWriter, key string) {
	if c, ok := a.lru.Get(key); ok {
		a.metrics.served("lru")
		a.write(w, c.body, c.fetchedAt, true)
		return
	}
	a.metrics.served("none")
	w.Header().Set("Retry-After", "1")
	http.Error(w, "price data unavailable", http.StatusServiceUnavailable)
}

func (a *api) write(w http.ResponseWriter, body []byte, fetchedAt time.Time, stale bool) {
	if !fetchedAt.IsZero() && time.Since(fetchedAt) > a.cfg.StaleAfter {
		stale = true
	}
	h := w.Header()
	h.Set("Content-Type", "application/json")
	if stale {
		h.Set("X-Stale", "true")
	}
	_, _ = w.Write(body)
}

func parseNear(near, radius string) (lat, lon, km float64, err error) {
	ls, lons, ok := strings.Cut(near, ",")
	if !ok {
		return 0, 0, 0, errors.New("near must be lat,lon")
	}
	lat, err1 := strconv.ParseFloat(ls, 64)
	lon, err2 := strconv.ParseFloat(lons, 64)
	if err1 != nil || err2 != nil || math.Abs(lat) > 90 || math.Abs(lon) > 180 {
		return 0, 0, 0, errors.New("near must be lat,lon")
	}
	km = 5
	if radius != "" {
		r := strings.TrimSuffix(radius, "km")
		km, err = strconv.ParseFloat(r, 64)
		if err != nil || km <= 0 || km > 50 {
			return 0, 0, 0, errors.New("radius must be like 5km (max 50km)")
		}
	}
	return lat, lon, km, nil
}
