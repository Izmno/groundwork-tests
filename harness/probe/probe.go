// Package probe polls an HTTP endpoint and records status transitions,
// like a Kubernetes readiness probe that writes a timeline.
package probe

import (
	"context"
	"net/http"
	"sync"
	"time"
)

// Transition is a change in observed status. Status is the HTTP status
// code, or 0 when the request failed (connection refused, timeout).
type Transition struct {
	At     time.Time
	Status int
	Err    string
}

// Probe polls URL every Interval until stopped.
type Probe struct {
	URL      string
	Interval time.Duration

	mu    sync.Mutex
	trans []Transition
	stop  context.CancelFunc
	done  chan struct{}
}

// Start begins polling url every interval (250ms if zero).
func Start(url string, interval time.Duration) *Probe {
	if interval <= 0 {
		interval = 250 * time.Millisecond
	}
	ctx, cancel := context.WithCancel(context.Background())
	p := &Probe{URL: url, Interval: interval, stop: cancel, done: make(chan struct{})}
	go p.loop(ctx)
	return p
}

func (p *Probe) loop(ctx context.Context) {
	defer close(p.done)
	client := &http.Client{Timeout: p.Interval}
	last := -1
	t := time.NewTicker(p.Interval)
	defer t.Stop()
	for {
		status, errStr := 0, ""
		req, _ := http.NewRequestWithContext(ctx, http.MethodGet, p.URL, nil)
		resp, err := client.Do(req)
		if err != nil {
			errStr = err.Error()
		} else {
			status = resp.StatusCode
			resp.Body.Close()
		}
		if ctx.Err() != nil {
			return
		}
		if status != last {
			p.mu.Lock()
			p.trans = append(p.trans, Transition{At: time.Now(), Status: status, Err: errStr})
			p.mu.Unlock()
			last = status
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

// Stop ends polling and returns the transitions.
func (p *Probe) Stop() []Transition {
	p.stop()
	<-p.done
	return p.Transitions()
}

// Transitions returns the transitions so far.
func (p *Probe) Transitions() []Transition {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]Transition(nil), p.trans...)
}

// FirstAfter returns the first transition at or after t whose status
// matches pred.
func FirstAfter(trans []Transition, t time.Time, pred func(int) bool) (Transition, bool) {
	for _, tr := range trans {
		if !tr.At.Before(t) && pred(tr.Status) {
			return tr, true
		}
	}
	return Transition{}, false
}

// WaitFor polls url until it returns want or timeout passes.
func WaitFor(ctx context.Context, url string, want int, timeout time.Duration) error {
	client := &http.Client{Timeout: time.Second}
	deadline := time.Now().Add(timeout)
	for {
		req, _ := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
		resp, err := client.Do(req)
		if err == nil {
			resp.Body.Close()
			if resp.StatusCode == want {
				return nil
			}
		}
		if time.Now().After(deadline) {
			if err != nil {
				return err
			}
			return &StatusError{URL: url, Got: resp.StatusCode, Want: want}
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(200 * time.Millisecond):
		}
	}
}

// StatusError is returned by WaitFor when the endpoint never returned want.
type StatusError struct {
	URL       string
	Got, Want int
}

func (e *StatusError) Error() string {
	return http.StatusText(e.Got) + " from " + e.URL + ", want " + http.StatusText(e.Want)
}
