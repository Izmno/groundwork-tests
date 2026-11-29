//go:build e2e

package checks

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Izmno/groundwork-tests/harness/compose"
	"github.com/Izmno/groundwork-tests/harness/probe"
	"github.com/Izmno/groundwork-tests/harness/report"
	"github.com/Izmno/groundwork-tests/harness/toxi"
)

const (
	suspectTwoPhase = "RunFunc cancels its context on Stop, the only shutdown signal, so a consumer that wants \"stop fetching, finish in-flight\" needs a second signal"
	suspectPartial  = "the RunFunc goroutine keeps running after its Stop times out and app.Main exits right away, so a job still running is killed mid-write (partial objects)"
)

func add(t *testing.T, res report.Result) {
	t.Helper()
	rep.Add(res)
	t.Logf("%s %s [%s]: %s", res.ID, res.Title, res.Status, res.Observed)
}

func faultsOn() map[string]string { return map[string]string{"THUMB_DEBUG_FAULTS": "true"} }

func merge(ms ...map[string]string) map[string]string {
	out := map[string]string{}
	for _, m := range ms {
		for k, v := range m {
			out[k] = v
		}
	}
	return out
}

// sigMidJob runs T1 and T2: 200 uploads, signal the target worker once it
// has `inflight` jobs running, then check that every image ends ready once.
func sigMidJob(t *testing.T, id, title, sig string, workerEnv map[string]string, n, inflight int, expected string) {
	ctx := context.Background()
	stack(t, true, map[string]map[string]string{"thumb-worker": workerEnv})
	res := report.Result{ID: id, Title: title, Target: "thumb-worker", Expected: expected}
	start := time.Now()

	var us []upload
	var wg sync.WaitGroup
	wg.Add(1)
	go func() { defer wg.Done(); us = uploadMany(ctx, n, 32, 0, goodImage()) }()
	got, err := waitMetric(workerAdminURL, "thumb_jobs_in_flight", func(v float64) bool { return v >= float64(inflight) }, 90*time.Second)
	if err != nil {
		wg.Wait()
		add(t, report.Result{ID: id, Title: title, Target: "thumb-worker", Status: report.Error, Observed: err.Error()})
		return
	}
	if err := project.Kill(ctx, "thumb-worker", sig); err != nil {
		t.Fatal(err)
	}
	st, stopDur, werr := project.WaitExit(ctx, "thumb-worker", 40*time.Second)
	wg.Wait()
	ids := accepted(us)
	timeout := 4 * time.Minute
	c, took, terr := waitTerminal(ctx, len(ids), timeout)
	checked, bad, _ := thumbsComplete(ctx)
	q, _ := natsState()
	retriedRows, _ := psql(ctx, `SELECT count(*) FROM images WHERE attempts > 1`)

	intake := logLines(ctx, "thumb-worker", "intake stopped", 1)
	finished := countLines(ctx, "thumb-worker", "in-flight jobs finished")
	canceled := logLines(ctx, "thumb-worker", "canceling in-flight jobs", 1)
	interrupted := countLines(ctx, "thumb-worker", "interrupted by shutdown")
	done := countLines(ctx, "thumb-worker", `"msg":"job done"`)

	res.Duration = time.Since(start)
	res.Observed = fmt.Sprintf("signal at %d in flight; uploads %s; worker exit %d after %s (wait err %v); all terminal after %s: %s; DLQ %d; rows delivered more than once %s; thumbnails checked %d, bad %d; worker log: jobs done %d, interrupted+nacked %d, finished-in-flight=%v, canceled-in-flight=%v",
		int(got), sortedKeys(statusCounts(us)), st.ExitCode, stopDur.Round(time.Millisecond), werr, took.Round(time.Second), c, q.DLQ, retriedRows,
		checked, len(bad), done, interrupted, finished > 0, len(canceled) > 0)
	res.Evidence = append(res.Evidence, strings.Join(append(intake, canceled...), "\n"))
	if len(bad) > 0 {
		res.Evidence = append(res.Evidence, strings.Join(bad[:min(5, len(bad))], "\n"))
	}
	ok := terr == nil && c.Ready == len(ids) && c.Failed == 0 && len(ids) == n && len(bad) == 0
	switch sig {
	case "TERM":
		ok = ok && st.ExitCode == 0 && werr == nil
	}
	res.Status = report.Fail
	if ok {
		res.Status = report.Pass
	}
	if sig == "KILL" {
		res.Suspect, res.Verdict = suspectPartial, report.Inconclusive
	}
	add(t, res)
}

