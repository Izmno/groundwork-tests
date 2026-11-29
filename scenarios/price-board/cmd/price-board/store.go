package main

import (
	"context"
	"encoding/json"
	"errors"
	"strconv"
	"sync/atomic"
	"time"

	"github.com/Izmno/groundwork/app"
	"github.com/redis/go-redis/v9"
)

// Redis keys.
const (
	keyGeo       = "stations:geo"
	keyUpdatedAt = "prices:updated_at"
	keyRefLock   = "price:refresh:lock"
	keySnapLock  = "price:snapshot:lock"
)

func stationKey(id int) string { return "station:" + strconv.Itoa(id) }

// Station is one petrol station as stored in Redis and served by the API.
type Station struct {
	ID        int                `json:"id"`
	Name      string             `json:"name"`
	Lat       float64            `json:"lat"`
	Lon       float64            `json:"lon"`
	Prices    map[string]float64 `json:"prices"`
	UpdatedAt time.Time          `json:"updated_at"`
	FetchedAt time.Time          `json:"fetched_at"`
}

// store owns two Redis clients: a fast-failing one for the request path and
// a patient one for jobs.
type store struct {
	read *redis.Client
	jobs *redis.Client
}

func newStore(addr string, readTimeout time.Duration) *store {
	return &store{
		read: redis.NewClient(&redis.Options{
			Addr:                  addr,
			DialTimeout:           time.Second,
			ReadTimeout:           readTimeout,
			WriteTimeout:          readTimeout,
			ContextTimeoutEnabled: true,
			MaxRetries:            -1,
			PoolSize:              200,
			MinIdleConns:          20,
		}),
		jobs: redis.NewClient(&redis.Options{
			Addr:         addr,
			DialTimeout:  2 * time.Second,
			ReadTimeout:  5 * time.Second,
			WriteTimeout: 5 * time.Second,
			MaxRetries:   2,
			PoolSize:     10,
		}),
	}
}

// storeService registers the Redis clients with the app. Redis being down
// at start is not fatal: reads fall back to the LRU.
type storeService struct{ s *store }

func (storeService) Name() string { return "redis" }

func (r storeService) Start(ctx context.Context) error {
	pctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	if err := r.s.jobs.Ping(pctx).Err(); err != nil {
		app.Logger(ctx).Warn("redis not reachable at start; serving from the fallback cache until it is", "err", err)
	}
	return nil
}

func (r storeService) Stop(context.Context) error {
	return errors.Join(r.s.read.Close(), r.s.jobs.Close())
}

// ---- lock ----

var releaseScript = redis.NewScript(`
if redis.call("GET", KEYS[1]) == ARGV[1] then return redis.call("DEL", KEYS[1]) end
return 0`)

var renewScript = redis.NewScript(`
if redis.call("GET", KEYS[1]) == ARGV[1] then return redis.call("PEXPIRE", KEYS[1], ARGV[2]) end
return 0`)

// lock is a single-owner Redis lock with a TTL.
type lock struct {
	c     *redis.Client
	key   string
	token string
	ttl   time.Duration
}

func (l *lock) TryAcquire(ctx context.Context) (bool, error) {
	return l.c.SetNX(ctx, l.key, l.token, l.ttl).Result()
}

func (l *lock) Renew(ctx context.Context) (bool, error) {
	n, err := renewScript.Run(ctx, l.c, []string{l.key}, l.token, l.ttl.Milliseconds()).Int()
	return n == 1, err
}

// Release deletes the lock if this owner still holds it. It uses its own
// short deadline so it also works after the job context is canceled.
func (l *lock) Release(ctx context.Context) (bool, error) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Second)
	defer cancel()
	n, err := releaseScript.Run(ctx, l.c, []string{l.key}, l.token).Int()
	return n == 1, err
}

// Holder returns the current lock value, or "".
func (l *lock) Holder(ctx context.Context) string {
	v, _ := l.c.Get(ctx, l.key).Result()
	return v
}

// ---- writes ----

