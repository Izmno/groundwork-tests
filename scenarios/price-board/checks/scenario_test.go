//go:build e2e

package checks

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Izmno/groundwork-tests/harness/load"
	"github.com/Izmno/groundwork-tests/harness/logs"
	"github.com/Izmno/groundwork-tests/harness/probe"
	"github.com/Izmno/groundwork-tests/harness/report"
)

// TestB0_ReadLatency checks the latency requirement on its own: 2,000 rps
// spread over three replicas, p99 under 20 ms, from Redis only.
func TestB0_ReadLatency(t *testing.T) {
	stack(t, nil, true)
	warm(t)
	before := getPartnerStats().Requests
	res := load.Run(context.Background(), load.Config{
		Rate: 2000, Duration: 20 * time.Second, Timeout: 5 * time.Second,
		Request: readTraffic(roundRobin(replicas)),
	})
	after := getPartnerStats().Requests
	p99 := res.Percentile(99)
	r := report.Result{ID: "B0", Title: "Read latency at 2,000 rps", Target: "price-board x3",
		Expected: "p99 < 20ms, no failed requests, reads never reach the partner API",
		Observed: fmt.Sprintf("%s; failed %d; partner requests during the run %d (refresh only)", res.Summary(), failures(res), after-before),
		Status:   pass(p99 < 20*time.Millisecond && failures(res) == 0 && res.Dropped == 0)}
	record(t, r)
}

// TestB1_SigtermDuringRefresh sends SIGTERM to the lock holder ten pages
// into a refresh (1s per page) while it serves traffic, with a 5s drain.
func TestB1_SigtermDuringRefresh(t *testing.T) {
	ctx := context.Background()
	stack(t, map[string]string{"PRICE_DRAIN_DELAY": "5s", "PRICE_REFRESH_INTERVAL": "30m"}, true)
	setPartner(t, map[string]any{"latency_min": "1s", "latency_max": "1s"})
	if post(replicas[0].AdminURL+"/admin/jobs/refresh") != 202 {
		t.Fatal("cannot trigger refresh")
	}
	// Find the holder and wait for page 11 (ten pages written).
	var holder replica
	deadline := time.Now().Add(60 * time.Second)
	for holder.Service == "" && time.Now().Before(deadline) {
		for _, r := range replicas {
			if j, err := getJobs(r); err == nil && j.RefreshRunning && j.RefreshPage >= 11 {
				holder = r
			}
		}
		time.Sleep(100 * time.Millisecond)
	}
	if holder.Service == "" {
		t.Fatal("no replica reached page 11")
	}
	var others []replica
	for _, r := range replicas {
		if r != holder {
			others = append(others, r)
		}
	}
	pr := probe.Start(holder.AdminURL+"/readyz", 250*time.Millisecond)
	lctx, stopLoad := context.WithCancel(ctx)
	var lres *load.Result
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		lres = load.Run(lctx, load.Config{Rate: 100, Timeout: 5 * time.Second, Request: readTraffic(func() string { return holder.APIURL })})
	}()
	time.Sleep(time.Second)
	sigAt := time.Now()
	if err := project.Kill(ctx, holder.Service, "TERM"); err != nil {
		t.Fatal(err)
	}
	// Watch the lock key; as soon as it is free, ask another replica to refresh.
	var releasedAt, takenAt time.Time
	var takenBy string
	for time.Since(sigAt) < 40*time.Second && takenAt.IsZero() {
		v := redisCLI("GET", "price:refresh:lock")
		if releasedAt.IsZero() && !strings.HasPrefix(v, holder.Service+"/") {
			releasedAt = time.Now()
			post(others[0].AdminURL + "/admin/jobs/refresh")
		}
		if !releasedAt.IsZero() && strings.HasPrefix(v, "price-board-") && !strings.HasPrefix(v, holder.Service+"/") {
			takenAt, takenBy = time.Now(), v
		}
		time.Sleep(100 * time.Millisecond)
	}
	st, _, _ := project.WaitExit(ctx, holder.Service, 40*time.Second)
	exitAt := time.Now()
	stopLoad()
	wg.Wait()
	trans := pr.Stop()
	raw, es := serviceLogs(holder.Service)
	es = since(es, sigAt.Add(-time.Minute))
	canceled := logs.Find(es, "refresh canceled by shutdown")
	rel := logs.Find(es, "refresh lock released")
	// Requests sent during the drain window (SIGTERM + 5s) must all succeed.
	drainEnd := sigAt.Add(5 * time.Second)
	var inDrain, drainFail int
	for _, s := range lres.Samples {
		if s.Start.After(sigAt) && s.Start.Before(drainEnd.Add(-200*time.Millisecond)) {
			inDrain++
			if s.Status != 200 {
				drainFail++
			}
		}
	}
	notReady, _ := probe.FirstAfter(trans, sigAt, func(c int) bool { return c != 200 })
	// Page 1 (written before the cancel) must still be served.
	resp, err := http.Get(others[0].APIURL + "/stations/1/prices")
	page1 := 0
	if err == nil {
		page1 = resp.StatusCode
		resp.Body.Close()
	}
	cancelAfter, releaseAfter := "-", "-"
	if len(canceled) > 0 {
		cancelAfter = canceled[0].Time.Sub(sigAt).Round(time.Millisecond).String()
	}
	if !releasedAt.IsZero() {
		releaseAfter = releasedAt.Sub(sigAt).Round(time.Millisecond).String()
	}
	takeover := "never"
	if !takenAt.IsZero() {
		takeover = fmt.Sprintf("%s after SIGTERM by %s", takenAt.Sub(sigAt).Round(time.Millisecond), strings.SplitN(takenBy, "/", 2)[0])
	}
	released := len(rel) > 0 && rel[0].Str("released") == "true"
	ok := len(canceled) > 0 && released && !releasedAt.IsZero() && releasedAt.Sub(sigAt) < 3*time.Second &&
		!takenAt.IsZero() && drainFail == 0 && inDrain > 0 && page1 == 200 && st.ExitCode == 0
	record(t, report.Result{ID: "B1", Title: "SIGTERM during a refresh", Target: holder.Service, Duration: exitAt.Sub(sigAt),
		Expected: "refresh stops at the next page boundary, lock released (not expired) so another replica takes over promptly, written pages stay valid, HTTP serves through the drain",
		Observed: fmt.Sprintf("cancel logged %s after SIGTERM; lock free %s after SIGTERM (released=%v); takeover %s; readyz 503 %s after SIGTERM; requests during drain %d, failed %d; page-1 station after cancel: %d; exit %d after %s",
			cancelAfter, releaseAfter, released, takeover, notReady.At.Sub(sigAt).Round(time.Millisecond), inDrain, drainFail, page1, st.ExitCode, exitAt.Sub(sigAt).Round(time.Second)),
		Evidence: []string{grep(raw, "shutdown requested", "draining", "refresh canceled", "refresh lock released", "refresh started", "stopping\",\"replica\":\""+holder.Service+"\",\"service\":\"refresh", "\"exit\"")},
		Status:   pass(ok)})
}