// TestT1 sends SIGTERM to a worker with 10 jobs in flight that fit the stop
// budget, then repeats with jobs that cannot fit it.
func TestT1(t *testing.T) {
	sigMidJob(t, "T1", "(a) SIGTERM mid-job, jobs fit the stop budget", "TERM",
		merge(faultsOn(), map[string]string{"THUMB_CONCURRENCY": "10", "THUMB_EXTRA_WORK": "3s"}), 200, 10,
		"worker stops fetching at once, finishes its 10 in-flight jobs and acks them, exits 0; every upload ends ready exactly once, failed = 0")
	sigMidJob(t, "T1", "(b) SIGTERM mid-job, jobs exceed the stop budget", "TERM",
		merge(faultsOn(), map[string]string{"THUMB_CONCURRENCY": "6", "THUMB_EXTRA_WORK": "20s", "THUMB_STOP_TIMEOUT": "5s"}), 60, 6,
		"jobs that cannot finish within THUMB_STOP_TIMEOUT=5s are nacked so another replica takes them; exit 0 within the grace period; every upload ends ready, failed = 0")
	rep.Add(report.Result{ID: "T1", Title: "two-phase shutdown", Target: "thumb-worker", Status: report.Observed,
		Expected: "record how the scenario got \"stop intake, finish in-flight, then hard deadline\"",
		Observed: "a custom app.Service (internal/platform/pool.go): Stop closes an intake channel, waits for in-flight jobs until 2s before the Stop deadline, then cancels a separate job context so jobs nack; RunFunc could not express this",
		Suspect:  suspectTwoPhase, Verdict: report.Confirmed})
}

// TestT2 sends SIGKILL to a worker with 10 jobs in flight.
func TestT2(t *testing.T) {
	sigMidJob(t, "T2", "SIGKILL mid-job", "KILL",
		merge(faultsOn(), map[string]string{"THUMB_CONCURRENCY": "10", "THUMB_EXTRA_WORK": "3s"}), 200, 10,
		"unacked jobs are redelivered after AckWait (30s); every upload ends ready, failed = 0, no partial thumbnails")
}

// TestT3 uploads a corrupt JPEG and one that makes the decoder panic.
func TestT3(t *testing.T) {
	ctx := context.Background()
	stack(t, false, map[string]map[string]string{"thumb-worker": faultsOn()})
	cid0, _ := project.Container(ctx, "thumb-worker")
	start := time.Now()
	bad := []upload{postImage(ctx, corruptJPEG()), postImage(ctx, panicJPEG())}
	good := uploadMany(ctx, 5, 5, 0, goodImage())
	ids := accepted(append(bad, good...))
	c, took, terr := waitTerminal(ctx, len(ids), 90*time.Second)
	q, _ := natsState()
	st, _ := project.Inspect(ctx, "thumb-worker")
	cid1, _ := project.Container(ctx, "thumb-worker")
	reasons, _ := psql(ctx, `SELECT id || ' attempts=' || attempts || ' reason=' || coalesce(reason, '') FROM images WHERE status='failed'`)
	panics := logLines(ctx, "thumb-worker", `"msg":"job panicked"`, 1)
	stackWithID := len(panics) > 0 && strings.Contains(panics[0], bad[1].ID) && strings.Contains(panics[0], "goroutine")
	exits := countLines(ctx, "thumb-worker", `"msg":"stopping"`)
	res := report.Result{ID: "T3", Title: "Poison message", Target: "thumb-worker", Duration: time.Since(start),
		Expected: "the panic is recovered per job and logged with stack and image ID; the job is nacked, dead-lettered after 5 attempts and the row is failed with a reason; the worker never restarts",
		Observed: fmt.Sprintf("uploads %s; terminal after %s: %s; DLQ messages %d; panic logged with stack and id=%v; worker running=%v, same container=%v, lifecycle stops=%d",
			sortedKeys(statusCounts(append(bad, good...))), took.Round(time.Second), c, q.DLQ, stackWithID, st.Running, cid0 == cid1, exits),
		Evidence: []string{reasons}}
	if len(panics) > 0 {
		res.Evidence = append(res.Evidence, panics[0][:min(len(panics[0]), 1500)])
	}
	res.Status = report.Fail
	if terr == nil && c.Failed == 2 && c.Ready == 5 && q.DLQ == 2 && stackWithID && st.Running && cid0 == cid1 && exits == 0 &&
		strings.Count(reasons, "attempts=5") == 2 {
		res.Status = report.Pass
	}
	add(t, res)
	add(t, report.Result{ID: "T3", Title: "per-job isolation", Target: "thumb-worker", Status: report.Observed,
		Expected: "record what per-job isolation the scenario had to build",
		Observed: "jobs run on goroutines owned by the pool with their own recover (safeProcess, 10 lines); app.Go or a bare RunFunc would turn one poison image into a process shutdown (C7 b: app.Go panic exits 1)"})
}

