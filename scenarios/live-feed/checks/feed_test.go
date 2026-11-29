//go:build e2e

package checks

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strconv"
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

// ---- helpers ----

// freshStack recreates the services with env overrides (per service) and
// waits until the publisher and both gateways are ready.
func freshStack(t *testing.T, env map[string]map[string]string) {
	t.Helper()
	ctx := context.Background()
	_ = toxi.New(toxiURL).Reset(ctx)
	if err := project.SetEnv(env); err != nil {
		t.Fatal(err)
	}
	if err := project.Up(ctx, "publisher", "gateway-1", "gateway-2"); err != nil {
		t.Fatal(err)
	}
	// nginx keeps no state worth keeping; restart it so connection counts
	// and passive-failure state start clean.
	if _, err := project.Run(ctx, "restart", "lb"); err != nil {
		t.Fatal(err)
	}
	for _, u := range []string{pubAdmin, gw1Admin, gw2Admin} {
		if err := probe.WaitFor(ctx, u+"/readyz", 200, 60*time.Second); err != nil {
			t.Fatal(err)
		}
	}
}

type gwStats struct {
	Open       int64 `json:"open_streams"`
	Served     int64 `json:"served"`
	Rejected   int64 `json:"rejected_full"`
	Refused    int64 `json:"refused_drain"`
	DropQueue  int64 `json:"dropped_queue"`
	DropWrite  int64 `json:"dropped_write"`
	Backfilled int64 `json:"backfilled"`
	RSS        int64 `json:"rss_bytes"`
	HeapInuse  int64 `json:"heap_inuse"`
	StackInuse int64 `json:"stack_inuse"`
	Goroutines int64 `json:"goroutines"`
}

func stats(admin string) (gwStats, error) {
	var s gwStats
	resp, err := http.Get(admin + "/stats")
	if err != nil {
		return s, err
	}
	defer resp.Body.Close()
	return s, json.NewDecoder(resp.Body).Decode(&s)
}

func mb(b int64) string { return fmt.Sprintf("%.0f MB", float64(b)/(1<<20)) }

// scorer posts events to one match at a fixed rate and records every
// response, so checks can compare accepted sequence numbers with the stream.
type scorer struct {
	match  string
	cancel context.CancelFunc
	wg     sync.WaitGroup

	mu       sync.Mutex
	accepted []int64        // seqs answered with 2xx
	statuses map[int]int    // per status (0 = transport error)
	errs     map[string]int // transport error classes
	lastOK   time.Time
}

func startScorer(match string, rate int, detailBytes int) *scorer {
	ctx, cancel := context.WithCancel(context.Background())
	s := &scorer{match: match, cancel: cancel, statuses: map[int]int{}, errs: map[string]int{}}
	client := &http.Client{Timeout: 10 * time.Second, Transport: &http.Transport{MaxIdleConnsPerHost: 200}}
	body, _ := json.Marshal(map[string]any{"type": "comment", "minute": 10, "detail": strings.Repeat("x", detailBytes)})
	s.wg.Add(1)
	go func() {
		defer s.wg.Done()
		tick := time.NewTicker(time.Second / time.Duration(rate))
		defer tick.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-tick.C:
			}
			s.wg.Add(1)
			go func() {
				defer s.wg.Done()
				req, _ := http.NewRequest(http.MethodPost, publisherAPI+"/matches/"+match+"/events", bytes.NewReader(body))
				req.Header.Set("Authorization", "Bearer "+scorerToken)
				resp, err := client.Do(req)
				s.mu.Lock()
				defer s.mu.Unlock()
				if err != nil {
					s.statuses[0]++
					s.errs[load.Classify(err)]++
					return
				}
				defer resp.Body.Close()
				s.statuses[resp.StatusCode]++
				var out struct {
					Seq int64 `json:"seq"`
				}
				if resp.StatusCode/100 == 2 && json.NewDecoder(resp.Body).Decode(&out) == nil {
					s.accepted = append(s.accepted, out.Seq)
					s.lastOK = time.Now()
				}
			}()
		}
	}()
	return s
}

