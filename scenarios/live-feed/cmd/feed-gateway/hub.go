package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/redis/go-redis/v9"
)

// event is one formatted SSE frame, shared by every client of a match.
type event struct {
	seq   int64
	frame []byte
}

// client is one open stream as the hub sees it.
type client struct {
	ch       chan *event
	kick     chan struct{} // closed when the client is dropped as slow
	kickOnce sync.Once
	end      chan time.Duration // shutdown: send reconnect with this retry
}

func newClient(buf int) *client {
	return &client{ch: make(chan *event, buf), kick: make(chan struct{}), end: make(chan time.Duration, 1)}
}

// hub owns the pub/sub subscription and the clients per match. Delivery
// never blocks: a client whose queue is full is dropped.
type hub struct {
	cfg Config
	log *slog.Logger
	rdb *redis.Client // replay client, set by redisService

	mu      sync.RWMutex
	matches map[string]map[*client]struct{}
	last    map[string]int64 // last seq delivered per match

	subscribed atomic.Bool
	dropped    atomic.Int64
	backfilled atomic.Int64
	ps         *redis.PubSub
	cancel     context.CancelFunc
	done       chan struct{}
}

func newHub(cfg Config, log *slog.Logger) *hub {
	return &hub{cfg: cfg, log: log, matches: map[string]map[*client]struct{}{}, last: map[string]int64{}}
}

func (h *hub) Name() string { return "hub" }

// Start subscribes and waits for the confirmation, so a running gateway is
// subscribed.
func (h *hub) Start(ctx context.Context) error {
	sub := redis.NewClient(&redis.Options{
		Addr: h.cfg.RedisAddr, Password: h.cfg.RedisPassword,
		PoolSize: 1, MaxRetries: 0,
	})
	h.ps = sub.PSubscribe(ctx, "match:*")
	if _, err := h.ps.Receive(ctx); err != nil {
		_ = h.ps.Close()
		_ = sub.Close()
		return fmt.Errorf("subscribe: %w", err)
	}
	h.subscribed.Store(true)
	runCtx, cancel := context.WithCancel(context.WithoutCancel(ctx))
	h.cancel = cancel
	h.done = make(chan struct{})
	go func() {
		defer close(h.done)
		defer sub.Close()
		h.loop(runCtx)
	}()
	return nil
}