func (s *store) WritePage(ctx context.Context, stations []Station, ttl time.Duration) error {
	if len(stations) == 0 {
		return nil
	}
	pipe := s.jobs.Pipeline()
	geo := make([]*redis.GeoLocation, 0, len(stations))
	for _, st := range stations {
		b, err := json.Marshal(st)
		if err != nil {
			return err
		}
		pipe.Set(ctx, stationKey(st.ID), b, ttl)
		geo = append(geo, &redis.GeoLocation{Name: strconv.Itoa(st.ID), Longitude: st.Lon, Latitude: st.Lat})
	}
	pipe.GeoAdd(ctx, keyGeo, geo...)
	pipe.Expire(ctx, keyGeo, ttl)
	_, err := pipe.Exec(ctx)
	return err
}

func (s *store) MarkRefreshed(ctx context.Context, at time.Time) error {
	return s.jobs.Set(ctx, keyUpdatedAt, at.Unix(), 0).Err()
}

func (s *store) RefreshedAt(ctx context.Context) (time.Time, error) {
	n, err := s.jobs.Get(ctx, keyUpdatedAt).Int64()
	if errors.Is(err, redis.Nil) {
		return time.Time{}, nil
	}
	if err != nil {
		return time.Time{}, err
	}
	return time.Unix(n, 0), nil
}

// AllStations reads every station currently in Redis (for the snapshot).
func (s *store) AllStations(ctx context.Context) ([]Station, error) {
	ids, err := s.jobs.ZRange(ctx, keyGeo, 0, -1).Result()
	if err != nil {
		return nil, err
	}
	var out []Station
	for i := 0; i < len(ids); i += 500 {
		chunk := ids[i:min(i+500, len(ids))]
		keys := make([]string, len(chunk))
		for j, id := range chunk {
			keys[j] = "station:" + id
		}
		vals, err := s.jobs.MGet(ctx, keys...).Result()
		if err != nil {
			return nil, err
		}
		for _, v := range vals {
			str, ok := v.(string)
			if !ok {
				continue
			}
			var st Station
			if json.Unmarshal([]byte(str), &st) == nil {
				out = append(out, st)
			}
		}
	}
	return out, nil
}

// ---- reads (request path) ----

var errNotFound = errors.New("not found")

// breaker skips Redis for a short while after a few consecutive errors, so
// an outage costs at most a few timeouts per window instead of one per
// request, while a single slow read does not divert traffic.
type breaker struct {
	openUntil atomic.Int64
	fails     atomic.Int32
	window    time.Duration
}

func (b *breaker) Open() bool { return time.Now().UnixNano() < b.openUntil.Load() }
func (b *breaker) OK()        { b.fails.Store(0) }
func (b *breaker) Trip() {
	if b.fails.Add(1) >= 3 {
		b.openUntil.Store(time.Now().Add(b.window).UnixNano())
	}
}

func (s *store) Station(ctx context.Context, timeout time.Duration, id int) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	b, err := s.read.Get(ctx, stationKey(id)).Bytes()
	if errors.Is(err, redis.Nil) {
		return nil, errNotFound
	}
	return b, err
}

func (s *store) Near(ctx context.Context, timeout time.Duration, lat, lon, radiusKm float64) ([][]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	ids, err := s.read.GeoSearch(ctx, keyGeo, &redis.GeoSearchQuery{
		Longitude: lon, Latitude: lat, Radius: radiusKm, RadiusUnit: "km", Sort: "ASC", Count: 50,
	}).Result()
	if err != nil {
		return nil, err
	}
	if len(ids) == 0 {
		return nil, nil
	}
	keys := make([]string, len(ids))
	for i, id := range ids {
		keys[i] = "station:" + id
	}
	vals, err := s.read.MGet(ctx, keys...).Result()
	if err != nil {
		return nil, err
	}
	out := make([][]byte, 0, len(vals))
	for _, v := range vals {
		if str, ok := v.(string); ok {
			out = append(out, []byte(str))
		}
	}
	return out, nil
}
