//go:build e2e

package checks

import (
	"bytes"
	"context"
	"fmt"
	"net/http"
	"os/exec"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Izmno/groundwork-tests/harness/logs"
	"github.com/Izmno/groundwork-tests/harness/probe"
	"github.com/Izmno/groundwork-tests/harness/report"
	"github.com/Izmno/groundwork-tests/harness/toxi"
)

const settleTimeout = 3 * time.Minute

func record(t *testing.T, res report.Result) {
	t.Helper()
	rep.Add(res)
	t.Logf("%s %s [%s]: %s", res.ID, res.Title, res.Status, res.Observed)
}

func harnessErr(t *testing.T, id, title, target string, err error) {
	t.Helper()
	record(t, report.Result{ID: id, Title: title, Target: target, Status: report.Error, Observed: err.Error()})
}

func tail(raw string, n int) string {
	lines := strings.Split(strings.TrimRight(raw, "\n"), "\n")
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	return strings.Join(lines, "\n")
}

// ---- L1 ----

// TestL1_SigtermRelayDuringBurst: 500 charges/s for 30s, SIGTERM one relay
// replica 10s in.
func TestL1_SigtermRelayDuringBurst(t *testing.T) {
	runs(t, "L1", func(t *testing.T, run string) {
		ctx := context.Background()
		title := "SIGTERM on the relay during a burst" + run
		if err := reset(ctx, nil); err != nil {
			harnessErr(t, "L1", title, "relay-1", err)
			return
		}
		wait, _ := background(apiURL, 500, 30*time.Second)
		time.Sleep(10 * time.Second)
		_ = project.Kill(ctx, "relay-1", "TERM")
		st, dur, err := project.WaitExit(ctx, "relay-1", 35*time.Second)
		lr := wait()
		if err != nil {
			harnessErr(t, "L1", title, "relay-1", err)
			return
		}
		snap, took, serr := settle(ctx, settleTimeout)
		raw, es := serviceLogs(ctx, "relay-1")
		stops := logs.Services(es, "stopping")
		orderOK := before(stops, "relay", "nats-producer") && before(stops, "nats-producer", "ledger-db")
		completed := logs.Has(es, "relay: in-flight batch completed during shutdown")
		between := logs.Has(es, "relay loop stopped between batches")
		res := report.Result{ID: "L1", Title: title, Target: "relay-1", Duration: dur,
			Expected: "relay exits 0 within the grace period; its in-flight batch completes or rolls back; relay stops before the producer, which stops before the DB pool; invariant holds",
			Observed: fmt.Sprintf("exit %d after %s; stop order %v; in-flight batch completed=%v, stopped between batches=%v; load: %d non-2xx of %d; settled in %s: %s (err %v)",
				st.ExitCode, dur.Round(time.Millisecond), stops, completed, between, non2xx(lr), len(lr.Samples), took.Round(time.Millisecond), snap, errOrNone(serr)),
			Evidence: []string{lr.Summary(), grepLines(raw, `"stopping"`, `"stopped"`, "in-flight", "between batches", "producer", "exit")}}
		switch {
		case serr != nil || !snap.Holds():
			res.Status = report.Fail
		case st.ExitCode == 0 && orderOK && (completed || between) && dur < 10*time.Second:
			res.Status = report.Pass
		default:
			res.Status = report.Partial
		}
		record(t, res)
	})
}

// ---- L2 ----

