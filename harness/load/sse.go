package load

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"io"
	"math/rand/v2"
	"net"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
)

// SSEConfig describes a fleet of Server-Sent Events clients run in this
// process. Each client holds one stream, follows the server's retry hint,
// reconnects with Last-Event-ID, and checks that the event ids it receives
// (decimal sequence numbers) have no gaps.
type SSEConfig struct {
	// URL is the stream URL. "{match}" is replaced by the client's match.
	URL string
	// Matches are assigned to clients round-robin.
	Matches []string
	// Clients is the number of concurrent streams.
	Clients int
	// Ramp is the number of new clients started per second (default 2000).
	Ramp int
	// RcvBuf, when positive, sets SO_RCVBUF on each socket (slow clients).
	RcvBuf int
	// ReadRate, when positive, limits each client to this many bytes/s.
	ReadRate int
	// Retry is the reconnect delay used until the server sends a retry
	// hint (default 1s). A random jitter of up to Retry is added.
	Retry time.Duration
	// NoReconnect makes a client give up after its first stream ends.
	NoReconnect bool
}

// SSEResult aggregates a fleet. Results from several processes merge with
// Merge.
type SSEResult struct {
	Clients      int            `json:"clients"`
	Connects     int64          `json:"connects"`      // streams that got 200
	Statuses     map[int]int64  `json:"statuses"`      // non-200 responses
	ConnErrors   map[string]int `json:"conn_errors"`   // dial/read errors before 200
	StreamErrors map[string]int `json:"stream_errors"` // errors that ended a stream (not EOF)
	ServerCloses int64          `json:"server_closes"` // streams the server ended cleanly
	ReconnectEvs int64          `json:"reconnect_events"`
	RetryHints   map[int64]int  `json:"retry_hints"` // retry: values in ms (capped list)
	Events       int64          `json:"events"`
	Heartbeats   int64          `json:"heartbeats"`
	Replayed     int64          `json:"replayed"` // events received after a reconnect with an id older than the event
	Gaps         int64          `json:"gaps"`     // times an id skipped ahead
	Missing      int64          `json:"missing"`  // ids skipped in total
	Dups         int64          `json:"dups"`     // ids at or below the last one
	// Latency histogram of live events (publish ts to receive), 1ms buckets.
	Latency map[int]int64 `json:"latency_ms"`
	// CloseTimes counts server-ended streams per 100ms slot (unix ms / 100).
	CloseTimes map[int64]int64 `json:"close_times"`
	// ReconnectGap is the histogram (100ms buckets) between a server close
	// and the next 200 for that client.
	ReconnectGap map[int]int64 `json:"reconnect_gap_100ms"`
	// LastSeq counts clients by the last id they hold, per match.
	LastSeq map[string]map[int64]int `json:"last_seq"`
	// FirstSeq counts clients by the first id they received, per match.
	FirstSeq map[string]map[int64]int `json:"first_seq"`
	// Connected is a gauge of open streams at the time of the snapshot.
	Connected int64 `json:"connected"`
}

func newSSEResult() *SSEResult {
	return &SSEResult{
		Statuses: map[int]int64{}, ConnErrors: map[string]int{}, StreamErrors: map[string]int{},
		RetryHints: map[int64]int{}, Latency: map[int]int64{}, CloseTimes: map[int64]int64{},
		ReconnectGap: map[int]int64{}, LastSeq: map[string]map[int64]int{}, FirstSeq: map[string]map[int64]int{},
	}
}

// Merge adds o into r.
func (r *SSEResult) Merge(o *SSEResult) {
	if r.Statuses == nil {
		*r = *newSSEResult()
	}
	r.Clients += o.Clients
	r.Connects += o.Connects
	r.ServerCloses += o.ServerCloses
	r.ReconnectEvs += o.ReconnectEvs
	r.Events += o.Events
	r.Heartbeats += o.Heartbeats
	r.Replayed += o.Replayed
	r.Gaps += o.Gaps
	r.Missing += o.Missing
	r.Dups += o.Dups
	r.Connected += o.Connected
	for k, v := range o.Statuses {
		r.Statuses[k] += v
	}
	for k, v := range o.ConnErrors {
		r.ConnErrors[k] += v
	}
	for k, v := range o.StreamErrors {
		r.StreamErrors[k] += v
	}
	for k, v := range o.RetryHints {
		r.RetryHints[k] += v
	}
	for k, v := range o.Latency {
		r.Latency[k] += v
	}
	for k, v := range o.CloseTimes {
		r.CloseTimes[k] += v
	}
	for k, v := range o.ReconnectGap {
		r.ReconnectGap[k] += v
	}
	mergeSeq(r.LastSeq, o.LastSeq)
	mergeSeq(r.FirstSeq, o.FirstSeq)
}