// TestT4 pauses NATS for 60s under upload load.
func TestT4(t *testing.T) {
	ctx := context.Background()
	stack(t, false, map[string]map[string]string{"thumb-worker": faultsOn(), "upload-api": {"UPLOAD_DEBUG_FAULTS": "true"}})
	cid0, _ := project.Container(ctx, "thumb-worker")
	pu := probe.Start(uploadAdminURL+"/readyz", 250*time.Millisecond)
	pw := probe.Start(workerAdminURL+"/readyz", 250*time.Millisecond)
	t0 := time.Now()
	var us []upload
	var wg sync.WaitGroup
	wg.Add(1)
	go func() { defer wg.Done(); us = uploadMany(ctx, 500, 32, 5, goodImage()) }() // 100s at 5/s
	time.Sleep(15 * time.Second)
	pauseAt := time.Now()
	if err := project.Pause(ctx, "nats"); err != nil {
		t.Fatal(err)
	}
	time.Sleep(60 * time.Second)
	// Jobs published while `docker unpause` runs are acknowledged before it
	// returns, so "during the pause" ends when the command starts.
	unpauseStart := time.Now()
	if err := project.Unpause(ctx, "nats"); err != nil {
		t.Fatal(err)
	}
	unpauseAt := time.Now()
	wg.Wait()
	ids := accepted(us)
	c, took, terr := waitTerminal(ctx, len(ids), 4*time.Minute)
	tu, tw := pu.Stop(), pw.Stop()
	cid1, _ := project.Container(ctx, "thumb-worker")
	st, _ := project.Inspect(ctx, "thumb-worker")

	var during, after = map[int]int{}, map[int]int{}
	var odd []string
	for _, u := range us {
		switch {
		case u.At.After(pauseAt.Add(10*time.Second)) && u.At.Add(u.Latency).Before(unpauseStart):
			during[u.Status]++
			if u.Status == 202 {
				odd = append(odd, fmt.Sprintf("202 sent at pause%+v, answered after %s, id %s", u.At.Sub(pauseAt).Round(time.Millisecond), u.Latency.Round(time.Millisecond), u.ID))
			}
		case u.At.After(unpauseAt.Add(15 * time.Second)):
			after[u.Status]++
		}
	}
	_, uDown := probe.FirstAfter(tu, pauseAt, func(s int) bool { return s != 200 })
	_, wDown := probe.FirstAfter(tw, pauseAt, func(s int) bool { return s != 200 })
	// The probe can see readiness return before Unpause itself returns.
	_, uBack := probe.FirstAfter(tu, pauseAt.Add(10*time.Second), func(s int) bool { return s == 200 })
	_, wBack := probe.FirstAfter(tw, pauseAt.Add(10*time.Second), func(s int) bool { return s == 200 })
	skipped, _ := metrics(workerAdminURL)
	res := report.Result{ID: "T4", Title: "Queue outage", Target: "upload-api + thumb-worker", Duration: time.Since(t0),
		Expected: "503 for uploads during the pause, never 202 for an unpublished job; readiness reflects the outage; workers reconnect without a restart; nothing lost after unpause",
		Observed: fmt.Sprintf("uploads %s; answered during the pause (sent from +10s) %s; after recovery %s; terminal after %s: %s (accepted %d); readiness down/up: upload-api %v/%v, worker %v/%v; worker same container=%v running=%v; jobs skipped (row gone) %v",
			sortedKeys(statusCounts(us)), sortedKeys(during), sortedKeys(after), took.Round(time.Second), c, len(ids),
			uDown, uBack, wDown, wBack, cid0 == cid1, st.Running, skipped["thumb_jobs_skipped_total"]),
		Evidence: []string{"202 answered during the pause:\n" + strings.Join(odd, "\n"), "readyz probes time out after 250ms (the probe interval); a timeout counts as not ready", "upload-api\n" + timeline(tu, t0), "thumb-worker\n" + timeline(tw, t0)}}
	res.Status = report.Fail
	if terr == nil && c.Ready == len(ids) && c.Total == len(ids) && during[202] == 0 && uDown && uBack && wDown && wBack && cid0 == cid1 && st.Running {
		res.Status = report.Pass
	}
	add(t, res)
}