func (s *scorer) stop() {
	s.cancel()
	s.wg.Wait()
}

func (s *scorer) maxSeq() int64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	var m int64
	for _, q := range s.accepted {
		m = max(m, q)
	}
	return m
}

func (s *scorer) summary() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return fmt.Sprintf("%d posts accepted, statuses %v, transport errors %v", len(s.accepted), s.statuses, s.errs)
}

// streamIDs reads the sequence numbers in a match's Redis stream.
func streamIDs(ctx context.Context, match string) ([]int64, error) {
	out, err := project.Run(ctx, "exec", "-T", "redis", "redis-cli", "--no-auth-warning", "-a", redisPW,
		"XRANGE", "stream:match:"+match, "-", "+")
	if err != nil {
		return nil, err
	}
	var ids []int64
	for _, l := range strings.Split(out, "\n") {
		l = strings.TrimSpace(l)
		if ms, ok := strings.CutSuffix(l, "-0"); ok {
			if n, err := strconv.ParseInt(ms, 10, 64); err == nil {
				ids = append(ids, n)
			}
		}
	}
	return ids, nil
}

func dbSeq(ctx context.Context, match string) (int64, error) {
	out, err := project.Run(ctx, "exec", "-T", "postgres", "psql", "-U", "feed", "-d", "feed", "-tAc",
		"SELECT coalesce(max(seq),0) FROM match_seq WHERE match_id = '"+match+"'")
	if err != nil {
		return 0, err
	}
	return strconv.ParseInt(strings.TrimSpace(out), 10, 64)
}

func startFleet(t *testing.T, url, match string, n int, cfg load.SSEConfig) *load.SSEProcs {
	t.Helper()
	cfg.URL = url + "/matches/{match}/stream"
	cfg.Matches = []string{match}
	cfg.Clients = n
	f, err := load.StartSSEProcs(context.Background(), sseloadBin, cfg, 9500)
	if err != nil {
		t.Fatal(err)
	}
	return f
}

func repeat(t *testing.T, name string, fn func(t *testing.T, run int)) {
	n := envInt("GWT_REPEAT", 1)
	for i := 1; i <= n; i++ {
		t.Run(fmt.Sprintf("%s/run%d", name, i), func(t *testing.T) { fn(t, i) })
	}
}

func runLabel(target string, run int) string {
	if envInt("GWT_REPEAT", 1) == 1 {
		return target
	}
	return fmt.Sprintf("%s (run %d)", target, run)
}

func linesWith(es []logs.Entry, msg string) []string {
	var out []string
	for _, e := range logs.Find(es, msg) {
		out = append(out, e.Raw)
	}
	return out
}

func timeline(es []logs.Entry, msgs ...string) string {
	want := map[string]bool{}
	for _, m := range msgs {
		want[m] = true
	}
	var b strings.Builder
	for _, e := range es {
		if want[e.Msg] {
			b.WriteString(e.Raw + "\n")
		}
	}
	return b.String()
}

// ---- F1 + F2 ----

// TestF1 sends SIGTERM to the gateway replica holding every stream and
// checks that the clients move to the other replica without missing an
// event. F2 (how the closes were spread) is measured in the same run.
func TestF1(t *testing.T) {
	repeat(t, "F1", testF1)
}