func mergeSeq(dst, src map[string]map[int64]int) {
	for m, c := range src {
		if dst[m] == nil {
			dst[m] = map[int64]int{}
		}
		for k, v := range c {
			dst[m][k] += v
		}
	}
}

// LatencyPercentile returns the p-th percentile (0-100) of live event
// latency.
func (r *SSEResult) LatencyPercentile(p float64) time.Duration {
	return histPercentile(r.Latency, p, time.Millisecond)
}

// ReconnectGapPercentile returns the p-th percentile of the time between a
// server close and the next successful connect.
func (r *SSEResult) ReconnectGapPercentile(p float64) time.Duration {
	return histPercentile(r.ReconnectGap, p, 100*time.Millisecond)
}

func histPercentile(h map[int]int64, p float64, unit time.Duration) time.Duration {
	var total int64
	keys := make([]int, 0, len(h))
	for k, v := range h {
		keys = append(keys, k)
		total += v
	}
	if total == 0 {
		return 0
	}
	sort.Ints(keys)
	want := int64(float64(total-1)*p/100) + 1
	var seen int64
	for _, k := range keys {
		seen += h[k]
		if seen >= want {
			return time.Duration(k) * unit
		}
	}
	return time.Duration(keys[len(keys)-1]) * unit
}

// CloseSpread returns the first and last server close and the largest
// number of closes in one 100ms slot.
func (r *SSEResult) CloseSpread() (first, last time.Time, peak int64) {
	var lo, hi int64
	for k, v := range r.CloseTimes {
		if lo == 0 || k < lo {
			lo = k
		}
		if k > hi {
			hi = k
		}
		peak = max(peak, v)
	}
	if lo == 0 {
		return
	}
	return time.UnixMilli(lo * 100), time.UnixMilli(hi*100 + 100), peak
}

// Behind returns, per match, how many clients hold a last id below want.
func (r *SSEResult) Behind(match string, want int64) int {
	n := 0
	for seq, c := range r.LastSeq[match] {
		if seq < want {
			n += c
		}
	}
	return n
}

// Summary is a one-line description for reports.
func (r *SSEResult) Summary() string {
	return fmt.Sprintf("%d clients, %d connects, non-200 %v, connect errors %v, stream errors %v, server closes %d, reconnect events %d, events %d (replayed %d), gaps %d (missing %d), dups %d, latency p50 %s p99 %s",
		r.Clients, r.Connects, r.Statuses, r.ConnErrors, r.StreamErrors, r.ServerCloses, r.ReconnectEvs,
		r.Events, r.Replayed, r.Gaps, r.Missing, r.Dups, r.LatencyPercentile(50), r.LatencyPercentile(99))
}

// SSEFleet runs SSE clients in this process.
type SSEFleet struct {
	cfg       SSEConfig
	cancel    context.CancelFunc
	wg        sync.WaitGroup
	connected atomic.Int64
	started   atomic.Int64

	mu  sync.Mutex
	res *SSEResult
}

// StartSSE starts the fleet. Stop it with Stop.
func StartSSE(ctx context.Context, cfg SSEConfig) *SSEFleet {
	if cfg.Ramp <= 0 {
		cfg.Ramp = 2000
	}
	if cfg.Retry <= 0 {
		cfg.Retry = time.Second
	}
	if len(cfg.Matches) == 0 {
		cfg.Matches = []string{"m1"}
	}
	ctx, cancel := context.WithCancel(ctx)
	f := &SSEFleet{cfg: cfg, cancel: cancel, res: newSSEResult()}
	f.res.Clients = cfg.Clients
	f.wg.Add(1)
	go func() {
		defer f.wg.Done()
		tick := time.NewTicker(10 * time.Millisecond)
		defer tick.Stop()
		perTick := max(1, cfg.Ramp/100)
		for i := 0; i < cfg.Clients; {
			select {
			case <-ctx.Done():
				return
			case <-tick.C:
			}
			for j := 0; j < perTick && i < cfg.Clients; j, i = j+1, i+1 {
				f.wg.Add(1)
				f.started.Add(1)
				go func(i int) {
					defer f.wg.Done()
					f.client(ctx, cfg.Matches[i%len(cfg.Matches)])
				}(i)
			}
		}
	}()
	return f
}

// Connected is the number of streams currently open.
func (f *SSEFleet) Connected() int64 { return f.connected.Load() }

// Snapshot returns a copy of the current result.
func (f *SSEFleet) Snapshot() *SSEResult {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := newSSEResult()
	out.Merge(f.res)
	out.Connected = f.connected.Load()
	return out
}

