//go:build e2e

package checks

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Izmno/groundwork-tests/harness/load"
	"github.com/Izmno/groundwork-tests/harness/logs"
	"github.com/Izmno/groundwork-tests/harness/probe"
	"github.com/Izmno/groundwork-tests/harness/report"
	"github.com/Izmno/groundwork-tests/harness/toxi"
)

const (
	drain    = 5 * time.Second
	stopTime = 20 * time.Second
	grace    = 30 * time.Second
	slowRate = 4 << 20 // bytes/s: the 190 MB export takes about 45 s
)

// mixed is lookups of codes with one create in five.
func mixed(codes []string, createEvery int) load.RequestFunc {
	return func(ctx context.Context, i int) (*http.Request, error) {
		if createEvery > 0 && i%createEvery == 0 {
			body := fmt.Sprintf(`{"sender":"Load","recipient":"R %d","weight_g":%d,"postcode":"%04d"}`, i, 1+i%30000, 1000+i%9000)
			req, err := http.NewRequestWithContext(ctx, http.MethodPost, apiURL+"/parcels", strings.NewReader(body))
			if err == nil {
				req.Header.Set("Content-Type", "application/json")
			}
			return req, err
		}
		return http.NewRequestWithContext(ctx, http.MethodGet, apiURL+"/parcels/"+codes[i%len(codes)], nil)
	}
}

// fastPoll polls readyz every 20ms and returns the first time it was not
// 200 at or after from.
type fastPoll struct {
	mu    sync.Mutex
	trans []probe.Transition
	stop  chan struct{}
	done  chan struct{}
}

func startFastPoll() *fastPoll {
	p := &fastPoll{stop: make(chan struct{}), done: make(chan struct{})}
	client := &http.Client{Timeout: 200 * time.Millisecond}
	go func() {
		defer close(p.done)
		last := -1
		for {
			st := 0
			if resp, err := client.Get(adminURL + "/readyz"); err == nil {
				st = resp.StatusCode
				resp.Body.Close()
			}
			if st != last {
				p.mu.Lock()
				p.trans = append(p.trans, probe.Transition{At: time.Now(), Status: st})
				p.mu.Unlock()
				last = st
			}
			select {
			case <-p.stop:
				return
			case <-time.After(20 * time.Millisecond):
			}
		}
	}()
	return p
}

func (p *fastPoll) Stop() []probe.Transition {
	close(p.stop)
	<-p.done
	return p.trans
}

func timeline(trans []probe.Transition, origin time.Time) string {
	var parts []string
	for _, tr := range trans {
		parts = append(parts, fmt.Sprintf("%+.2fs %d", tr.At.Sub(origin).Seconds(), tr.Status))
	}
	return "readyz: " + strings.Join(parts, ", ")
}

// ---- P1 ----