// TestL2_CrashBetweenPublishAndMark: relay-1 SIGKILLs itself after the
// broker acked a batch and before the rows are marked sent.
func TestL2_CrashBetweenPublishAndMark(t *testing.T) {
	runs(t, "L2", func(t *testing.T, run string) {
		ctx := context.Background()
		title := "Crash between publish and mark" + run
		if err := reset(ctx, nil); err != nil {
			harnessErr(t, "L2", title, "relay-1", err)
			return
		}
		before0, err := snapshot(ctx)
		if err != nil {
			harnessErr(t, "L2", title, "relay-1", err)
			return
		}
		wait, _ := background(apiURL, 200, 20*time.Second)
		time.Sleep(3 * time.Second)
		if code, err := post(relay1Admin + "/debug/crash-after-publish"); err != nil || code != http.StatusAccepted {
			harnessErr(t, "L2", title, "relay-1", fmt.Errorf("arm crash: %d %v", code, err))
			return
		}
		const frozeMsg = "debug: batch published, freezing before marking it sent"
		deadline := time.Now().Add(20 * time.Second)
		for time.Now().Before(deadline) {
			if _, es := serviceLogs(ctx, "relay-1"); logs.Has(es, frozeMsg) {
				break
			}
			time.Sleep(50 * time.Millisecond)
		}
		_ = project.Kill(ctx, "relay-1", "KILL")
		st, _, err := project.WaitExit(ctx, "relay-1", 20*time.Second)
		lr := wait()
		if err != nil {
			harnessErr(t, "L2", title, "relay-1", err)
			return
		}
		snap, took, serr := settle(ctx, settleTimeout)
		raw, es := serviceLogs(ctx, "relay-1")
		crashLine := logs.Find(es, "debug: batch published, freezing before marking it sent")
		rows := "?"
		if len(crashLine) > 0 {
			rows = crashLine[0].Str("rows")
		}
		dups := snap.Duplicates - before0.Duplicates
		viol := snap.Violations - before0.Violations
		res := report.Result{ID: "L2", Title: title, Target: "relay-1",
			Expected: "the other replica publishes the rows again; the consumer deduplicates them; per-card order holds; invariant holds",
			Observed: fmt.Sprintf("relay-1 exit %d after publishing %s rows; duplicate deliveries absorbed by the consumer: %d; new order violations: %d; settled in %s: %s (err %v); load %d non-2xx of %d",
				st.ExitCode, rows, dups, viol, took.Round(time.Millisecond), snap, errOrNone(serr), non2xx(lr), len(lr.Samples)),
			Evidence: []string{tail(raw, 6)}}
		switch {
		case serr != nil || !snap.Holds() || viol > 0:
			res.Status = report.Fail
		case len(crashLine) > 0 && st.ExitCode == 137 && dups > 0:
			res.Status = report.Pass
		default:
			res.Status = report.Partial
			res.Observed += " (crash or redelivery not observed)"
		}
		record(t, res)
	})
}

// ---- L3 ----

// TestL3_BrokerPartition cuts both relays off the broker for 60s under
// load.
func TestL3_BrokerPartition(t *testing.T) {
	runs(t, "L3", func(t *testing.T, run string) {
		ctx := context.Background()
		title := "Broker partition" + run
		if err := reset(ctx, nil); err != nil {
			harnessErr(t, "L3", title, "relay-1", err)
			return
		}
		tc := toxi.New(toxiURL)
		defer tc.Reset(ctx)
		before0, _ := snapshot(ctx)
		wait, _ := background(apiURL, 100, 90*time.Second)
		time.Sleep(10 * time.Second)
		s0 := stats(relay1Admin)
		if err := tc.SetEnabled(ctx, "nats-relay", false); err != nil {
			harnessErr(t, "L3", title, "relay-1", err)
			return
		}
		cut := time.Now()
		time.Sleep(10 * time.Second)
		u10 := unsent(ctx)
		time.Sleep(48 * time.Second)
		u58 := unsent(ctx)
		s1 := stats(relay1Admin)
		if err := tc.SetEnabled(ctx, "nats-relay", true); err != nil {
			harnessErr(t, "L3", title, "relay-1", err)
			return
		}
		restored := time.Now()
		lr := wait()
		snap, _, serr := settle(ctx, settleTimeout)
		drained := time.Since(restored)
		raw, es := serviceLogs(ctx, "relay-1")
		var esWin []logs.Entry
		for _, e := range es {
			if e.Time.After(cut.Add(-time.Second)) {
				esWin = append(esWin, e)
			}
		}
		failingLogs := count(esWin, "relay batches failing")
		recoverLogs := count(esWin, "relay batches succeeding again")
		disc := count(esWin, "broker disconnected")
		attempts := num(s1, "failed_batches") - num(s0, "failed_batches")
		viol := snap.Violations - before0.Violations
		res := report.Result{ID: "L3", Title: title, Target: "relay-1",
			Expected: "outbox grows; the API keeps accepting charges; the relay retries with backoff and logs once per state change; the backlog drains after reconnect in per-card order; invariant holds",
			Observed: fmt.Sprintf("unsent rows 10s into the partition %d, at 58s %d; API %d non-2xx of %d; relay-1 failed attempts during the partition %d, logged 'failing' %d time(s), 'succeeding again' %d time(s), 'broker disconnected' %d time(s); backlog drained and applied %s after reconnect; new order violations %d; %s (err %v)",
				u10, u58, non2xx(lr), len(lr.Samples), attempts, failingLogs, recoverLogs, disc, drained.Round(time.Second), viol, snap, errOrNone(serr)),
			Evidence: []string{lr.Summary(), grepLines(raw, "failing", "succeeding", "broker")}}
		switch {
		case serr != nil || !snap.Holds() || viol > 0:
			res.Status = report.Fail
		case u58 > u10 && u10 > 0 && non2xx(lr) == 0 && failingLogs == 1 && recoverLogs == 1:
			res.Status = report.Pass
		default:
			res.Status = report.Partial
		}
		record(t, res)
	})
}

