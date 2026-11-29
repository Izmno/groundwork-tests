package platform

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"runtime/debug"
	"sync"
	"sync/atomic"
	"time"

	"github.com/Izmno/groundwork/app"
	"github.com/nats-io/nats.go/jetstream"
)

// Handler processes one job. ctx is canceled when the pool runs out of stop
// budget; the handler must then nack and return. The handler acks or nacks
// the message itself.
type Handler func(ctx context.Context, msg jetstream.Msg)

// Pool is a JetStream pull consumer with a bounded worker pool, as an
// app.Service with two-phase shutdown: Stop first stops fetching and lets
// in-flight jobs finish, and only when the stop budget is nearly spent does
// it cancel them so they nack before the process exits.
//
// RunFunc offers one signal (the context is canceled on Stop), which cannot
// express "stop intake, keep working". That is why this is a Service.
type Pool struct {
	name    string
	size    int
	getCons func(ctx context.Context) (jetstream.Consumer, error)
	handle  Handler
	logger  *slog.Logger
	// Margin is how long before the stop deadline in-flight jobs are
	// canceled, so their nacks reach the server before Stop returns.
	Margin time.Duration

	cons     jetstream.Consumer
	intake   chan struct{}
	freed    chan struct{}
	loopDone chan struct{}
	hard     context.Context
	cancel   context.CancelFunc
	jobs     sync.WaitGroup
	inFlight atomic.Int64
	alive    atomic.Bool
}

// NewPool returns a pool of size workers.
func NewPool(name string, size int, getCons func(ctx context.Context) (jetstream.Consumer, error), h Handler, logger *slog.Logger) *Pool {
	return &Pool{name: name, size: size, getCons: getCons, handle: h, logger: logger, Margin: 2 * time.Second}
}

func (p *Pool) Name() string { return p.name }

// InFlight is the number of jobs being processed.
func (p *Pool) InFlight() int64 { return p.inFlight.Load() }

// Consumer is the JetStream consumer, available after Start.
func (p *Pool) Consumer() jetstream.Consumer { return p.cons }

// Ping is a readiness check: the fetch loop is alive and intake is open.
func (p *Pool) Ping(context.Context) error {
	if !p.alive.Load() {
		return errors.New("fetch loop not running")
	}
	return nil
}

func (p *Pool) Start(ctx context.Context) error {
	cons, err := p.getCons(ctx)
	if err != nil {
		return err
	}
	p.cons = cons
	// Not derived from the start context's cancelation: with a start
	// timeout groundwork cancels it as soon as Start returns (C13).
	base := context.WithoutCancel(ctx)
	p.hard, p.cancel = context.WithCancel(base)
	p.intake = make(chan struct{})
	p.freed = make(chan struct{}, 1)
	p.loopDone = make(chan struct{})
	p.alive.Store(true)
	go func() {
		defer close(p.loopDone)
		defer p.alive.Store(false)
		defer func() {
			if r := recover(); r != nil {
				app.Fail(base, &app.PanicError{Service: p.name, Value: r, Stack: string(debug.Stack())})
			}
		}()
		p.loop()
	}()
	return nil
}

func (p *Pool) stopping() bool {
	select {
	case <-p.intake:
		return true
	default:
		return false
	}
}

func (p *Pool) loop() {
	slots := make(chan struct{}, p.size)
	for !p.stopping() {
		free := p.size - len(slots)
		if free == 0 {
			select {
			case <-p.intake:
				return
			case <-p.freed:
			}
			continue
		}
		batch, err := p.cons.Fetch(free, jetstream.FetchMaxWait(time.Second))
		if err != nil {
			p.logger.Warn("fetch failed", "err", err)
			select {
			case <-p.intake:
				return
			case <-time.After(time.Second):
			}
			continue
		}
		for msg := range batch.Messages() {
			if p.stopping() {
				// Fetched after intake closed: hand it back right away.
				_ = msg.Nak()
				continue
			}
			slots <- struct{}{}
			p.jobs.Add(1)
			p.inFlight.Add(1)
			go func() {
				defer func() {
					p.inFlight.Add(-1)
					<-slots
					select {
					case p.freed <- struct{}{}:
					default:
					}
					p.jobs.Done()
				}()
				p.handle(p.hard, msg)
			}()
		}
		if err := batch.Error(); err != nil && !errors.Is(err, context.DeadlineExceeded) && !errors.Is(err, jetstream.ErrNoMessages) {
			p.logger.Warn("fetch batch error", "err", err)
		}
	}
}

func (p *Pool) Stop(ctx context.Context) error {
	close(p.intake)
	p.logger.Info("intake stopped", "service", p.name, "in_flight", p.inFlight.Load())
	done := make(chan struct{})
	go func() {
		<-p.loopDone
		p.jobs.Wait()
		close(done)
	}()
	soft := ctx
	if dl, ok := ctx.Deadline(); ok {
		var cancel context.CancelFunc
		soft, cancel = context.WithDeadline(ctx, dl.Add(-p.Margin))
		defer cancel()
	}
	select {
	case <-done:
		p.cancel()
		p.logger.Info("in-flight jobs finished", "service", p.name)
		return nil
	case <-soft.Done():
	}
	n := p.inFlight.Load()
	p.logger.Warn("stop budget nearly spent, canceling in-flight jobs", "service", p.name, "in_flight", n)
	p.cancel()
	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return fmt.Errorf("%d jobs still running at the stop deadline: %w", p.inFlight.Load(), ctx.Err())
	}
}