func TestP1_SigtermMidRequestStream(t *testing.T) {
	ctx := context.Background()
	repeat(t, "P1", "SIGTERM mid request stream", func(t *testing.T, run int) report.Result {
		res := report.Result{
			Expected: "readyz 503 within 250ms of SIGTERM; requests served during the 5s drain; then the listener closes; zero resets, EOFs or 5xx; exit 0 within drain + stop timeout",
		}
		if err := freshAPI(ctx, map[string]string{"PARCEL_DRAIN_DELAY": drain.String()}); err != nil {
			return errResult("P1", err)
		}
		codes, err := createParcels(ctx, 200)
		if err != nil {
			return errResult("P1", err)
		}
		lctx, stopLoad := context.WithCancel(ctx)
		resc := make(chan *load.Result, 1)
		go func() {
			resc <- load.Run(lctx, load.Config{Rate: 200, Timeout: 10 * time.Second, Request: mixed(codes, 5)})
		}()
		poll := startFastPoll()
		time.Sleep(5 * time.Second)
		sigAt := time.Now()
		if err := project.Kill(ctx, service, "TERM"); err != nil {
			stopLoad()
			poll.Stop()
			return errResult("P1", err)
		}
		st, exitDur, werr := project.WaitExit(ctx, service, grace+10*time.Second)
		time.Sleep(time.Second)
		stopLoad()
		lr := <-resc
		trans := poll.Stop()

		notReady, ok := probe.FirstAfter(trans, sigAt, func(s int) bool { return s != http.StatusOK })
		readyDelay := time.Duration(-1)
		if ok {
			readyDelay = notReady.At.Sub(sigAt)
		}
		raw, es := apiLogs(ctx)
		// The API listener closes when the api service starts stopping.
		closedAt := sigAt.Add(drain)
		for _, e := range logs.Find(es, "stopping") {
			if e.Str("service") == "api" {
				closedAt = e.Time
			}
		}
		var duringDrain, drainOK, bad, afterClose int
		var badSamples []string
		for _, s := range lr.Samples {
			if !s.Start.Before(sigAt) && s.Start.Before(closedAt.Add(-200*time.Millisecond)) {
				duringDrain++
				if s.Status >= 200 && s.Status < 300 {
					drainOK++
				}
			}
			failed := s.ErrClass != "" || s.Status >= 500
			switch {
			case failed && !s.Start.Before(closedAt):
				// Sent after the listener closed: refused (or reset by
				// docker-proxy, which accepts on the host side).
				afterClose++
			case failed:
				bad++
				if len(badSamples) < 5 {
					badSamples = append(badSamples, fmt.Sprintf("%+.3fs (listener closed at %+.3fs) status %d %s %s",
						s.Start.Sub(sigAt).Seconds(), closedAt.Sub(sigAt).Seconds(), s.Status, s.ErrClass, s.Err))
				}
			}
		}
		res.Duration = exitDur
		res.Observed = fmt.Sprintf("readyz not-200 %s after SIGTERM; %d/%d requests started during the drain succeeded; %d failed after the listener closed (expected: refused or reset by docker-proxy); %d resets/EOFs/5xx on requests sent before it closed; exit %d after %s",
			readyDelay.Round(time.Millisecond), drainOK, duringDrain, afterClose, bad, st.ExitCode, exitDur.Round(time.Millisecond))
		res.Evidence = []string{
			timeline(trans, sigAt),
			"load: " + lr.Summary(),
			grep(raw, 14, `"shutdown requested"`, `"draining"`, `"stopping"`, `"stopped"`, `"stop failed"`, `"exit"`),
		}
		if len(badSamples) > 0 {
			res.Evidence = append(res.Evidence, "failed requests:\n"+strings.Join(badSamples, "\n"))
		}
		res.Status = report.Fail
		if werr == nil && ok && readyDelay <= 250*time.Millisecond && duringDrain > 0 && drainOK == duringDrain &&
			bad == 0 && st.ExitCode == 0 && exitDur < drain+stopTime {
			res.Status = report.Pass
		}
		return res
	})
}

// ---- P2 ----

type p2Variant struct {
	title    string
	env      map[string]string
	rate     int64
	expected string
	judge    func(ex exportResult, code int, exitDur time.Duration, es []logs.Entry) report.Status
}