// TestT5 adds 5s of latency between the worker and MinIO.
func TestT5(t *testing.T) {
	ctx := context.Background()
	stack(t, false, map[string]map[string]string{"thumb-worker": merge(faultsOn(), map[string]string{"THUMB_JOB_TIMEOUT": "6s", "THUMB_EXTRA_WORK": "0s"})})
	tc := toxi.New(toxiURL)
	defer tc.Reset(ctx)
	start := time.Now()
	m0, _ := metrics(workerAdminURL)
	base := m0["go_goroutines"]
	lat := toxi.Latency(5000)
	if err := tc.AddToxic(ctx, "minio_worker", lat); err != nil {
		t.Fatal(err)
	}
	ids := accepted(uploadMany(ctx, 8, 8, 0, goodImage()))
	time.Sleep(15 * time.Second)
	m1, _ := metrics(workerAdminURL)
	timeouts := countLines(ctx, "thumb-worker", "deadline exceeded")
	peak := m1["go_goroutines"]
	if err := tc.Reset(ctx); err != nil {
		t.Fatal(err)
	}
	c, took, terr := waitTerminal(ctx, len(ids), 90*time.Second)
	time.Sleep(3 * time.Second)
	m2, _ := metrics(workerAdminURL)
	after := m2["go_goroutines"]

	// SIGTERM while the latency is back and jobs are stuck on it.
	if err := tc.AddToxic(ctx, "minio_worker", lat); err != nil {
		t.Fatal(err)
	}
	_ = uploadMany(ctx, 4, 4, 0, goodImage())
	_, _ = waitMetric(workerAdminURL, "thumb_jobs_in_flight", func(v float64) bool { return v > 0 }, 10*time.Second)
	time.Sleep(2 * time.Second)
	_ = project.Kill(ctx, "thumb-worker", "TERM")
	st, stopDur, werr := project.WaitExit(ctx, "thumb-worker", 40*time.Second)

	res := report.Result{ID: "T5", Title: "Object storage slow", Target: "thumb-worker", Duration: time.Since(start),
		Expected: "job timeouts fire, jobs are nacked and retried, no goroutines leak, the worker stays responsive to SIGTERM",
		Observed: fmt.Sprintf("with 5s latency for 15s: retried %v, deadline-exceeded log lines %d; after removing it, terminal after %s: %s; goroutines baseline %v, during %v, after %v; SIGTERM under latency: exit %d after %s (wait err %v)",
			m1["thumb_jobs_retried_total"], timeouts, took.Round(time.Second), c, base, peak, after, st.ExitCode, stopDur.Round(time.Millisecond), werr)}
	res.Evidence = logLines(ctx, "thumb-worker", "nacked for retry", 2)
	res.Status = report.Fail
	if m1["thumb_jobs_retried_total"] > 0 && terr == nil && c.Ready == len(ids) && after <= base+20 && werr == nil && st.ExitCode == 0 && stopDur < 30*time.Second {
		res.Status = report.Pass
	}
	if terr == nil && c.Failed > 0 {
		res.Status = report.Partial
	}
	add(t, res)
}

type sample struct {
	At                                      time.Duration
	Heap, InFlight, Pending, AckPending, Gor float64
}