func testF1(t *testing.T, run int) {
	ctx := context.Background()
	n := envInt("GWT_STREAMS", 19000)
	freshStack(t, nil)
	match := fmt.Sprintf("f1-%d", time.Now().Unix())
	target := runLabel("gateway-1", run)
	const id, title = "F1", "SIGTERM with open streams"

	fleet := startFleet(t, lbURL, match, n, load.SSEConfig{Ramp: 2000})
	connErr := fleet.WaitConnected(ctx, int64(n), 120*time.Second)
	before, _ := stats(gw1Admin)
	sc := startScorer(match, 2, 64)
	time.Sleep(5 * time.Second)
	held, _ := stats(gw1Admin)

	pr := probe.Start(gw1Admin+"/readyz", 100*time.Millisecond)
	sigAt := time.Now()
	if err := project.Kill(ctx, "gateway-1", "TERM"); err != nil {
		t.Fatal(err)
	}
	st, exitAfter, waitErr := project.WaitExit(ctx, "gateway-1", 45*time.Second)
	trans := pr.Stop()
	// Wait for every client to be back on gateway-2, then let a few more
	// events flow so each client can prove it is caught up.
	moved := fleet.WaitConnected(ctx, int64(n), 60*time.Second)
	time.Sleep(3 * time.Second)
	sc.stop()
	final := sc.maxSeq()
	time.Sleep(2 * time.Second)
	after2, _ := stats(gw2Admin)
	res, ferr := fleet.Stop()
	raw, _ := project.Logs(ctx, "gateway-1")
	es := logs.Parse(raw)

	notReady, sawNotReady := probe.FirstAfter(trans, sigAt, func(s int) bool { return s != 200 })
	behind := res.Behind(match, final)
	clean := st.ExitCode == 0 && waitErr == nil && exitAfter < 30*time.Second
	noLoss := res.Gaps == 0 && behind == 0 && res.Dups == 0
	allTold := res.ReconnectEvs >= int64(n)*99/100
	obs := fmt.Sprintf("%d streams on gateway-1 (connect: %s); exit %d after %s (wait err %s); readiness not-ready %s after SIGTERM; "+
		"reconnect events %d of %d; all clients back on gateway-2: %s (gateway-2 open %d); gaps %d (missing %d), dups %d, clients behind seq %d: %d",
		held.Open, errStr(connErr), st.ExitCode, exitAfter.Round(time.Millisecond), errStr(waitErr),
		durOr(sawNotReady, notReady.At.Sub(sigAt)), res.ReconnectEvs, n, errStr(moved), after2.Open,
		res.Gaps, res.Missing, res.Dups, final, behind)
	r := report.Result{ID: id, Title: title, Target: target, Duration: exitAfter,
		Expected: "readiness fails, new streams go to gateway-2; every client gets `event: reconnect` with a retry hint, reconnects with Last-Event-ID and misses nothing; exit 0 within the 30s grace period",
		Observed: obs,
		Evidence: []string{
			"Shutdown timeline (gateway-1):\n" + timeline(es, "shutdown requested", "draining: new streams are refused", "draining", "ending streams", "streams ended",
				"stop deadline reached with streams still open", "stopping", "stopped", "stop failed", "exit"),
			"Clients: " + res.Summary() + "\nScorer: " + sc.summary() + "\nfleet error: " + errStr(ferr),
			fmt.Sprintf("gateway-1 before SIGTERM: %d streams, RSS %s (heap %s, stacks %s, %d goroutines); at connect %s",
				held.Open, mb(held.RSS), mb(held.HeapInuse), mb(held.StackInuse), held.Goroutines, mb(before.RSS)),
			"Readiness transitions: " + formatTrans(trans, sigAt),
		},
		Suspect: "Nothing in app tells handlers that draining started other than polling State(); a Draining(ctx) <-chan struct{} would remove custom code",
		Verdict: report.Confirmed,
	}
	switch {
	case clean && noLoss && allTold && moved == nil && sawNotReady:
		r.Status = report.Pass
	case clean && noLoss:
		r.Status = report.Partial
	default:
		r.Status = report.Fail
	}
	rep.Add(r)
	t.Logf("F1: %s", obs)

	// Memory: the 500 MB budget, reported separately.
	mem := report.Result{ID: "F1", Title: "(memory) RSS with open streams", Target: target,
		Expected: "under 500 MB RSS with 20,000 streams (scaled: " + strconv.Itoa(n) + " streams here)",
		Observed: fmt.Sprintf("%d streams, RSS %s, heap in use %s, stacks %s, %d goroutines (%.1f KB per stream)",
			held.Open, mb(held.RSS), mb(held.HeapInuse), mb(held.StackInuse), held.Goroutines, float64(held.RSS)/float64(max(held.Open, 1))/1024),
		Status: report.Pass}
	if held.RSS > 500<<20 || held.Open < int64(n) {
		mem.Status = report.Fail
	}
	rep.Add(mem)

	// Latency budget from the same run: live events while all streams were
	// on gateway-1 and after the move.
	lat := report.Result{ID: "F1", Title: "(latency) publish to client p99", Target: target,
		Expected: "under 200 ms p99 from publish to client",
		Observed: fmt.Sprintf("p50 %s, p95 %s, p99 %s over %d live deliveries at 2 events/s to %d clients (load generator, nginx and gateway share 4 CPUs)",
			res.LatencyPercentile(50), res.LatencyPercentile(95), res.LatencyPercentile(99), res.Events-res.Replayed, n),
		Status: report.Pass}
	if res.LatencyPercentile(99) > 200*time.Millisecond {
		lat.Status = report.Fail
	}
	rep.Add(lat)

	// F2: spread of the closes.
	first, last, peak := res.CloseSpread()
	spread := last.Sub(first)
	f2 := report.Result{ID: "F2", Title: "Shutdown spread", Target: target, Duration: spread,
		Expected: "closes spread over the configured window (GATEWAY_CLOSE_WINDOW=10s, shrunk to fit the stop budget), not all in the same millisecond",
		Observed: fmt.Sprintf("%d server closes over %s; busiest 100ms slot %d closes (even spread would be %d); reconnect gap p50 %s p99 %s",
			res.ServerCloses, spread.Round(time.Millisecond), peak, int64(n)/max(int64(spread/(100*time.Millisecond)), 1),
			res.ReconnectGapPercentile(50), res.ReconnectGapPercentile(99)),
		Evidence: linesWith(es, "ending streams")}
	f2.Evidence = append(f2.Evidence, linesWith(es, "streams ended")...)
	switch {
	case res.ServerCloses == 0:
		f2.Status = report.Fail
	case spread >= 7*time.Second && peak <= int64(n)/20:
		f2.Status = report.Pass
	default:
		f2.Status = report.Partial
	}
	rep.Add(f2)

	// Budget suspect (C11 for this scenario).
	var drainStart, endStart, endDone time.Time
	for _, e := range es {
		switch e.Msg {
		case "shutdown requested":
			drainStart = e.Time
		case "ending streams":
			endStart = e.Time
		case "streams ended":
			endDone = e.Time
		}
	}
	b := report.Result{ID: "F1", Title: "(budget) stop budget with open streams", Target: target, Duration: exitAfter,
		Expected: "drain delay + close window + Shutdown fit the 30s grace period and the 15s per-service stop timeout",
		Observed: fmt.Sprintf("drain %s, ending streams %s (window capped at 3/4 of the 15s stop timeout), total %s of the 30s grace period",
			endStart.Sub(drainStart).Round(time.Millisecond), endDone.Sub(endStart).Round(time.Millisecond), exitAfter.Round(time.Millisecond)),
		Suspect: "With a drain delay and 20,000 streams, does the per-service stop timeout leave enough time?",
		Verdict: report.Refuted, Status: report.Observed}
	if endDone.IsZero() || exitAfter >= 30*time.Second {
		b.Verdict = report.Confirmed
	}
	rep.Add(b)
	// Put gateway-1 back for the next check.
	_ = project.Up(ctx)
}