// ---- L4 ----

// TestL4_CombinedStopOrder runs api + relay in one binary and sends SIGTERM
// under load. The second variant registers the DB pool last (wrong order)
// to see whether the mistake is detectable.
func TestL4_CombinedStopOrder(t *testing.T) {
	for _, wrong := range []bool{false, true} {
		name := "L4"
		if wrong {
			name = "L4b"
		}
		runs(t, name, func(t *testing.T, run string) { l4(t, run, wrong) })
	}
	_ = reset(context.Background(), nil)
}

func l4(t *testing.T, run string, wrong bool) {
	ctx := context.Background()
	id, title := "L4", "Stop ordering in the combined binary"+run
	want := []string{"api", "relay", "nats-producer", "ledger-db", "admin"}
	if wrong {
		id, title = "L4b", "Wrong registration order in the combined binary"+run
	}
	if err := reset(ctx, nil); err != nil {
		harnessErr(t, id, title, "ledger-combined", err)
		return
	}
	for _, s := range []string{"ledger-api", "relay-1", "relay-2"} {
		_ = project.Stop(ctx, s)
	}
	env := map[string]map[string]string{"ledger-combined": {"LEDGER_DEBUG_FAULTS": "true"}}
	if wrong {
		env["ledger-combined"]["LEDGER_DEBUG_WRONG_ORDER"] = "true"
	}
	if err := project.SetEnv(env); err != nil {
		harnessErr(t, id, title, "ledger-combined", err)
		return
	}
	if _, err := project.Run(ctx, "up", "-d", "--force-recreate", "--no-deps", "ledger-combined"); err != nil {
		harnessErr(t, id, title, "ledger-combined", err)
		return
	}
	if err := probe.WaitFor(ctx, combAdmin+"/readyz", 200, 60*time.Second); err != nil {
		harnessErr(t, id, title, "ledger-combined", err)
		return
	}
	wait, cancel := background(combinedURL, 300, 20*time.Second)
	time.Sleep(8 * time.Second)
	sent := time.Now()
	_ = project.Kill(ctx, "ledger-combined", "TERM")
	st, dur, err := project.WaitExit(ctx, "ledger-combined", 35*time.Second)
	time.Sleep(time.Second)
	cancel()
	lr := wait()
	if err != nil {
		harnessErr(t, id, title, "ledger-combined", err)
		return
	}
	raw, es := serviceLogs(ctx, "ledger-combined")
	stops := logs.Services(es, "stopping")
	var got []string
	for _, s := range stops {
		if !strings.HasPrefix(s, "debug-") {
			got = append(got, s)
		}
	}
	orderOK := strings.Join(got, ",") == strings.Join(want, ",")
	completed := logs.Has(es, "relay: in-flight batch completed during shutdown") || logs.Has(es, "relay loop stopped between batches")
	failedBatch := logs.Has(es, "relay: in-flight batch failed during shutdown")
	errLines := 0
	for _, e := range es {
		if e.Level == "ERROR" && e.Time.After(sent) {
			errLines++
		}
	}
	// 5xx responses after SIGTERM (connection refusals are expected once
	// the listener is closed and are not counted).
	var after5xx int
	for _, s := range lr.Samples {
		if s.Start.After(sent) && s.Status >= 500 {
			after5xx++
		}
	}
	// Restart the relays so anything left in the outbox drains.
	_ = reset(ctx, nil)
	snap, _, serr := settle(ctx, settleTimeout)
	res := report.Result{ID: id, Title: title, Target: "ledger-combined", Duration: dur,
		Observed: fmt.Sprintf("exit %d after %s; stop order %v; relay batch completed=%v, failed during shutdown=%v; ERROR log lines after SIGTERM %d; 5xx responses after SIGTERM %d; %s (err %v)",
			st.ExitCode, dur.Round(time.Millisecond), got, completed, failedBatch, errLines, after5xx, snap, errOrNone(serr)),
		Evidence: []string{lr.Summary(), grepLines(raw, `"stopping"`, `"stopped"`, "in-flight", "between batches", "producer", "request failed", `"exit"`, "service failure")}}
	if !wrong {
		res.Expected = "stop order api, relay, nats-producer, ledger-db (then admin) from registration order alone; relay finishes its batch; exit 0; invariant holds"
		switch {
		case serr != nil || !snap.Holds():
			res.Status = report.Fail
		case orderOK && completed && st.ExitCode == 0:
			res.Status = report.Pass
		default:
			res.Status = report.Partial
		}
	} else {
		res.Status = report.Observed
		res.Expected = "with the DB pool registered last it stops first; record whether anything (exit code, error logs) makes the mistake detectable"
	}
	record(t, res)
}