// TestB2_NoOverlap makes one refresh take ~60s with a 20s interval (the
// spec's 3 minutes vs 2 minutes, scaled down 3x).
func TestB2_NoOverlap(t *testing.T) {
	stack(t, map[string]string{"PRICE_REFRESH_INTERVAL": "20s"}, true)
	setPartner(t, map[string]any{"latency_min": "2s", "latency_max": "2s"})
	start := time.Now()
	// Wait for a slow run to start, then ~70s.
	time.Sleep(75 * time.Second)
	type span struct {
		svc        string
		start, end time.Time
	}
	var spans []span
	var skipped []string
	var evidence []string
	for _, r := range replicas {
		raw, es := serviceLogs(r.Service)
		es = since(es, start)
		var open *span
		for _, e := range es {
			switch e.Msg {
			case "refresh started":
				if open != nil {
					// a second start before the first finished = overlap in-process
					spans = append(spans, *open)
				}
				open = &span{svc: r.Service, start: e.Time}
			case "refresh completed", "refresh failed", "refresh canceled by shutdown":
				if open != nil {
					open.end = e.Time
					spans = append(spans, *open)
					open = nil
				}
			case "refresh skipped: previous run still in progress":
				skipped = append(skipped, r.Service)
			}
		}
		if open != nil {
			spans = append(spans, *open)
		}
		evidence = append(evidence, head(grep(since2(raw, start), "refresh started", "refresh completed", "refresh skipped", "refresh lock held"), 8))
	}
	overlaps := 0
	for i := range spans {
		for j := range spans {
			if i < j && overlap(spans[i].start, spans[i].end, spans[j].start, spans[j].end) {
				overlaps++
			}
		}
	}
	record(t, report.Result{ID: "B2", Title: "Ticker jobs never overlap", Target: "price-board x3", Duration: time.Since(start),
		Expected: "a tick during a running refresh is skipped and logged; no two refreshes run at once in a process (or across replicas, via the lock)",
		Observed: fmt.Sprintf("%d refresh runs observed, %d overlapping pairs; skipped ticks logged by %v", len(spans), overlaps, skipped),
		Evidence: evidence,
		Status:   pass(overlaps == 0 && len(skipped) >= 2)})
	// Let the slow run end quickly so the next test starts clean.
	setPartner(t, map[string]any{"latency_min": "50ms", "latency_max": "200ms"})
}