func TestP2_SigtermDuringExport(t *testing.T) {
	ctx := context.Background()
	cutCleanly := func(ex exportResult, es []logs.Entry) bool {
		ab := logs.Find(es, "export aborted")
		return ex.ErrClass != "" && !ex.Complete && len(ab) == 1 && ab[0].Str("rows_sent") != "" && ab[0].Str("reason") != ""
	}
	poolClean := func(es []logs.Entry) bool {
		for _, e := range logs.Find(es, "stop failed") {
			if e.Str("service") == "postgres" {
				return false
			}
		}
		return true
	}
	variants := []p2Variant{
		{
			title: "(a) finish mode, export longer than the stop budget",
			env:   map[string]string{"PARCEL_EXPORT_ON_SHUTDOWN": "finish"},
			rate:  slowRate,
			expected: "the export keeps streaming through the drain and Shutdown, is cut when the stop budget runs out; the client sees a truncated stream (no clean EOF), " +
				"the log says rows sent and why; the pool closes cleanly after the handler released its connection; exit within the grace period",
			judge: func(ex exportResult, code int, d time.Duration, es []logs.Entry) report.Status {
				if cutCleanly(ex, es) && poolClean(es) && d < grace {
					return report.Pass
				}
				return report.Fail
			},
		},
		{
			title: "(b) cut mode",
			env:   map[string]string{"PARCEL_EXPORT_ON_SHUTDOWN": "cut"},
			rate:  slowRate,
			expected: "the export is cut as soon as the HTTP server starts shutting down (after the drain); truncated stream, log with rows sent and reason; " +
				"the pool closes cleanly; exit 0 shortly after the drain",
			judge: func(ex exportResult, code int, d time.Duration, es []logs.Entry) report.Status {
				if cutCleanly(ex, es) && poolClean(es) && code == 0 && d < drain+5*time.Second {
					return report.Pass
				}
				return report.Fail
			},
		},
		{
			title:    "(c) finish mode, export fits in the budget",
			env:      map[string]string{"PARCEL_EXPORT_ON_SHUTDOWN": "finish"},
			rate:     8 << 20,
			expected: "the export completes (all rows, X-Export-Complete trailer), then the process exits 0. " +
				"Partial when the server finished but bytes still in flight were lost when the container exited",
			judge: func(ex exportResult, code int, d time.Duration, es []logs.Entry) report.Status {
				fin := logs.Find(es, "export finished")
				serverDone := len(fin) == 1 && fin[0].Str("rows_sent") == fmt.Sprint(seedRows)
				switch {
				case ex.Complete && ex.Rows == seedRows && code == 0 && poolClean(es):
					return report.Pass
				case serverDone && code == 0 && poolClean(es):
					return report.Partial
				}
				return report.Fail
			},
		},
		{
			title: "(d) wrong registration order: pool before the API server",
			env:   map[string]string{"PARCEL_EXPORT_ON_SHUTDOWN": "finish", "PARCEL_DEBUG_POOL_FIRST": "true"},
			rate:  slowRate,
			expected: "watch item: the pool is stopped while the export still holds a connection. Record whether it deadlocks, panics, " +
				"or how long shutdown takes",
			judge: func(ex exportResult, code int, d time.Duration, es []logs.Entry) report.Status {
				return report.Observed
			},
		},
	}
	for _, v := range variants {
		repeat(t, "P2", v.title, func(t *testing.T, run int) report.Result {
			res := report.Result{Expected: v.expected}
			if err := freshAPI(ctx, v.env); err != nil {
				return errResult("P2", err)
			}
			exc := make(chan exportResult, 1)
			go func() { exc <- runExport(ctx, v.rate) }()
			time.Sleep(10 * time.Second)
			sigAt := time.Now()
			if err := project.Kill(ctx, service, "TERM"); err != nil {
				return errResult("P2", err)
			}
			st, exitDur, werr := project.WaitExit(ctx, service, grace+20*time.Second)
			var ex exportResult
			select {
			case ex = <-exc:
			case <-time.After(60 * time.Second):
				ex = exportResult{Err: "client still reading 60s after exit", ErrClass: "hung"}
			}
			raw, es := apiLogs(ctx)
			abortLine := "none"
			if fin := logs.Find(es, "export finished"); len(fin) > 0 {
				abortLine = fmt.Sprintf("none; export finished rows_sent=%s at %+.1fs", fin[0].Str("rows_sent"), fin[0].Time.Sub(sigAt).Seconds())
			}
			if ab := logs.Find(es, "export aborted"); len(ab) > 0 {
				abortLine = fmt.Sprintf("rows_sent=%s reason=%q at %+.1fs", ab[0].Str("rows_sent"), ab[0].Str("reason"), ab[0].Time.Sub(sigAt).Seconds())
			}
			killed := st.ExitCode == 137
			res.Duration = exitDur
			res.Observed = fmt.Sprintf("client: %s; log abort: %s; exit %d after %s (SIGKILLed=%v, wait err=%v)",
				ex, abortLine, st.ExitCode, exitDur.Round(100*time.Millisecond), killed, werr != nil)
			res.Evidence = []string{grep(raw, 24, `"shutdown requested"`, `"draining"`, `"stopping"`, `"stopped"`, `"stop failed"`,
				`"export aborted"`, `"export finished"`, `"http shutdown deadline`, `"exit"`, `"exiting"`, `/exports/`)}
			res.Status = v.judge(ex, st.ExitCode, exitDur, es)
			return res
		})
	}
}

// ---- P3 ----