func (h *hub) Stop(ctx context.Context) error {
	h.cancel()
	_ = h.ps.Close()
	select {
	case <-h.done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// loop receives pub/sub messages. go-redis reconnects and resubscribes on
// the next Receive after an error; the loop logs only the transitions and
// backfills every match from the stream once the subscription is back.
func (h *hub) loop(ctx context.Context) {
	var lostAt time.Time
	var failures int
	backoff := 100 * time.Millisecond
	for {
		msg, err := h.ps.Receive(ctx)
		if ctx.Err() != nil {
			return
		}
		if err != nil {
			if h.subscribed.CompareAndSwap(true, false) {
				lostAt = time.Now()
				h.log.Warn("redis subscription lost", "err", err, "note", "clients keep their streams and get heartbeats")
			}
			failures++
			select {
			case <-ctx.Done():
				return
			case <-time.After(backoff):
			}
			backoff = min(backoff*2, 2*time.Second)
			continue
		}
		switch m := msg.(type) {
		case *redis.Subscription:
			if m.Kind == "psubscribe" && h.subscribed.CompareAndSwap(false, true) {
				n := h.backfillAll(ctx)
				h.log.Info("redis subscription restored", "down_for", time.Since(lostAt).Round(time.Millisecond).String(),
					"failed_attempts", failures, "backfilled_events", n)
				failures, backoff = 0, 100*time.Millisecond
			}
		case *redis.Message:
			h.onMessage(ctx, strings.TrimPrefix(m.Channel, "match:"), []byte(m.Payload))
		}
	}
}

type payload struct {
	Seq  int64  `json:"seq"`
	Type string `json:"type"`
}

func format(seq int64, data []byte) (*event, error) {
	var p payload
	if err := json.Unmarshal(data, &p); err != nil {
		return nil, err
	}
	if seq == 0 {
		seq = p.Seq
	}
	if p.Type == "" {
		p.Type = "message"
	}
	frame := make([]byte, 0, len(data)+64)
	frame = append(frame, "id: "...)
	frame = strconv.AppendInt(frame, seq, 10)
	frame = append(frame, "\nevent: "...)
	frame = append(frame, p.Type...)
	frame = append(frame, "\ndata: "...)
	frame = append(frame, data...)
	frame = append(frame, "\n\n"...)
	return &event{seq: seq, frame: frame}, nil
}

func (h *hub) onMessage(ctx context.Context, match string, data []byte) {
	ev, err := format(0, data)
	if err != nil || ev.seq <= 0 {
		h.log.Warn("ignoring malformed message", "match", match)
		return
	}
	h.mu.Lock()
	last := h.last[match]
	h.mu.Unlock()
	switch {
	case last != 0 && ev.seq <= last:
		return // already delivered (backfill raced the live message)
	case last != 0 && ev.seq > last+1:
		evs, err := readStream(ctx, h.rdb, match, last+1, ev.seq-1, h.cfg.ReplaySize)
		if err != nil {
			h.log.Warn("backfill failed; clients will fill the gap themselves", "match", match, "from", last+1, "to", ev.seq-1, "err", err)
		}
		for _, e := range evs {
			h.deliver(match, e)
		}
		h.backfilled.Add(int64(len(evs)))
	}
	h.deliver(match, ev)
}

func (h *hub) backfillAll(ctx context.Context) int {
	h.mu.RLock()
	todo := make(map[string]int64, len(h.last))
	for m, s := range h.last {
		todo[m] = s
	}
	h.mu.RUnlock()
	n := 0
	for m, s := range todo {
		evs, err := readStream(ctx, h.rdb, m, s+1, 0, h.cfg.ReplaySize)
		if err != nil {
			h.log.Warn("backfill failed", "match", m, "err", err)
			continue
		}
		for _, e := range evs {
			h.deliver(m, e)
		}
		n += len(evs)
	}
	h.backfilled.Add(int64(n))
	return n
}

// deliver hands ev to every client of match without blocking.
func (h *hub) deliver(match string, ev *event) {
	h.mu.Lock()
	if ev.seq <= h.last[match] {
		h.mu.Unlock()
		return
	}
	h.last[match] = ev.seq
	h.mu.Unlock()
	h.mu.RLock()
	defer h.mu.RUnlock()
	for c := range h.matches[match] {
		select {
		case c.ch <- ev:
		default:
			h.drop(c, "queue full")
		}
	}
}

func (h *hub) drop(c *client, reason string) {
	c.kickOnce.Do(func() {
		h.dropped.Add(1)
		close(c.kick)
		h.log.Warn("dropping slow client", "reason", reason)
	})
}

func (h *hub) register(match string, c *client) {
	h.mu.Lock()
	defer h.mu.Unlock()
	set := h.matches[match]
	if set == nil {
		set = map[*client]struct{}{}
		h.matches[match] = set
	}
	set[c] = struct{}{}
}

func (h *hub) unregister(match string, c *client) {
	h.mu.Lock()
	defer h.mu.Unlock()
	delete(h.matches[match], c)
	if len(h.matches[match]) == 0 {
		delete(h.matches, match)
	}
}

// clients returns every registered client.
func (h *hub) clients() []*client {
	h.mu.RLock()
	defer h.mu.RUnlock()
	var out []*client
	for _, set := range h.matches {
		for c := range set {
			out = append(out, c)
		}
	}
	return out
}

// readStream returns events from..to (to 0 means the end) of a match's
// stream, at most limit of them.
func readStream(ctx context.Context, rdb *redis.Client, match string, from, to, limit int64) ([]*event, error) {
	if rdb == nil {
		return nil, errors.New("redis not started")
	}
	end := "+"
	if to > 0 {
		end = strconv.FormatInt(to, 10)
	}
	msgs, err := rdb.XRangeN(ctx, "stream:match:"+match, strconv.FormatInt(from, 10), end, limit).Result()
	if err != nil {
		return nil, err
	}
	out := make([]*event, 0, len(msgs))
	for _, m := range msgs {
		ms, _, _ := strings.Cut(m.ID, "-")
		seq, _ := strconv.ParseInt(ms, 10, 64)
		d, _ := m.Values["d"].(string)
		ev, err := format(seq, []byte(d))
		if err != nil {
			continue
		}
		out = append(out, ev)
	}
	return out, nil
}