// Stop closes every stream and returns the result.
func (f *SSEFleet) Stop() *SSEResult {
	f.cancel()
	f.wg.Wait()
	return f.Snapshot()
}

type clientState struct {
	match     string
	lastID    int64
	firstID   int64
	retry     time.Duration
	closedAt  time.Time
	connStart time.Time
}

func (f *SSEFleet) client(ctx context.Context, match string) {
	st := &clientState{match: match, retry: f.cfg.Retry}
	u := f.streamURL(match)
	for ctx.Err() == nil {
		end := f.stream(ctx, u, st)
		if ctx.Err() != nil || (f.cfg.NoReconnect && end != endRetry) {
			break
		}
		d := st.retry + rand.N(st.retry+1)
		select {
		case <-ctx.Done():
		case <-time.After(d):
		}
	}
	f.mu.Lock()
	if st.lastID > 0 {
		if f.res.LastSeq[match] == nil {
			f.res.LastSeq[match] = map[int64]int{}
			f.res.FirstSeq[match] = map[int64]int{}
		}
		f.res.LastSeq[match][st.lastID]++
		f.res.FirstSeq[match][st.firstID]++
	}
	f.mu.Unlock()
}

func (f *SSEFleet) streamURL(match string) *url.URL {
	raw := bytes.ReplaceAll([]byte(f.cfg.URL), []byte("{match}"), []byte(url.PathEscape(match)))
	u, err := url.Parse(string(raw))
	if err != nil {
		panic(err)
	}
	return u
}

type streamEnd int

const (
	endRetry  streamEnd = iota // could not connect or got non-200
	endClosed                  // server ended the stream
	endError                   // stream broke
	endCtx
)

func (f *SSEFleet) dial(ctx context.Context, addr string) (net.Conn, error) {
	d := net.Dialer{Timeout: 5 * time.Second}
	if f.cfg.RcvBuf > 0 {
		d.Control = func(_, _ string, c syscall.RawConn) error {
			var serr error
			err := c.Control(func(fd uintptr) {
				serr = syscall.SetsockoptInt(int(fd), syscall.SOL_SOCKET, syscall.SO_RCVBUF, f.cfg.RcvBuf)
			})
			if err != nil {
				return err
			}
			return serr
		}
	}
	return d.DialContext(ctx, "tcp", addr)
}

// stream holds one connection. It uses a raw TCP connection and
// http.ReadResponse so one goroutine serves one client and socket options
// apply.
func (f *SSEFleet) stream(ctx context.Context, u *url.URL, st *clientState) streamEnd {
	addr := u.Host
	if u.Port() == "" {
		addr = net.JoinHostPort(u.Hostname(), "80")
	}
	conn, err := f.dial(ctx, addr)
	if err != nil {
		f.countConnErr(err)
		return endRetry
	}
	stop := context.AfterFunc(ctx, func() { conn.Close() })
	defer stop()
	defer conn.Close()

	req, _ := http.NewRequest(http.MethodGet, u.String(), nil)
	req.Header.Set("Accept", "text/event-stream")
	if st.lastID > 0 {
		req.Header.Set("Last-Event-ID", strconv.FormatInt(st.lastID, 10))
	}
	if err := req.Write(conn); err != nil {
		f.countConnErr(err)
		return endRetry
	}
	var r io.Reader = conn
	if f.cfg.ReadRate > 0 {
		r = &throttled{r: conn, rate: f.cfg.ReadRate}
	}
	br := bufio.NewReaderSize(r, 4096)
	resp, err := http.ReadResponse(br, req)
	if err != nil {
		if ctx.Err() != nil {
			return endCtx
		}
		f.countConnErr(err)
		return endRetry
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		f.mu.Lock()
		f.res.Statuses[resp.StatusCode]++
		f.mu.Unlock()
		if ra, err := strconv.Atoi(resp.Header.Get("Retry-After")); err == nil && ra > 0 {
			st.retry = time.Duration(ra) * time.Second
		}
		return endRetry
	}
	now := time.Now()
	st.connStart = now
	f.connected.Add(1)
	defer f.connected.Add(-1)
	f.mu.Lock()
	f.res.Connects++
	if !st.closedAt.IsZero() {
		f.res.ReconnectGap[int(now.Sub(st.closedAt)/(100*time.Millisecond))]++
		st.closedAt = time.Time{}
	}
	f.mu.Unlock()

	end := f.readEvents(ctx, bufio.NewReaderSize(resp.Body, 4096), st)
	if end == endClosed {
		t := time.Now()
		st.closedAt = t
		f.mu.Lock()
		f.res.ServerCloses++
		f.res.CloseTimes[t.UnixMilli()/100]++
		f.mu.Unlock()
	}
	return end
}