// startAPIWithoutDB recreates parcel-api while Postgres is stopped.
func startAPIWithoutDB(ctx context.Context, env map[string]string) error {
	if _, err := project.Run(ctx, "stop", "-t", "5", "postgres"); err != nil {
		return err
	}
	if err := setEnv(env); err != nil {
		return err
	}
	_, err := project.Run(ctx, "up", "-d", "--force-recreate", "--no-deps", service)
	return err
}

func startDB(ctx context.Context) error {
	_, err := project.Run(ctx, "up", "-d", "--wait", "postgres")
	return err
}

func TestP3_DatabaseDownAtStartup(t *testing.T) {
	ctx := context.Background()
	defer startDB(ctx)

	repeat(t, "P3", "(a) database comes back during the retry", func(t *testing.T, run int) report.Result {
		res := report.Result{Expected: "retries with backoff, logs each attempt at WARN, readyz 503 while waiting, becomes ready once Postgres is back"}
		if err := startAPIWithoutDB(ctx, map[string]string{"PARCEL_DB_CONNECT_RETRY": "60s"}); err != nil {
			return errResult("P3", err)
		}
		t0 := time.Now()
		p := probe.Start(adminURL+"/readyz", 250*time.Millisecond)
		time.Sleep(8 * time.Second)
		if err := startDB(ctx); err != nil {
			p.Stop()
			return errResult("P3", err)
		}
		dbBack := time.Now()
		rerr := probe.WaitFor(ctx, adminURL+"/readyz", 200, 30*time.Second)
		readyAt := time.Now()
		trans := p.Stop()
		raw, es := apiLogs(ctx)
		attempts := logs.Find(es, "database unreachable, retrying")
		levels := map[string]int{}
		for _, a := range attempts {
			levels[a.Level]++
		}
		saw503 := slices.ContainsFunc(trans, func(tr probe.Transition) bool { return tr.Status == 503 })
		res.Observed = fmt.Sprintf("%d retry attempts logged (levels %v); readyz 503 while waiting=%v; ready %s after Postgres came back (err %v)",
			len(attempts), levels, saw503, readyAt.Sub(dbBack).Round(100*time.Millisecond), rerr)
		res.Duration = time.Since(t0)
		res.Evidence = []string{timeline(trans, t0), grep(raw, 14, `"database`, `"starting"`, `"started"`, `"running"`)}
		res.Status = report.Fail
		if rerr == nil && len(attempts) >= 2 && saw503 && levels["WARN"] == len(attempts) {
			res.Status = report.Pass
		}
		return res
	})

	repeat(t, "P3", "(b) database stays down past the retry limit", func(t *testing.T, run int) report.Result {
		res := report.Result{Expected: "exits non-zero shortly after PARCEL_DB_CONNECT_RETRY (6s), with one clear error; started services stopped"}
		if err := startAPIWithoutDB(ctx, map[string]string{"PARCEL_DB_CONNECT_RETRY": "6s"}); err != nil {
			return errResult("P3", err)
		}
		st, d, werr := project.WaitExit(ctx, service, 30*time.Second)
		raw, es := apiLogs(ctx)
		stopped := logs.Services(es, "stopping")
		res.Duration = d
		res.Observed = fmt.Sprintf("exit %d after %s (wait err %v); services stopped %v", st.ExitCode, d.Round(100*time.Millisecond), werr, stopped)
		res.Evidence = []string{grep(raw, 14, `"database`, `"start failed"`, `"stopping"`, `"exiting"`, `"exit"`)}
		res.Status = report.Fail
		if werr == nil && st.ExitCode != 0 && d < 15*time.Second && slices.Contains(stopped, "admin") {
			res.Status = report.Pass
		}
		_ = startDB(ctx)
		return res
	})

	repeat(t, "P3", "(c) SIGTERM during the retry", func(t *testing.T, run int) report.Result {
		res := report.Result{
			Expected: "SIGTERM aborts the retry promptly, the admin server is stopped, exit within a few seconds",
			Suspect:  "same root cause as C5: no signal handler during Start, and the start context ignores Run's context",
		}
		if err := startAPIWithoutDB(ctx, map[string]string{"PARCEL_DB_CONNECT_RETRY": "60s"}); err != nil {
			return errResult("P3", err)
		}
		time.Sleep(3 * time.Second)
		if err := project.Kill(ctx, service, "TERM"); err != nil {
			return errResult("P3", err)
		}
		st, d, werr := project.WaitExit(ctx, service, grace+10*time.Second)
		raw, es := apiLogs(ctx)
		stopped := logs.Services(es, "stopping")
		res.Duration = d
		res.Observed = fmt.Sprintf("exit %d after %s (wait err %v); services stopped %v", st.ExitCode, d.Round(time.Millisecond), werr, stopped)
		res.Evidence = []string{grep(raw, 10, `"database`, `"starting"`, `"stopping"`, `"exit"`)}
		res.Status, res.Verdict = report.Fail, report.Confirmed
		if werr == nil && d < 5*time.Second && slices.Contains(stopped, "admin") {
			res.Status, res.Verdict = report.Pass, report.Refuted
		}
		_ = startDB(ctx)
		return res
	})
}