func since2(raw string, t time.Time) string {
	var out []string
	for _, e := range logs.Parse(raw) {
		if !e.Time.Before(t) {
			out = append(out, e.Raw)
		}
	}
	return strings.Join(out, "\n")
}

func overlap(a0, a1, b0, b1 time.Time) bool {
	if a1.IsZero() {
		a1 = time.Now()
	}
	if b1.IsZero() {
		b1 = time.Now()
	}
	return a0.Before(b1) && b0.Before(a1)
}

// TestB3_RedisOutage stops Redis for 2 minutes under 1,000 rps.
func TestB3_RedisOutage(t *testing.T) {
	ctx := context.Background()
	stack(t, nil, true)
	warm(t)
	lruBefore := sumMetric("price_requests_total{source=\"lru\"}")
	noneBefore := sumMetric("price_requests_total{source=\"none\"}")
	var probes []*probe.Probe
	for _, r := range replicas {
		probes = append(probes, probe.Start(r.AdminURL+"/readyz", 250*time.Millisecond))
	}
	lctx, stopLoad := context.WithCancel(ctx)
	var lres *load.Result
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		lres = load.Run(lctx, load.Config{Rate: 1000, Timeout: 5 * time.Second, Request: readTraffic(roundRobin(replicas))})
	}()
	time.Sleep(10 * time.Second)
	downAt := time.Now()
	if err := project.Stop(ctx, "redis"); err != nil {
		t.Fatal(err)
	}
	time.Sleep(10 * time.Second)
	staleHdr := staleSample(replicas[1])
	time.Sleep(110 * time.Second)
	upAt := time.Now()
	if _, err := project.Run(ctx, "start", "redis"); err != nil {
		t.Fatal(err)
	}
	time.Sleep(20 * time.Second)
	stopLoad()
	wg.Wait()
	freshHdr := staleSample(replicas[1])
	var notReady []string
	for i, p := range probes {
		for _, tr := range p.Stop() {
			if tr.Status != 200 {
				notReady = append(notReady, fmt.Sprintf("%s %d at %s", replicas[i].Service, tr.Status, tr.At.Format(time.TimeOnly)))
			}
		}
	}
	// Split the load into before / during / after the outage.
	var during, after load.Result
	var firstRedisAfter time.Duration = -1
	for _, s := range lres.Samples {
		switch {
		case s.Start.After(downAt) && s.Start.Before(upAt):
			during.Samples = append(during.Samples, s)
		case s.Start.After(upAt):
			after.Samples = append(after.Samples, s)
		}
	}
	lru := sumMetric("price_requests_total{source=\"lru\"}") - lruBefore
	none := sumMetric("price_requests_total{source=\"none\"}") - noneBefore
	var errLines, suppressed int
	var evidence []string
	for _, r := range replicas {
		raw, es := serviceLogs(r.Service)
		es = since(es, downAt)
		lines := logs.Find(es, "redis read failed; serving from the fallback cache")
		errLines += len(lines)
		for _, l := range lines {
			var n int
			fmt.Sscan(l.Str("suppressed"), &n)
			suppressed += n
		}
		if r == replicas[0] {
			evidence = append(evidence, head(grep(since2(raw, downAt), "ERROR", "WARN"), 12))
		}
	}
	_ = firstRedisAfter
	outage := upAt.Sub(downAt)
	maxLines := 3 * (int(outage/(5*time.Second)) + 2) * 2 // per replica: request path + freshness tracker
	ok := failures(&during) == 0 && during.Percentile(99) < 70*time.Millisecond && len(notReady) == 0 &&
		errLines <= maxLines && staleHdr == "true" && freshHdr == "" && failures(&after) == 0
	record(t, report.Result{ID: "B3", Title: "Redis outage", Target: "price-board x3", Duration: outage,
		Expected: "reads served from the LRU with X-Stale: true, no latency spike beyond one timeout (50ms), rate-limited error logs, /readyz stays 200, reconnect without restart",
		Observed: fmt.Sprintf("during outage (%s): %s, failed %d, served from LRU %0.f, 503 %0.f; X-Stale during=%q after=%q; request-path error log lines %d (suppressed %d); not-ready transitions %v; after Redis returned: %s, failed %d",
			outage.Round(time.Second), during.Summary(), failures(&during), lru, none, staleHdr, freshHdr, errLines, suppressed, notReady, after.Summary(), failures(&after)),
		Evidence: evidence,
		Status:   pass(ok)})
}

func sumMetric(name string) float64 {
	var sum float64
	for _, r := range replicas {
		if v := metric(r, name); v > 0 {
			sum += v
		}
	}
	return sum
}

func staleSample(r replica) string {
	resp, err := http.Get(r.APIURL + "/stations/42/prices")
	if err != nil {
		return "error: " + err.Error()
	}
	resp.Body.Close()
	return resp.Header.Get("X-Stale")
}