func durOr(ok bool, d time.Duration) string {
	if !ok {
		return "never"
	}
	return d.Round(time.Millisecond).String()
}

func errStr(err error) string {
	if err == nil {
		return "ok"
	}
	return err.Error()
}

func formatTrans(trans []probe.Transition, t0 time.Time) string {
	var parts []string
	for _, tr := range trans {
		parts = append(parts, fmt.Sprintf("%+.2fs %d", tr.At.Sub(t0).Seconds(), tr.Status))
	}
	return strings.Join(parts, ", ")
}

// ---- F3 ----

// TestF3 resets the gateways' Redis link for 10s while events keep flowing.
func TestF3(t *testing.T) {
	repeat(t, "F3", func(t *testing.T, run int) {
		ctx := context.Background()
		const clients = 2000
		hb := map[string]string{"GATEWAY_HEARTBEAT": "2s"}
		freshStack(t, map[string]map[string]string{"gateway-1": hb, "gateway-2": hb})
		match := fmt.Sprintf("f3-%d", time.Now().Unix())
		fleet := startFleet(t, lbURL, match, clients, load.SSEConfig{})
		if err := fleet.WaitConnected(ctx, clients, 60*time.Second); err != nil {
			t.Fatal(err)
		}
		sc := startScorer(match, 5, 64)
		time.Sleep(5 * time.Second)
		tc := toxi.New(toxiURL)
		cut := time.Now()
		for _, dir := range []string{"downstream", "upstream"} {
			tx := toxi.ResetPeer(0)
			tx.Name, tx.Stream, tx.Toxicity = "reset-"+dir, dir, 1
			if err := tc.AddToxic(ctx, "redis-gateway", tx); err != nil {
				t.Fatal(err)
			}
		}
		time.Sleep(10 * time.Second)
		for _, dir := range []string{"downstream", "upstream"} {
			_ = tc.RemoveToxic(ctx, "redis-gateway", "reset-"+dir)
		}
		restored := time.Now()
		time.Sleep(10 * time.Second)
		sc.stop()
		final := sc.maxSeq()
		time.Sleep(3 * time.Second)
		res, ferr := fleet.Stop()
		raw, _ := project.Logs(ctx, "gateway-1")
		es := logs.Parse(raw)
		lost := logs.Find(es, "redis subscription lost")
		back := logs.Find(es, "redis subscription restored")
		var warnDuring int
		for _, e := range es {
			if (e.Level == "WARN" || e.Level == "ERROR") && !e.Time.Before(cut) && e.Time.Before(restored.Add(5*time.Second)) {
				warnDuring++
			}
		}
		behind := res.Behind(match, final)
		minHB := int64(clients) * 10 / 2 * 8 / 10
		r := report.Result{ID: "F3", Title: "Redis disconnect for 10s", Target: runLabel("gateway-1", run),
			Expected: "the gateway resubscribes and backfills from the stream, clients see no gap and keep getting heartbeats, logs show one disconnect and one reconnect",
			Observed: fmt.Sprintf("subscription lost logged %d times, restored %d times, %d warn/error lines during the outage; clients: gaps %d (missing %d), behind seq %d: %d, streams cut %d, server closes %d, heartbeats %d (expected at least %d)",
				len(lost), len(back), warnDuring, res.Gaps, res.Missing, final, behind, sumMap(res.StreamErrors), res.ServerCloses, res.Heartbeats, minHB),
			Evidence: []string{strings.Join(append(rawOf(lost), rawOf(back)...), "\n"),
				"Clients: " + res.Summary() + "\nScorer: " + sc.summary() + "\nfleet error: " + errStr(ferr)}}
		switch {
		case res.Gaps == 0 && behind == 0 && len(lost) == 1 && len(back) == 1 && sumMap(res.StreamErrors) == 0 && res.Heartbeats >= minHB:
			r.Status = report.Pass
		case res.Gaps == 0 && behind == 0:
			r.Status = report.Partial
		default:
			r.Status = report.Fail
		}
		rep.Add(r)
		t.Logf("F3: %s", r.Observed)
	})
}