// ---- P4 ----

func TestP4_DatabaseFailsDuringExport(t *testing.T) {
	ctx := context.Background()
	repeat(t, "P4", "Database fails during a long request", func(t *testing.T, run int) report.Result {
		res := report.Result{Expected: "the export ends with a logged error (request ID, rows sent); the client sees a failed stream, not a clean EOF; " +
			"the process keeps running; readyz 503 while the link is down; the pool recovers when it comes back"}
		if err := freshAPI(ctx, nil); err != nil {
			return errResult("P4", err)
		}
		exc := make(chan exportResult, 1)
		go func() { exc <- runExport(ctx, slowRate) }()
		time.Sleep(5 * time.Second)
		t0 := time.Now()
		p := probe.Start(adminURL+"/readyz", 250*time.Millisecond)
		if err := tc.AddToxic(ctx, "postgres", toxi.ResetPeer(0)); err != nil {
			p.Stop()
			return errResult("P4", err)
		}
		var ex exportResult
		select {
		case ex = <-exc:
		case <-time.After(15 * time.Second):
			ex = exportResult{Err: "still streaming 15s after reset_peer", ErrClass: "hung"}
		}
		time.Sleep(3 * time.Second)
		_ = tc.RemoveToxic(ctx, "postgres", "reset_peer")
		restored := time.Now()
		rerr := probe.WaitFor(ctx, adminURL+"/readyz", 200, 20*time.Second)
		recovered := time.Since(restored)
		trans := p.Stop()
		lookup := 0
		if resp, err := http.Get(apiURL + "/parcels/PD-0000-0001"); err == nil {
			lookup = resp.StatusCode
			resp.Body.Close()
		}
		st, _ := project.Inspect(ctx, service)
		raw, es := apiLogs(ctx)
		abortLine, withID := "none", false
		if ab := logs.Find(es, "export aborted"); len(ab) > 0 {
			abortLine = fmt.Sprintf("rows_sent=%s reason=%q err=%q", ab[0].Str("rows_sent"), ab[0].Str("reason"), ab[0].Str("err"))
			withID = ab[0].Str("request_id") != ""
		}
		saw503 := slices.ContainsFunc(trans, func(tr probe.Transition) bool { return tr.Status == 503 })
		res.Duration = time.Since(t0)
		res.Observed = fmt.Sprintf("client: %s; log: %s (request_id=%v); running=%v; readyz 503 during=%v; ready %s after restore (err %v); lookup after: %d",
			ex, abortLine, withID, st.Running, saw503, recovered.Round(100*time.Millisecond), rerr, lookup)
		res.Evidence = []string{timeline(trans, t0), grep(raw, 10, `"export aborted"`, `/exports/`, `"database error"`)}
		res.Status = report.Fail
		if ex.ErrClass != "" && ex.ErrClass != "hung" && withID && st.Running && saw503 && rerr == nil && lookup == 200 {
			res.Status = report.Pass
		}
		return res
	})
}

// ---- P5 ----