// ---- L5 ----

// TestL5_ConsumerDBFailure blackholes the totals database for 30s under
// load.
func TestL5_ConsumerDBFailure(t *testing.T) {
	runs(t, "L5", func(t *testing.T, run string) {
		ctx := context.Background()
		title := "Consumer DB failure" + run
		if err := reset(ctx, nil); err != nil {
			harnessErr(t, "L5", title, "totals-consumer", err)
			return
		}
		tc := toxi.New(toxiURL)
		defer tc.Reset(ctx)
		before0, _ := snapshot(ctx)
		wait, _ := background(apiURL, 100, 50*time.Second)
		time.Sleep(5 * time.Second)
		s0 := stats(totalsAdmin)
		for _, stream := range []string{"upstream", "downstream"} {
			tx := toxi.Timeout(0)
			tx.Name, tx.Stream = "timeout_"+stream, stream
			if err := tc.AddToxic(ctx, "pg-totals", tx); err != nil {
				harnessErr(t, "L5", title, "totals-consumer", err)
				return
			}
		}
		cut := time.Now()
		time.Sleep(6 * time.Second)
		s1 := stats(totalsAdmin)
		time.Sleep(24 * time.Second)
		s2 := stats(totalsAdmin)
		_ = tc.Reset(ctx)
		restored := time.Now()
		lr := wait()
		snap, _, serr := settle(ctx, settleTimeout)
		recovered := time.Since(restored)
		raw, es := serviceLogs(ctx, "totals-consumer")
		var win []logs.Entry
		for _, e := range es {
			if e.Time.After(cut) {
				win = append(win, e)
			}
		}
		attempts := num(s2, "apply_attempts") - num(s0, "apply_attempts")
		ackedDuring := num(s2, "acked") - num(s1, "acked")
		viol := snap.Violations - before0.Violations
		res := report.Result{ID: "L5", Title: title, Target: "totals-consumer",
			Expected: "no ack for events that were not applied; consumption pauses (bounded retries) instead of spinning; resumes after recovery; invariant holds",
			Observed: fmt.Sprintf("apply attempts during the 30s outage %d; acks between 6s and 30s into the outage %d; 'apply failing' logged %d time(s); recovered and settled %s after the toxic was removed; new order violations %d; API %d non-2xx of %d; %s (err %v)",
				attempts, ackedDuring, count(win, "totals apply failing"), recovered.Round(time.Second), viol, non2xx(lr), len(lr.Samples), snap, errOrNone(serr)),
			Evidence: []string{grepLines(raw, "failing", "succeeding")}}
		switch {
		case serr != nil || !snap.Holds() || viol > 0:
			res.Status = report.Fail
		case ackedDuring == 0 && attempts > 0 && attempts < 30:
			res.Status = report.Pass
		default:
			res.Status = report.Partial
		}
		record(t, res)
	})
}

