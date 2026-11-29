// Package load is a constant-rate HTTP load generator whose results the
// checks can assert on directly.
package load

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"slices"
	"sort"
	"strings"
	"sync"
	"syscall"
	"time"
)

// RequestFunc builds the i-th request.
type RequestFunc func(ctx context.Context, i int) (*http.Request, error)

// Get returns a RequestFunc that always GETs url.
func Get(url string) RequestFunc {
	return func(ctx context.Context, _ int) (*http.Request, error) {
		return http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	}
}

// Config describes a load run.
type Config struct {
	Rate     int           // requests per second
	Duration time.Duration // zero means until ctx is canceled
	Timeout  time.Duration // per request, default 10s
	Request  RequestFunc
	// MaxInFlight bounds concurrent requests (default 4*Rate, min 64).
	// Requests that would exceed it are counted as Dropped.
	MaxInFlight int
}

// Sample is one finished request.
type Sample struct {
	Start    time.Time
	Latency  time.Duration
	Status   int    // 0 when the request failed
	ErrClass string // "", "refused", "reset", "eof", "timeout", "other"
	Err      string
}

// Result aggregates a run.
type Result struct {
	Samples []Sample
	Dropped int
}

// Run generates load until cfg.Duration passes or ctx is canceled, then
// waits for in-flight requests to finish.
func Run(ctx context.Context, cfg Config) *Result {
	if cfg.Timeout <= 0 {
		cfg.Timeout = 10 * time.Second
	}
	if cfg.MaxInFlight <= 0 {
		cfg.MaxInFlight = max(64, 4*cfg.Rate)
	}
	if cfg.Duration > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, cfg.Duration)
		defer cancel()
	}
	client := &http.Client{
		Timeout: cfg.Timeout,
		Transport: &http.Transport{
			MaxIdleConnsPerHost: cfg.MaxInFlight,
			DisableCompression:  true,
		},
	}
	res := &Result{}
	var mu sync.Mutex
	var wg sync.WaitGroup
	sem := make(chan struct{}, cfg.MaxInFlight)
	interval := time.Second / time.Duration(max(cfg.Rate, 1))
	tick := time.NewTicker(interval)
	defer tick.Stop()
	for i := 0; ; i++ {
		select {
		case <-ctx.Done():
			wg.Wait()
			sort.Slice(res.Samples, func(a, b int) bool { return res.Samples[a].Start.Before(res.Samples[b].Start) })
			return res
		case <-tick.C:
		}
		select {
		case sem <- struct{}{}:
		default:
			mu.Lock()
			res.Dropped++
			mu.Unlock()
			continue
		}
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			defer func() { <-sem }()
			// Requests use a background context so canceling the run does
			// not abort requests already sent; only the timeout does.
			s := Do(context.Background(), client, cfg.Request, i)
			mu.Lock()
			res.Samples = append(res.Samples, s)
			mu.Unlock()
		}(i)
	}
}

// Do performs one request and reads the full body.
func Do(ctx context.Context, client *http.Client, fn RequestFunc, i int) Sample {
	s := Sample{Start: time.Now()}
	req, err := fn(ctx, i)
	if err != nil {
		s.ErrClass, s.Err = "other", err.Error()
		return s
	}
	resp, err := client.Do(req)
	if err != nil {
		s.Latency = time.Since(s.Start)
		s.ErrClass, s.Err = Classify(err), err.Error()
		return s
	}
	_, err = io.Copy(io.Discard, resp.Body)
	resp.Body.Close()
	s.Latency = time.Since(s.Start)
	s.Status = resp.StatusCode
	if err != nil {
		s.ErrClass, s.Err = Classify(err), err.Error()
	}
	return s
}

// Classify maps a transport error to a short class.
func Classify(err error) string {
	if err == nil {
		return ""
	}
	var ne net.Error
	switch {
	case errors.Is(err, syscall.ECONNREFUSED):
		return "refused"
	case errors.Is(err, syscall.ECONNRESET), errors.Is(err, syscall.EPIPE):
		return "reset"
	case errors.Is(err, io.EOF), errors.Is(err, io.ErrUnexpectedEOF):
		return "eof"
	case errors.As(err, &ne) && ne.Timeout():
		return "timeout"
	case strings.Contains(err.Error(), "connection reset"):
		return "reset"
	case strings.Contains(err.Error(), "EOF"):
		return "eof"
	default:
		return "other"
	}
}

// Statuses counts samples per status code (0 = transport error).
func (r *Result) Statuses() map[int]int {
	m := map[int]int{}
	for _, s := range r.Samples {
		m[s.Status]++
	}
	return m
}

// Errors counts transport errors per class.
func (r *Result) Errors() map[string]int {
	m := map[string]int{}
	for _, s := range r.Samples {
		if s.ErrClass != "" {
			m[s.ErrClass]++
		}
	}
	return m
}

// Failed returns samples that are transport errors or 5xx.
func (r *Result) Failed() []Sample {
	var out []Sample
	for _, s := range r.Samples {
		if s.ErrClass != "" || s.Status >= 500 {
			out = append(out, s)
		}
	}
	return out
}

// Percentile returns the p-th latency percentile (0-100) of successful
// samples.
func (r *Result) Percentile(p float64) time.Duration {
	var ls []time.Duration
	for _, s := range r.Samples {
		if s.ErrClass == "" {
			ls = append(ls, s.Latency)
		}
	}
	if len(ls) == 0 {
		return 0
	}
	slices.Sort(ls)
	idx := int(float64(len(ls)-1) * p / 100)
	return ls[idx]
}

// Summary is a one-line description for reports.
func (r *Result) Summary() string {
	return fmt.Sprintf("%d requests, statuses %v, transport errors %v, dropped %d, p50 %s p95 %s p99 %s",
		len(r.Samples), r.Statuses(), r.Errors(), r.Dropped,
		r.Percentile(50).Round(time.Millisecond), r.Percentile(95).Round(time.Millisecond), r.Percentile(99).Round(time.Millisecond))
}