func TestP5_DatabaseLatency(t *testing.T) {
	ctx := context.Background()
	const lat = 60 * time.Second
	repeat(t, "P5", "Database latency (2s for 60s under load)", func(t *testing.T, run int) report.Result {
		res := report.Result{Expected: "no request hangs past its budget (1s DB + margin: 1.5s); 503/504 with a clear body; no goroutine pile-up; full recovery within 5s of removing the latency"}
		if err := freshAPI(ctx, nil); err != nil {
			return errResult("P5", err)
		}
		codes, err := createParcels(ctx, 200)
		if err != nil {
			return errResult("P5", err)
		}
		smp := startSampler(time.Second)
		lctx, stopLoad := context.WithCancel(ctx)
		resc := make(chan *load.Result, 1)
		go func() {
			resc <- load.Run(lctx, load.Config{Rate: 100, Timeout: 10 * time.Second, Request: mixed(codes, 10)})
		}()
		time.Sleep(10 * time.Second)
		on := time.Now()
		if err := tc.AddToxic(ctx, "postgres", toxi.Latency(2000)); err != nil {
			stopLoad()
			smp.Stop()
			return errResult("P5", err)
		}
		time.Sleep(5 * time.Second)
		body := ""
		if resp, err := http.Get(apiURL + "/parcels/" + codes[0]); err == nil {
			b, _ := io.ReadAll(resp.Body)
			resp.Body.Close()
			body = fmt.Sprintf("%d %s", resp.StatusCode, strings.TrimSpace(string(b)))
		}
		time.Sleep(lat - 5*time.Second)
		_ = tc.RemoveToxic(ctx, "postgres", "latency")
		off := time.Now()
		time.Sleep(15 * time.Second)
		stopLoad()
		lr := <-resc
		smp.Stop()

		var maxLat time.Duration
		during := map[int]int{}
		var lastBad time.Time
		for _, s := range lr.Samples {
			end := s.Start.Add(s.Latency)
			if !s.Start.Before(on) && s.Start.Before(off) {
				maxLat = max(maxLat, s.Latency)
				during[s.Status]++
			}
			if s.Start.After(off) && (s.Status != 200 && s.Status != 201) && end.After(lastBad) {
				lastBad = end
			}
		}
		recovery := time.Duration(0)
		if !lastBad.IsZero() {
			recovery = lastBad.Sub(off)
		}
		gBefore, _ := smp.maxIn(on.Add(-10*time.Second), on)
		gEarly, _ := smp.maxIn(on.Add(5*time.Second), on.Add(15*time.Second))
		gLate, _ := smp.maxIn(off.Add(-10*time.Second), off)
		gAfter, _ := smp.maxIn(off.Add(10*time.Second), off.Add(15*time.Second))
		raw, _ := apiLogs(ctx)
		res.Duration = time.Since(on)
		res.Observed = fmt.Sprintf("max latency during %s; statuses during %v; sample body %q; goroutines before %d, early in the incident %d, late in it %d, 10s after %d; last failure %s after removal",
			maxLat.Round(time.Millisecond), during, body, gBefore, gEarly, gLate, gAfter, recovery.Round(100*time.Millisecond))
		res.Evidence = []string{"load: " + lr.Summary(), grep(raw, 6, `"database error"`)}
		res.Status = report.Fail
		if maxLat <= 1500*time.Millisecond && recovery <= 5*time.Second && gLate <= gEarly*6/5+20 && strings.Contains(body, "error") {
			res.Status = report.Pass
		}
		return res
	})
}

// ---- P6 ----