func rawOf(es []logs.Entry) []string {
	var out []string
	for _, e := range es {
		out = append(out, e.Raw)
	}
	return out
}

func sumMap[K comparable](m map[K]int) int {
	n := 0
	for _, v := range m {
		n += v
	}
	return n
}

// ---- F4 ----

// TestF4 runs 1,000 clients that read 10 bytes/s next to 1,000 normal
// clients, directly against gateway-1.
func TestF4(t *testing.T) {
	repeat(t, "F4", func(t *testing.T, run int) {
		ctx := context.Background()
		freshStack(t, nil)
		match := fmt.Sprintf("f4-%d", time.Now().Unix())
		slow := startFleet(t, gw1URL, match, 1000, load.SSEConfig{RcvBuf: 4096, ReadRate: 10, NoReconnect: true})
		fast := startFleet(t, gw1URL, match, 1000, load.SSEConfig{})
		if err := fast.WaitConnected(ctx, 1000, 60*time.Second); err != nil {
			t.Fatal(err)
		}
		_ = slow.WaitConnected(ctx, 1000, 60*time.Second)
		before, _ := stats(gw1Admin)
		sc := startScorer(match, 20, 1024)
		var peakRSS int64
		deadline := time.Now().Add(45 * time.Second)
		for time.Now().Before(deadline) {
			time.Sleep(time.Second)
			if s, err := stats(gw1Admin); err == nil {
				peakRSS = max(peakRSS, s.RSS)
			}
		}
		sc.stop()
		final := sc.maxSeq()
		time.Sleep(2 * time.Second)
		after, _ := stats(gw1Admin)
		fres, ferr := fast.Stop()
		sres, serr := slow.Stop()
		raw, _ := project.Logs(ctx, "gateway-1")
		es := logs.Parse(raw)
		dropLines := len(logs.Find(es, "dropping slow client"))
		dropped := after.DropQueue + after.DropWrite
		behind := fres.Behind(match, final)
		r := report.Result{ID: "F4", Title: "Slow clients", Target: runLabel("gateway-1", run),
			Expected: "per-client buffers are bounded, slow clients are dropped with a log line, fast clients are not delayed, memory stays within budget",
			Observed: fmt.Sprintf("slow clients dropped %d of 1000 (queue full %d, write timeout %d), %d log lines; fast clients p99 %s, gaps %d, behind %d; RSS %s before, peak %s",
				dropped, after.DropQueue, after.DropWrite, dropLines, fres.LatencyPercentile(99), fres.Gaps, behind, mb(before.RSS), mb(peakRSS)),
			Evidence: []string{"Fast: " + fres.Summary() + " (err " + errStr(ferr) + ")", "Slow: " + sres.Summary() + " (err " + errStr(serr) + ")", "Scorer (20 events/s, 1 KB each): " + sc.summary()}}
		switch {
		case dropped >= 950 && dropLines >= 950 && fres.LatencyPercentile(99) < 500*time.Millisecond && behind == 0 && peakRSS < 500<<20:
			r.Status = report.Pass
		case dropped >= 950 && behind == 0:
			r.Status = report.Partial
		default:
			r.Status = report.Fail
		}
		rep.Add(r)
		t.Logf("F4: %s", r.Observed)
	})
}

