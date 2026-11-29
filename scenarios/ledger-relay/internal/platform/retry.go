package platform

import (
	"context"
	"log/slog"
	"math/rand/v2"
	"sync"
	"time"
)

// Backoff is an exponential backoff with full jitter.
type Backoff struct {
	Min, Max time.Duration
	cur      time.Duration
}

// Next returns the next wait and doubles the window.
func (b *Backoff) Next() time.Duration {
	if b.cur == 0 {
		b.cur = b.Min
	}
	d := b.cur/2 + rand.N(b.cur/2+1)
	b.cur = min(b.cur*2, b.Max)
	return d
}

// Reset starts over at Min.
func (b *Backoff) Reset() { b.cur = 0 }

// Sleep waits d or until ctx ends. It reports whether the full wait passed.
func Sleep(ctx context.Context, d time.Duration) bool {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-t.C:
		return true
	case <-ctx.Done():
		return false
	}
}

// Retry calls fn until it succeeds or ctx ends, backing off between
// attempts. State changes are reported to sl (may be nil).
func Retry(ctx context.Context, minWait, maxWait time.Duration, fn func(context.Context) error, sl *StateLogger) error {
	b := Backoff{Min: minWait, Max: maxWait}
	for {
		err := fn(ctx)
		if err == nil {
			sl.OK()
			return nil
		}
		sl.Failed(err)
		if !Sleep(ctx, b.Next()) {
			return err
		}
	}
}

// StateLogger logs a failing dependency once when it starts failing and
// once when it recovers, instead of once per attempt.
type StateLogger struct {
	logger         *slog.Logger
	downMsg, upMsg string

	mu       sync.Mutex
	failing  bool
	since    time.Time
	attempts int
}

// NewStateLogger returns a logger for one dependency.
func NewStateLogger(l *slog.Logger, downMsg, upMsg string) *StateLogger {
	return &StateLogger{logger: l, downMsg: downMsg, upMsg: upMsg}
}

// Failed records a failed attempt; only the first of a run is logged.
func (s *StateLogger) Failed(err error) {
	if s == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.attempts++
	if !s.failing {
		s.failing, s.since = true, time.Now()
		s.logger.Warn(s.downMsg, "err", err)
	}
}

// OK records a success; it logs the recovery when a failure run ends.
func (s *StateLogger) OK() {
	if s == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.failing {
		s.logger.Info(s.upMsg, "failed_attempts", s.attempts, "down_for", time.Since(s.since).Round(time.Millisecond).String())
	}
	s.failing, s.attempts = false, 0
}

// Failing reports whether the dependency is currently failing.
func (s *StateLogger) Failing() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.failing
}