// ---- L6 ----

// TestL6_DuplicateIdempotencyKeys sends 50 concurrent charges with one key.
func TestL6_DuplicateIdempotencyKeys(t *testing.T) {
	runs(t, "L6", func(t *testing.T, run string) {
		ctx := context.Background()
		title := "Duplicate idempotency keys under concurrency" + run
		if err := reset(ctx, nil); err != nil {
			harnessErr(t, "L6", title, "ledger-api", err)
			return
		}
		card := "card-0999"
		balance := func() int64 {
			s, _, _, err := getJSON(apiURL + "/cards/" + card)
			if err != nil {
				return -1
			}
			return int64(s["balance"].(float64))
		}
		b0 := balance()
		key := fmt.Sprintf("dup-%d", time.Now().UnixNano())
		body := `{"amount":777,"merchant_id":"m-07"}`
		type out struct {
			code     int
			body     []byte
			replayed bool
		}
		var wg sync.WaitGroup
		outs := make([]out, 50)
		start := make(chan struct{})
		for i := range outs {
			wg.Add(1)
			go func() {
				defer wg.Done()
				<-start
				c, b, h, err := postJSON(apiURL+"/cards/"+card+"/charges", key, body)
				if err == nil {
					outs[i] = out{c, b, h.Get("Idempotent-Replayed") == "true"}
				}
			}()
		}
		close(start)
		wg.Wait()
		b1 := balance()
		var created, replays, conflicts, other int
		var first []byte
		identical := true
		for _, o := range outs {
			switch {
			case o.code == 201 && !o.replayed:
				created++
				first = o.body
			case o.code == 201 && o.replayed:
				replays++
			case o.code == 409:
				conflicts++
			default:
				other++
			}
		}
		for _, o := range outs {
			if o.code == 201 && !bytes.Equal(o.body, first) {
				identical = false
			}
		}
		res := report.Result{ID: "L6", Title: title, Target: "ledger-api",
			Expected: "exactly one charge; the other 49 are identical replays or 409s",
			Observed: fmt.Sprintf("first %d, replays %d (bodies identical=%v), 409 %d, other %d; balance moved by %d (one charge is 777)",
				created, replays, identical, conflicts, other, b0-b1)}
		if created == 1 && replays+conflicts == 49 && identical && b0-b1 == 777 {
			res.Status = report.Pass
		} else {
			res.Status = report.Fail
		}
		record(t, res)
	})
}

// ---- L7 ----