// ---- F5 ----

// TestF5 sends SIGTERM to the publisher during a 100 events/s burst.
func TestF5(t *testing.T) {
	repeat(t, "F5", func(t *testing.T, run int) {
		ctx := context.Background()
		freshStack(t, nil)
		match := fmt.Sprintf("f5-%d", time.Now().Unix())
		sc := startScorer(match, 100, 64)
		time.Sleep(3 * time.Second)
		if err := project.Kill(ctx, "publisher", "TERM"); err != nil {
			t.Fatal(err)
		}
		st, took, _ := project.WaitExit(ctx, "publisher", 40*time.Second)
		time.Sleep(time.Second)
		sc.stop()
		ids, err := streamIDs(ctx, match)
		if err != nil {
			t.Fatal(err)
		}
		db, _ := dbSeq(ctx, match)
		sc.mu.Lock()
		acc := append([]int64(nil), sc.accepted...)
		sc.mu.Unlock()
		sort.Slice(acc, func(i, j int) bool { return acc[i] < acc[j] })
		inStream := map[int64]bool{}
		for _, id := range ids {
			inStream[id] = true
		}
		var lostOK []int64
		for _, a := range acc {
			if !inStream[a] {
				lostOK = append(lostOK, a)
			}
		}
		accSet := map[int64]bool{}
		for _, a := range acc {
			accSet[a] = true
		}
		var phantom []int64
		for _, id := range ids {
			if !accSet[id] {
				phantom = append(phantom, id)
			}
		}
		gaps := 0
		for i, id := range ids {
			if id != int64(i+1) {
				gaps++
			}
		}
		r := report.Result{ID: "F5", Title: "Publisher SIGTERM mid-burst", Target: runLabel("publisher", run), Duration: took,
			Expected: "every 2xx was published; every request that was not published got an error or was not accepted; sequence numbers have no gaps",
			Observed: fmt.Sprintf("exit %d after %s; %s; stream holds %d events (1..%d), database seq %d; accepted but missing from stream %d, in stream but not acknowledged %d, out-of-place ids %d",
				st.ExitCode, took.Round(time.Millisecond), sc.summary(), len(ids), lastOf(ids), db, len(lostOK), len(phantom), gaps)}
		if len(phantom) > 0 {
			r.Evidence = append(r.Evidence, fmt.Sprintf("published without a 2xx: %v", head(phantom, 20)))
		}
		raw, _ := project.Logs(ctx, "publisher")
		r.Evidence = append(r.Evidence, tail(raw, 15))
		switch {
		case len(lostOK) == 0 && gaps == 0 && len(phantom) == 0 && st.ExitCode == 0 && db == lastOf(ids):
			r.Status = report.Pass
		case len(lostOK) == 0 && gaps == 0:
			r.Status = report.Partial
		default:
			r.Status = report.Fail
		}
		rep.Add(r)
		t.Logf("F5: %s", r.Observed)
		_ = project.Up(ctx)
	})
}