func (f *SSEFleet) countConnErr(err error) {
	f.mu.Lock()
	f.res.ConnErrors[Classify(err)]++
	f.mu.Unlock()
}

// local counters, flushed per event batch to keep the lock cold.
type counters struct {
	events, heartbeats, replayed, gaps, missing, dups, reconnects int64
	lat                                                           map[int]int64
}

func (f *SSEFleet) flush(c *counters) {
	f.mu.Lock()
	f.res.Events += c.events
	f.res.Heartbeats += c.heartbeats
	f.res.Replayed += c.replayed
	f.res.Gaps += c.gaps
	f.res.Missing += c.missing
	f.res.Dups += c.dups
	f.res.ReconnectEvs += c.reconnects
	for k, v := range c.lat {
		f.res.Latency[k] += v
	}
	f.mu.Unlock()
	*c = counters{lat: c.lat}
	clear(c.lat)
}

func (f *SSEFleet) readEvents(ctx context.Context, br *bufio.Reader, st *clientState) streamEnd {
	c := &counters{lat: map[int]int64{}}
	defer f.flush(c)
	var id, event, data []byte
	var hasID bool
	for {
		line, err := br.ReadSlice('\n')
		if err != nil {
			switch {
			case ctx.Err() != nil:
				return endCtx
			case err == io.EOF:
				return endClosed
			default:
				f.mu.Lock()
				f.res.StreamErrors[Classify(err)]++
				f.mu.Unlock()
				return endError
			}
		}
		line = bytes.TrimRight(line, "\r\n")
		switch {
		case len(line) == 0:
			// Dispatch.
			if string(event) == "reconnect" {
				c.reconnects++
			} else if hasID {
				f.onEvent(st, id, data, c)
			}
			id, event, data, hasID = id[:0], event[:0], data[:0], false
			if c.events+c.heartbeats >= 64 {
				f.flush(c)
			}
		case line[0] == ':':
			c.heartbeats++
		default:
			k, v, _ := bytes.Cut(line, []byte(":"))
			v = bytes.TrimPrefix(v, []byte(" "))
			switch string(k) {
			case "id":
				id = append(id[:0], v...)
				hasID = true
			case "event":
				event = append(event[:0], v...)
			case "data":
				data = append(data, v...)
			case "retry":
				if ms, err := strconv.ParseInt(string(v), 10, 64); err == nil {
					st.retry = time.Duration(ms) * time.Millisecond
					f.mu.Lock()
					if len(f.res.RetryHints) < 50 {
						f.res.RetryHints[ms]++
					}
					f.mu.Unlock()
				}
			}
		}
	}
}

func (f *SSEFleet) onEvent(st *clientState, id, data []byte, c *counters) {
	seq, err := strconv.ParseInt(string(id), 10, 64)
	if err != nil {
		return
	}
	c.events++
	switch {
	case st.lastID == 0:
		st.firstID = seq
	case seq <= st.lastID:
		c.dups++
		return
	case seq > st.lastID+1:
		c.gaps++
		c.missing += seq - st.lastID - 1
	}
	st.lastID = seq
	ts := jsonInt(data, `"ts":`)
	if ts == 0 {
		return
	}
	pub := time.Unix(0, ts)
	if pub.Before(st.connStart) {
		c.replayed++
		return
	}
	c.lat[int(time.Since(pub)/time.Millisecond)]++
}

// jsonInt extracts an integer value after key from a flat JSON object.
func jsonInt(data []byte, key string) int64 {
	i := bytes.Index(data, []byte(key))
	if i < 0 {
		return 0
	}
	rest := data[i+len(key):]
	j := 0
	for j < len(rest) && (rest[j] == '-' || (rest[j] >= '0' && rest[j] <= '9')) {
		j++
	}
	n, _ := strconv.ParseInt(string(rest[:j]), 10, 64)
	return n
}

// throttled limits reads to rate bytes per second in 100ms steps.
type throttled struct {
	r     io.Reader
	rate  int
	slot  time.Time
	spent int
}

func (t *throttled) Read(p []byte) (int, error) {
	per := max(1, t.rate/10)
	now := time.Now()
	if now.Sub(t.slot) >= 100*time.Millisecond {
		t.slot, t.spent = now, 0
	}
	if t.spent >= per {
		time.Sleep(time.Until(t.slot.Add(100 * time.Millisecond)))
		t.slot, t.spent = time.Now(), 0
	}
	if len(p) > per-t.spent {
		p = p[:per-t.spent]
	}
	n, err := t.r.Read(p)
	t.spent += n
	return n, err
}