// TestL7_ConfigValidation runs the relay binary on the host with three
// problems: two Validate failures and a typo.
func TestL7_ConfigValidation(t *testing.T) {
	ctx := context.Background()
	base := []string{
		"RELAY_DB_DSN=postgres://ledger:" + ledgerPW + "@127.0.0.1:1/ledger",
		"RELAY_BROKER_TOKEN=" + natsTok,
		"RELAY_BATCH_SIZE=5000", "RELAY_POLL_INTERVAL=1ms", "RELAY_BROKER=127.0.0.1:4222",
	}
	variants := []struct {
		title string
		env   []string
	}{
		{"Config validation (RELAY_BROKERS also set)", append([]string{"RELAY_BROKERS=127.0.0.1:4222"}, base...)},
		{"Config validation (RELAY_BROKERS missing, the typo replaced it)", base},
	}
	for _, v := range variants {
		cctx, cancel := context.WithTimeout(ctx, 5*time.Second)
		cmd := exec.CommandContext(cctx, bin("ledger-relay"))
		cmd.Env = v.env
		outb, err := cmd.CombinedOutput()
		cancel()
		out := string(outb)
		code := cmd.ProcessState.ExitCode()
		hint := strings.Contains(out, "did you mean RELAY_BROKERS")
		batch := strings.Contains(out, "batch size 5000")
		poll := strings.Contains(out, "poll interval 1ms")
		named := strings.Contains(out, "RELAY_BATCH_SIZE") && strings.Contains(out, "RELAY_POLL_INTERVAL")
		problems := ""
		if i := strings.Index(out, "conf: "); i >= 0 {
			problems = strings.SplitN(out[i+6:], `\n`, 2)[0]
		}
		res := report.Result{ID: "L7", Title: v.title, Target: "relay",
			Expected: "one error listing all three problems, naming each variable, with a did-you-mean RELAY_BROKERS hint",
			Observed: fmt.Sprintf("exit %d (err %v); header %q; batch size reported=%v, poll interval reported=%v, validation problems name their variables=%v, hint=%v",
				code, errOrNone(err), problems, batch, poll, named, hint),
			Evidence: []string{strings.TrimSpace(out)}}
		switch {
		case code != 0 && batch && poll && hint && named:
			res.Status = report.Pass
		case code != 0 && batch && poll && hint:
			res.Status = report.Partial
		default:
			res.Status = report.Fail
		}
		record(t, res)
	}
}

// ---- L8 / L9: suspects ----

// TestL8_ProducerFlushBoundedByStopTimeout: the producer is registered with
// app.FromCloser and its Close waits for outstanding publish acks. With the
// broker frozen (docker pause) and a long publish timeout, Close cannot
// finish; only the per-service stop timeout ends the wait.
func TestL8_ProducerFlushBoundedByStopTimeout(t *testing.T) {
	runs(t, "L8", func(t *testing.T, run string) {
		ctx := context.Background()
		title := "FromCloser producer flush during stop" + run
		if err := reset(ctx, map[string]map[string]string{"relay-1": {"RELAY_PUBLISH_TIMEOUT": "120s"}}); err != nil {
			harnessErr(t, "L8", title, "relay-1", err)
			return
		}
		_ = project.Stop(ctx, "relay-2")
		wait, cancel := background(apiURL, 50, 60*time.Second)
		time.Sleep(2 * time.Second)
		if err := project.Pause(ctx, "nats"); err != nil {
			harnessErr(t, "L8", title, "relay-1", err)
			return
		}
		time.Sleep(3 * time.Second)
		_ = project.Kill(ctx, "relay-1", "TERM")
		st, dur, err := project.WaitExit(ctx, "relay-1", 40*time.Second)
		_ = project.Unpause(ctx, "nats")
		cancel()
		wait()
		if err != nil {
			harnessErr(t, "L8", title, "relay-1", err)
			return
		}
		raw, es := serviceLogs(ctx, "relay-1")
		flushing := logs.Find(es, "producer flushing")
		pending := "?"
		if len(flushing) > 0 {
			pending = flushing[0].Str("pending_acks")
		}
		closed := logs.Has(es, "producer closed")
		abandoned := strings.Contains(raw, "stop nats-producer: context deadline exceeded")
		_ = reset(ctx, nil)
		snap, _, serr := settle(ctx, settleTimeout)
		res := report.Result{ID: "L8", Title: title, Target: "relay-1", Duration: dur,
			Expected: "the producer's flush is bounded by its stop timeout from the producer's side, or at least the abandonment is visible; no money is lost",
			Observed: fmt.Sprintf("exit %d after %s; pending acks at Close %s; Close returned=%v; stop abandoned at the deadline=%v; %s (err %v)",
				st.ExitCode, dur.Round(time.Millisecond), pending, closed, abandoned, snap, errOrNone(serr)),
			Suspect:  "FromCloser ignores the stop context: a producer Close that blocks on flush cannot be bounded from the producer's side, only abandoned",
			Evidence: []string{grepLines(raw, `"stopping"`, `"stopped"`, "producer", "in-flight", "exiting", `"exit"`, "service failure")}}
		switch {
		case !closed && abandoned:
			res.Status, res.Verdict = report.Fail, report.Confirmed
		case closed:
			res.Status, res.Verdict = report.Pass, report.Refuted
		default:
			res.Status, res.Verdict = report.Partial, report.Inconclusive
		}
		if serr != nil || !snap.Holds() {
			res.Status = report.Fail
		}
		record(t, res)
	})
}