// TestB4_UpstreamFlaky: 30% of pages fail, 10% take 10s (page timeout 9s).
func TestB4_UpstreamFlaky(t *testing.T) {
	stack(t, map[string]string{"PRICE_REFRESH_INTERVAL": "30m"}, true)
	setPartner(t, map[string]any{"error_rate": 0.3, "slow_rate": 0.1, "slow_latency": "10s"})
	resetPartnerStats()
	r := replicas[0]
	ageBefore := dataAge(r)
	start := time.Now()
	if post(r.AdminURL+"/admin/jobs/refresh") != 202 {
		t.Fatal("cannot trigger refresh")
	}
	var end logs.Entry
	for time.Since(start) < 6*time.Minute && end.Msg == "" {
		time.Sleep(time.Second)
		_, es := serviceLogs(r.Service)
		for _, e := range since(es, start) {
			if e.Msg == "refresh completed" || e.Msg == "refresh failed" {
				end = e
			}
		}
	}
	time.Sleep(3 * time.Second)
	ageAfter := dataAge(r)
	stats := getPartnerStats()
	raw, es := serviceLogs(r.Service)
	es = since(es, start)
	retries := len(logs.Find(es, "partner page attempt failed"))
	timeouts := strings.Count(since2(raw, start), "deadline exceeded")
	outcome := end.Msg
	if outcome == "" {
		outcome = "no end log within 6m"
	}
	// The age counts from the start of the last complete refresh, so after
	// a completed run it is at most the run's duration plus the poll interval.
	ageOK := (end.Msg == "refresh completed" && ageAfter <= time.Since(start).Seconds()+5) || (end.Msg == "refresh failed" && ageAfter > ageBefore)
	record(t, report.Result{ID: "B4", Title: "Upstream flaky", Target: r.Service, Duration: time.Since(start),
		Expected: "per-page retry with backoff and a per-page timeout; the refresh completes or fails as a whole with one clear log; price_data_age_seconds grows on failure",
		Observed: fmt.Sprintf("%s after %s; page retries logged %d (of which timeouts %d); partner saw %d requests, %d 500s, %d slow; data age %.0fs before, %.0fs after",
			outcome, time.Since(start).Round(time.Second), retries, timeouts, stats.Requests, stats.Errors, stats.Slow, ageBefore, ageAfter),
		Evidence: []string{head(grep(since2(raw, start), "partner page attempt failed", "refresh failed", "refresh completed", "refresh started"), 14)},
		Status:   pass(end.Msg != "" && retries > 0 && ageOK)})
	setPartner(t, map[string]any{"error_rate": 0, "slow_rate": 0})
}

// TestB5_SecretRotation replaces the key file while running; the partner
// accepts only the new key from that moment on.
func TestB5_SecretRotation(t *testing.T) {
	stack(t, map[string]string{"PRICE_REFRESH_INTERVAL": "30m"}, true)
	defer restoreSecrets()
	r := replicas[0]
	resetPartnerStats()
	start := time.Now()
	writeSecret(t, "partner_accepted_keys", keyV2)
	writeSecret(t, "partner_key", keyV2)
	post(r.AdminURL + "/admin/jobs/refresh")
	var end logs.Entry
	for time.Since(start) < 90*time.Second && end.Msg == "" {
		time.Sleep(500 * time.Millisecond)
		_, es := serviceLogs(r.Service)
		for _, e := range since(es, start) {
			if e.Msg == "refresh completed" || e.Msg == "refresh failed" {
				end = e
			}
		}
	}
	stats := getPartnerStats()
	raw, _ := serviceLogs(r.Service)
	var all strings.Builder
	for _, rr := range replicas {
		l, _ := serviceLogs(rr.Service)
		all.WriteString(l)
	}
	leaks := logs.Leaks(all.String(), []string{keyV1, keyV2, pgPassword})
	ok := end.Msg == "refresh completed" && len(leaks) == 0
	record(t, report.Result{ID: "B5", Title: "Secret rotation", Target: r.Service, Duration: time.Since(start),
		Expected: "the next refresh uses the new key with no restart; no key in any log",
		Observed: fmt.Sprintf("%s; partner saw %d requests, %d unauthorized; leaked secrets %d. Rotation works only through the service's own file re-reader (secret.go), see the suspect",
			orNone(end.Msg), stats.Requests, stats.Unauthorized, len(leaks)),
		Evidence: []string{head(grep(since2(raw, start), "partner key rotated", "rejected the key", "refresh completed", "refresh failed"), 8)},
		Suspect:  "conf reads _FILE once at load and has no reload or watch, so the agent must write its own file watcher or re-read on every call",
		Verdict:  report.Confirmed,
		Status:   pass(ok)})
}

func orNone(s string) string {
	if s == "" {
		return "no refresh end log within 90s"
	}
	return s
}