func TestP6_PoolExhaustion(t *testing.T) {
	ctx := context.Background()
	repeat(t, "P6", "DB pool exhaustion (2 connections, 5 exports, lookups)", func(t *testing.T, run int) report.Result {
		res := report.Result{Expected: "lookups fail fast (503 within the 500ms acquire timeout) instead of hanging; this is logged; readiness stays up; shutdown does not deadlock"}
		if err := freshAPI(ctx, map[string]string{"PARCEL_DB_MAX_CONNS": "2"}); err != nil {
			return errResult("P6", err)
		}
		codes, err := createParcels(ctx, 50)
		if err != nil {
			return errResult("P6", err)
		}
		var wg sync.WaitGroup
		exports := make([]exportResult, 5)
		for i := range exports {
			wg.Add(1)
			go func(i int) { defer wg.Done(); exports[i] = runExport(ctx, 2<<20) }(i)
			time.Sleep(100 * time.Millisecond)
		}
		time.Sleep(time.Second)
		t0 := time.Now()
		p := probe.Start(adminURL+"/readyz", 250*time.Millisecond)
		lr := load.Run(ctx, load.Config{Rate: 50, Duration: 10 * time.Second, Request: mixed(codes, 0)})
		trans := p.Stop()
		if err := project.Kill(ctx, service, "TERM"); err != nil {
			return errResult("P6", err)
		}
		st, exitDur, werr := project.WaitExit(ctx, service, grace+10*time.Second)
		wg.Wait()
		var maxLat time.Duration
		for _, s := range lr.Samples {
			maxLat = max(maxLat, s.Latency)
		}
		exStatus := map[int]int{}
		for _, e := range exports {
			exStatus[e.Status]++
		}
		raw, _ := apiLogs(ctx)
		busy := strings.Count(raw, "no free database connection")
		ready := !slices.ContainsFunc(trans, func(tr probe.Transition) bool { return tr.Status != 200 })
		res.Duration = time.Since(t0)
		res.Observed = fmt.Sprintf("exports: statuses %v; lookups: %s, max latency %s; %d 'database busy' log lines; readyz always 200=%v; exit %d after %s (wait err %v)",
			exStatus, lr.Summary(), maxLat.Round(time.Millisecond), busy, ready, st.ExitCode, exitDur.Round(100*time.Millisecond), werr)
		res.Evidence = []string{timeline(trans, t0), grep(raw, 8, `"database error"`, `"stop failed"`, `"exit"`)}
		res.Status = report.Fail
		if werr == nil && st.ExitCode != 137 && maxLat < time.Second && busy > 0 && exStatus[503] == 3 {
			res.Status = report.Pass
		}
		return res
	})
}

// ---- P7 ----

func TestP7_LoadTest(t *testing.T) {
	if os.Getenv("GWT_P7") == "0" {
		rep.Add(report.Result{ID: "P7", Title: "Load test", Target: service, Status: report.Skipped, Observed: "GWT_P7=0"})
		return
	}
	ctx := context.Background()
	res := report.Result{ID: "P7", Title: "Load test (ramp to 1000 rps, 5 min)", Target: service,
		Expected: "lookups p99 under 50ms at 200 rps (requirement); record percentiles, memory and goroutines up to 1000 rps; under 1% errors"}
	if err := freshAPI(ctx, nil); err != nil {
		rep.Add(errResult("P7", err))
		return
	}
	codes, err := createParcels(ctx, 500)
	if err != nil {
		rep.Add(errResult("P7", err))
		return
	}
	smp := startSampler(2 * time.Second)
	t0 := time.Now()
	var lines []string
	var p99at200 time.Duration
	total, failed := 0, 0
	for _, stage := range []struct {
		rate int
		d    time.Duration
	}{{200, 30 * time.Second}, {400, 15 * time.Second}, {600, 15 * time.Second}, {800, 15 * time.Second}, {1000, 5 * time.Minute}} {
		from := time.Now()
		lr := load.Run(ctx, load.Config{Rate: stage.rate, Duration: stage.d, Request: mixed(codes, 10)})
		g, heap := smp.maxIn(from, time.Now())
		lines = append(lines, fmt.Sprintf("%4d rps for %s: %s; max goroutines %d, max heap %.1f MB", stage.rate, stage.d, lr.Summary(), g, float64(heap)/1e6))
		if stage.rate == 200 {
			p99at200 = lr.Percentile(99)
		}
		for _, s := range lr.Samples {
			total++
			if s.ErrClass != "" || s.Status >= 500 {
				failed++
			}
		}
		failed += lr.Dropped
	}
	smp.Stop()
	res.Duration = time.Since(t0)
	ratio := float64(failed) / float64(max(total, 1))
	res.Observed = fmt.Sprintf("p99 at 200 rps %s; %d requests, %.2f%% failed or dropped", p99at200.Round(100*time.Microsecond), total, ratio*100)
	res.Evidence = []string{strings.Join(lines, "\n")}
	res.Status = report.Fail
	if p99at200 < 50*time.Millisecond && ratio < 0.01 {
		res.Status = report.Pass
	}
	rep.Add(res)
	t.Logf("P7 [%s]: %s\n%s", res.Status, res.Observed, res.Evidence[0])
}