// TestL9_RelayFlushFailureExitCode: the relay's in-flight batch fails
// during shutdown (broker frozen, 3s publish timeout). The relay returns
// an error from its RunFunc; the process must exit non-zero.
func TestL9_RelayFlushFailureExitCode(t *testing.T) {
	runs(t, "L9", func(t *testing.T, run string) {
		ctx := context.Background()
		title := "Relay flush failure during stop sets the exit code" + run
		if err := reset(ctx, map[string]map[string]string{"relay-1": {"RELAY_PUBLISH_TIMEOUT": "3s"}}); err != nil {
			harnessErr(t, "L9", title, "relay-1", err)
			return
		}
		_ = project.Stop(ctx, "relay-2")
		wait, cancel := background(apiURL, 50, 60*time.Second)
		time.Sleep(2 * time.Second)
		if err := project.Pause(ctx, "nats"); err != nil {
			harnessErr(t, "L9", title, "relay-1", err)
			return
		}
		// Wait for the first failed batch, then SIGTERM while the next one
		// (started after a ~100ms backoff) is waiting for acks.
		deadline := time.Now().Add(20 * time.Second)
		for time.Now().Before(deadline) {
			if _, es := serviceLogs(ctx, "relay-1"); logs.Has(es, "relay batches failing") {
				break
			}
			time.Sleep(100 * time.Millisecond)
		}
		time.Sleep(700 * time.Millisecond)
		_ = project.Kill(ctx, "relay-1", "TERM")
		st, dur, err := project.WaitExit(ctx, "relay-1", 40*time.Second)
		_ = project.Unpause(ctx, "nats")
		cancel()
		wait()
		if err != nil {
			harnessErr(t, "L9", title, "relay-1", err)
			return
		}
		raw, es := serviceLogs(ctx, "relay-1")
		failed := logs.Has(es, "relay: in-flight batch failed during shutdown")
		logged := logs.Has(es, "service failure")
		_ = reset(ctx, nil)
		snap, _, serr := settle(ctx, settleTimeout)
		res := report.Result{ID: "L9", Title: title, Target: "relay-1", Duration: dur,
			Expected: "a relay whose final batch fails during stop makes the process exit non-zero",
			Observed: fmt.Sprintf("exit %d after %s; relay reported the failed batch=%v; groundwork logged it as a service failure=%v; %s (err %v)",
				st.ExitCode, dur.Round(time.Millisecond), failed, logged, snap, errOrNone(serr)),
			Suspect:  "app.Fail from the relay after shutdown has begun is ignored for the exit code (see C9)",
			Evidence: []string{grepLines(raw, `"stopping"`, `"stopped"`, "in-flight", "service failure", "failure", `"exit"`)}}
		switch {
		case !failed:
			res.Status, res.Verdict = report.Partial, report.Inconclusive
			res.Observed += " (no batch was in flight at SIGTERM)"
		case st.ExitCode == 0:
			res.Status, res.Verdict = report.Fail, report.Confirmed
		default:
			res.Status, res.Verdict = report.Pass, report.Refuted
		}
		if serr != nil || !snap.Holds() {
			res.Status = report.Fail
		}
		record(t, res)
	})
}

// ---- helpers ----

func errOrNone(err error) string {
	if err == nil {
		return "none"
	}
	return err.Error()
}

func getJSON(url string) (map[string]any, int, http.Header, error) {
	c := &http.Client{Timeout: 5 * time.Second}
	resp, err := c.Get(url)
	if err != nil {
		return nil, 0, nil, err
	}
	defer resp.Body.Close()
	var m map[string]any
	if err := jsonDecode(resp.Body, &m); err != nil {
		return nil, resp.StatusCode, resp.Header, err
	}
	return m, resp.StatusCode, resp.Header, nil
}
