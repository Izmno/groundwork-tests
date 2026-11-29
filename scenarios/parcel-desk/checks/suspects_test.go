//go:build e2e

package checks

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/Izmno/groundwork/app"

	"github.com/Izmno/groundwork-tests/harness/report"
)

// TestS1_DrainDelayIgnoresCancel checks the first Parcel Desk suspect in
// process, without the stack: a failure starts a shutdown with a 3s drain
// delay, then the Run context is canceled 200ms into the drain.
func TestS1_DrainDelayIgnoresCancel(t *testing.T) {
	const drainDelay = 3 * time.Second
	res := report.Result{ID: "S1", Title: "Drain delay vs canceling the Run context", Target: "groundwork app (in process)",
		Expected: "canceling the Run context during the drain ends the drain promptly",
		Suspect:  "WithDrainDelay uses a plain timer that cannot be interrupted: canceling the Run context during the drain does nothing until it elapses",
	}
	a := app.New(app.WithoutSignals(), app.WithDrainDelay(drainDelay))
	a.Add(app.RunFunc("fails", func(ctx context.Context) error {
		time.Sleep(100 * time.Millisecond)
		return errors.New("boom")
	}))
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan time.Duration, 1)
	start := time.Now()
	go func() {
		_ = a.Run(ctx)
		done <- time.Since(start)
	}()
	for a.State() != app.StateDraining && time.Since(start) < 2*time.Second {
		time.Sleep(5 * time.Millisecond)
	}
	drainAt := time.Since(start)
	time.Sleep(200 * time.Millisecond)
	cancel()
	canceledAt := time.Since(start)
	took := <-done
	res.Duration = took
	res.Observed = fmt.Sprintf("draining at %s, Run context canceled at %s, Run returned at %s (%s after the cancel)",
		drainAt.Round(time.Millisecond), canceledAt.Round(time.Millisecond), took.Round(time.Millisecond), (took - canceledAt).Round(time.Millisecond))
	res.Evidence = []string{`a := app.New(app.WithoutSignals(), app.WithDrainDelay(3 * time.Second))
a.Add(app.RunFunc("fails", func(ctx context.Context) error { time.Sleep(100 * time.Millisecond); return errors.New("boom") }))
// Run(ctx); cancel ctx 200ms after State() == StateDraining`}
	if took-canceledAt > drainDelay/2 {
		res.Status, res.Verdict = report.Fail, report.Confirmed
	} else {
		res.Status, res.Verdict = report.Pass, report.Refuted
	}
	rep.Add(res)
	t.Logf("S1 [%s]: %s", res.Status, res.Observed)
}

// TestS2_NoDrainSignalForHandlers records the second suspect. It is a
// statement about the API, confirmed by what parcel-api had to build; the
// behaviour is exercised by P1 and P2 (b).
func TestS2_NoDrainSignalForHandlers(t *testing.T) {
	rep.Add(report.Result{ID: "S2", Title: "Drain signal for long-running handlers", Target: "parcel-api", Status: report.Observed,
		Expected: "a handler can learn that the app is draining or stopping without polling",
		Observed: "app has no drain notification (no channel, hook or context). parcel-api polls App.State() per request to send " +
			"`Connection: close` while draining (P1), and uses http.Server.RegisterOnShutdown to cut exports (P2 b). " +
			"The request context is not canceled by Shutdown; with BaseContext derived from the start context it is canceled " +
			"when Stop begins, or right after startup when a start timeout is set (C13), so it cannot be used either.",
		Suspect: "there is no built-in way for a handler to know the app is draining except polling app.State(); long-running handlers have no shutdown signal other than the request context, which http.Server.Shutdown does not cancel",
		Verdict: report.Confirmed,
	})
}