// TestT6 uploads 5000 images in one minute to one worker at concurrency 2.
func TestT6(t *testing.T) {
	ctx := context.Background()
	stack(t, false, map[string]map[string]string{"thumb-worker": merge(faultsOn(), map[string]string{"THUMB_CONCURRENCY": "2"})})
	start := time.Now()
	var samples []sample
	stop := make(chan struct{})
	var swg sync.WaitGroup
	swg.Add(1)
	go func() {
		defer swg.Done()
		tk := time.NewTicker(5 * time.Second)
		defer tk.Stop()
		for {
			if m, err := metrics(workerAdminURL); err == nil {
				samples = append(samples, sample{time.Since(start).Round(time.Second), m["go_memstats_heap_inuse_bytes"], m["thumb_jobs_in_flight"],
					m["thumb_queue_pending"], m["thumb_queue_ack_pending"], m["go_goroutines"]})
			}
			select {
			case <-stop:
				return
			case <-tk.C:
			}
		}
	}()
	us := uploadMany(ctx, 5000, 64, 84, goodImage())
	upDur := time.Since(start)
	time.Sleep(30 * time.Second)
	close(stop)
	swg.Wait()
	q, _ := natsState()

	var maxHeap, maxAck, maxPending, maxInFlight float64
	var tl strings.Builder
	for _, s := range samples {
		maxHeap, maxAck = max(maxHeap, s.Heap), max(maxAck, s.AckPending)
		maxPending, maxInFlight = max(maxPending, s.Pending), max(maxInFlight, s.InFlight)
		fmt.Fprintf(&tl, "+%-5s heap=%5.1fMB in_flight=%v queue_pending=%v ack_pending=%v goroutines=%v\n", s.At, s.Heap/1e6, s.InFlight, s.Pending, s.AckPending, s.Gor)
	}
	res := report.Result{ID: "T6", Title: "Backpressure", Target: "thumb-worker", Duration: time.Since(start),
		Expected: "worker memory stays bounded: the heap does not grow with the backlog (no prefetch of thousands of jobs); queue depth grows and is visible on /metrics; nothing times out in the queue because of prefetch",
		Observed: fmt.Sprintf("uploads %s in %s; max heap %.1fMB; max in flight %v; max ack pending %v (concurrency 2); max queue_pending on /metrics %v; redelivered %d",
			sortedKeys(statusCounts(us)), upDur.Round(time.Second), maxHeap/1e6, maxInFlight, maxAck, maxPending, q.Redelivered),
		Evidence: []string{tl.String()}}
	// Bounded means the heap does not follow the queue depth: compare the
	// peak while the backlog was under 1000 with the peak after it passed 3000.
	var early, late float64
	for _, s := range samples {
		if s.Pending < 1000 {
			early = max(early, s.Heap)
		}
		if s.Pending > 3000 {
			late = max(late, s.Heap)
		}
	}
	res.Observed += fmt.Sprintf("; heap peak with backlog <1000: %.1fMB, with backlog >3000: %.1fMB", early/1e6, late/1e6)
	res.Status = report.Fail
	if late <= early*1.25 && maxHeap < 256e6 && maxAck <= 2 && maxPending > 1000 && q.Redelivered == 0 {
		res.Status = report.Pass
	}
	add(t, res)
}

// TestT7 scales workers from 3 to 1 under load.
func TestT7(t *testing.T) {
	ctx := context.Background()
	env := merge(faultsOn())
	stack(t, true, map[string]map[string]string{"thumb-worker": env, "thumb-worker-2": env, "thumb-worker-3": env})
	start := time.Now()
	var us []upload
	var wg sync.WaitGroup
	wg.Add(1)
	go func() { defer wg.Done(); us = uploadMany(ctx, 300, 32, 10, goodImage()) }()
	time.Sleep(15 * time.Second)
	type stopped struct {
		st  compose.State
		dur time.Duration
		err error
	}
	results := make([]stopped, 2)
	var swg sync.WaitGroup
	for i, svc := range []string{"thumb-worker-2", "thumb-worker-3"} {
		swg.Add(1)
		go func() {
			defer swg.Done()
			t0 := time.Now()
			err := project.Stop(ctx, svc)
			st, _ := project.Inspect(ctx, svc)
			results[i] = stopped{st, time.Since(t0), err}
		}()
	}
	swg.Wait()
	wg.Wait()
	ids := accepted(us)
	c, took, terr := waitTerminal(ctx, len(ids), 5*time.Minute)
	checked, bad, _ := thumbsComplete(ctx)
	interrupted := countLines(ctx, "thumb-worker-2", "interrupted by shutdown") + countLines(ctx, "thumb-worker-3", "interrupted by shutdown")
	finished := countLines(ctx, "thumb-worker-2", "in-flight jobs finished") + countLines(ctx, "thumb-worker-3", "in-flight jobs finished")
	res := report.Result{ID: "T7", Title: "Worker scale-down during load", Target: "thumb-worker-2, thumb-worker-3", Duration: time.Since(start),
		Expected: "same guarantees as T1 on each removed replica",
		Observed: fmt.Sprintf("uploads %s; worker-2 exit %d after %s, worker-3 exit %d after %s; finished in-flight on %d of 2; interrupted %d; terminal after %s: %s; thumbnails checked %d, bad %d",
			sortedKeys(statusCounts(us)), results[0].st.ExitCode, results[0].dur.Round(time.Millisecond), results[1].st.ExitCode, results[1].dur.Round(time.Millisecond),
			finished, interrupted, took.Round(time.Second), c, checked, len(bad))}
	res.Evidence = append(logLines(ctx, "thumb-worker-2", "intake stopped", 1), logLines(ctx, "thumb-worker-3", "intake stopped", 1)...)
	res.Status = report.Fail
	if terr == nil && c.Ready == len(ids) && len(ids) == 300 && c.Failed == 0 && len(bad) == 0 &&
		results[0].st.ExitCode == 0 && results[1].st.ExitCode == 0 && results[0].dur < 30*time.Second && results[1].dur < 30*time.Second {
		res.Status = report.Pass
	}
	add(t, res)
	downAll(ctx)
}