func lastOf(s []int64) int64 {
	if len(s) == 0 {
		return 0
	}
	return s[len(s)-1]
}

func head(s []int64, n int) []int64 { return s[:min(n, len(s))] }

func tail(raw string, n int) string {
	lines := strings.Split(strings.TrimRight(raw, "\n"), "\n")
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	return strings.Join(lines, "\n")
}

// ---- F6 ----

// TestF6 exceeds GATEWAY_MAX_CONNS on gateway-1.
func TestF6(t *testing.T) {
	repeat(t, "F6", func(t *testing.T, run int) {
		ctx := context.Background()
		const limit = 500
		freshStack(t, map[string]map[string]string{"gateway-1": {"GATEWAY_MAX_CONNS": strconv.Itoa(limit)}})
		match := fmt.Sprintf("f6-%d", time.Now().Unix())
		fleet := startFleet(t, gw1URL, match, limit, load.SSEConfig{})
		connErr := fleet.WaitConnected(ctx, limit, 60*time.Second)
		ready, _ := http.Get(gw1Admin + "/readyz")
		var readyBody []byte
		readyStatus := 0
		if ready != nil {
			readyStatus = ready.StatusCode
			readyBody, _ = io.ReadAll(ready.Body)
			ready.Body.Close()
		}
		over := startFleet(t, gw1URL, match, 100, load.SSEConfig{NoReconnect: true})
		time.Sleep(3 * time.Second)
		resp, err := http.Get(gw1URL + "/matches/" + match + "/stream")
		status, retryAfter := 0, ""
		if err == nil {
			status, retryAfter = resp.StatusCode, resp.Header.Get("Retry-After")
			resp.Body.Close()
		}
		ores, _ := over.Stop()
		st, _ := project.Inspect(ctx, "gateway-1")
		s, _ := stats(gw1Admin)
		res, _ := fleet.Stop()
		r := report.Result{ID: "F6", Title: "Connection limit", Target: runLabel("gateway-1", run),
			Expected: "503 with Retry-After above GATEWAY_MAX_CONNS, no crash; readiness may report saturated",
			Observed: fmt.Sprintf("%d streams open (%s); extra clients got %v; probe request %d Retry-After %q; readiness %d %q; running=%v; open streams %d",
				s.Open, errStr(connErr), ores.Statuses, status, retryAfter, readyStatus, strings.TrimSpace(string(readyBody)), st.Running, s.Open),
			Evidence: []string{"Held: " + res.Summary(), "Over the limit: " + ores.Summary()}}
		if st.Running && status == 503 && retryAfter != "" && ores.Statuses[503] >= 100 {
			r.Status = report.Pass
		} else {
			r.Status = report.Fail
		}
		rep.Add(r)
		t.Logf("F6: %s", r.Observed)
	})
}
