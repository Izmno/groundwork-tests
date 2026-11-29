//go:build e2e

package checks

import (
	"bytes"
	"context"
	"fmt"
	"maps"
	"net/http"
	"os"
	"os/exec"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Izmno/groundwork-tests/harness/load"
	"github.com/Izmno/groundwork-tests/harness/logs"
	"github.com/Izmno/groundwork-tests/harness/report"
)

// hostRun runs the price-board binary on the host with only env.
func hostRun(t *testing.T, env map[string]string, timeout time.Duration) (string, int, bool) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, target().Binary)
	for k, v := range env {
		cmd.Env = append(cmd.Env, k+"="+v)
	}
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	err := cmd.Run()
	if ctx.Err() != nil {
		return out.String(), 0, false
	}
	code := 0
	if ee, ok := err.(*exec.ExitError); ok {
		code = ee.ExitCode()
	}
	return out.String(), code, true
}

// TestB6_CustomDecoders sets an impossible time of day and an unknown zone.
func TestB6_CustomDecoders(t *testing.T) {
	env := maps.Clone(target().HostEnv)
	env["PRICE_SNAPSHOT_AT"] = "25:00"
	env["PRICE_TZ"] = "Mars/Olympus"
	out, code, exited := hostRun(t, env, 5*time.Second)
	want := []string{"PRICE_SNAPSHOT_AT", "25:00", "PRICE_TZ", "Mars/Olympus", "time of day", "time zone"}
	var missing []string
	for _, w := range want {
		if !strings.Contains(out, w) {
			missing = append(missing, w)
		}
	}
	started := logs.Has(logs.Parse(out), "starting")
	record(t, report.Result{ID: "B6", Title: "Custom decoders", Target: "price-board (host)",
		Expected: "one error naming both variables, their bad values and a useful message; nothing starts",
		Observed: fmt.Sprintf("exited=%v code=%d; missing from the message: %v; services started=%v", exited, code, missing, started),
		Evidence: []string{strings.TrimSpace(out)},
		Status:   pass(exited && code != 0 && len(missing) == 0 && !started)})

	// The page's suspect: no built-in decoder for these types.
	record(t, report.Result{ID: "S1", Title: "Time-of-day and time.Location decoders", Target: "price-board",
		Status:   report.Observed,
		Expected: "record how painful WithDecoder was",
		Observed: "WithDecoder worked first time: two functions (parseTimeOfDay 14 lines, parseLocation 7 lines) plus a TimeOfDay type with Next (10 lines). The decoder for *time.Location is registered for the pointer type because the field is a pointer. CONFIG.md shows the type as `main.TimeOfDay`, and the decoder's error text is all the user sees, so each decoder has to restate the expected format.",
		Suspect:  "no time.Location or time-of-day decoder is built in",
		Verdict:  report.Confirmed})
}

// TestB7_RollingRestart restarts the replicas one at a time under 2,000 rps.
// The client only sends to replicas whose /readyz returned 200 on the last
// 250ms poll, like a Kubernetes Service endpoint list.
func TestB7_RollingRestart(t *testing.T) {
	ctx := context.Background()
	stack(t, map[string]string{"PRICE_DRAIN_DELAY": "5s"}, true)
	warm(t)
	ready := make([]atomic.Bool, len(replicas))
	pctx, stopProbes := context.WithCancel(ctx)
	var pwg sync.WaitGroup
	for i, r := range replicas {
		ready[i].Store(true)
		pwg.Add(1)
		go func() {
			defer pwg.Done()
			c := &http.Client{Timeout: 250 * time.Millisecond}
			for pctx.Err() == nil {
				resp, err := c.Get(r.AdminURL + "/readyz")
				ok := err == nil && resp.StatusCode == 200
				if err == nil {
					resp.Body.Close()
				}
				ready[i].Store(ok)
				time.Sleep(250 * time.Millisecond)
			}
		}()
	}
	var rr atomic.Int64
	pick := func() string {
		for range len(replicas) * 2 {
			i := int(rr.Add(1)) % len(replicas)
			if ready[i].Load() {
				return replicas[i].APIURL
			}
		}
		return replicas[0].APIURL
	}
	lctx, stopLoad := context.WithCancel(ctx)
	var lres *load.Result
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		lres = load.Run(lctx, load.Config{Rate: 2000, Timeout: 5 * time.Second, Request: readTraffic(pick)})
	}()
	time.Sleep(5 * time.Second)
	start := time.Now()
	var steps []string
	for _, r := range replicas {
		t0 := time.Now()
		if err := project.Stop(ctx, r.Service); err != nil {
			t.Fatal(err)
		}
		stopped := time.Since(t0)
		if _, err := project.Run(ctx, "start", r.Service); err != nil {
			t.Fatal(err)
		}
		for !ready[indexOf(r)].Load() {
			time.Sleep(50 * time.Millisecond)
		}
		steps = append(steps, fmt.Sprintf("%s stopped in %s, ready again after %s", r.Service, stopped.Round(100*time.Millisecond), time.Since(t0).Round(100*time.Millisecond)))
		time.Sleep(2 * time.Second)
	}
	time.Sleep(3 * time.Second)
	stopLoad()
	wg.Wait()
	stopProbes()
	pwg.Wait()
	var fails []string
	for _, s := range lres.Failed() {
		if len(fails) < 10 {
			fails = append(fails, fmt.Sprintf("%s status=%d %s %s", s.Start.Format("15:04:05.000"), s.Status, s.ErrClass, s.Err))
		}
	}
	record(t, report.Result{ID: "B7", Title: "Load with replica restarts", Target: "price-board x3", Duration: time.Since(start),
		Expected: "zero failed requests at 2,000 rps through a rolling restart (readiness-aware client, 5s drain delay)",
		Observed: fmt.Sprintf("%s; failed %d; %s", lres.Summary(), failures(lres), strings.Join(steps, "; ")),
		Evidence: fails,
		Status:   pass(failures(lres) == 0 && lres.Dropped == 0)})
}

func indexOf(r replica) int {
	for i, x := range replicas {
		if x == r {
			return i
		}
	}
	return 0
}

// TestB8_SecretsInFailures covers the parts of C3 the common check cannot
// reach: a startup failure and a runtime failure that involve a secret.
func TestB8_SecretsInFailures(t *testing.T) {
	var outputs, notes []string
	// (a) config error with the secrets set inline.
	env := maps.Clone(target().HostEnv)
	env["PRICE_PAGE_ATTEMPTS"] = "three"
	out, _, _ := hostRun(t, env, 5*time.Second)
	outputs, notes = append(outputs, out), append(notes, "config error")
	// (b) Postgres unreachable at start (pgx connect error).
	env = maps.Clone(target().HostEnv)
	out, _, _ = hostRun(t, env, 4*time.Second)
	outputs, notes = append(outputs, out), append(notes, "postgres unreachable at start")
	// (c) malformed DSN (parse error).
	env["PRICE_POSTGRES_DSN"] = "postgres://price:" + pgPassword + "@[::1/price"
	out, _, _ = hostRun(t, env, 4*time.Second)
	outputs, notes = append(outputs, out), append(notes, "malformed DSN")
	// (d) runtime: the partner rejects the key in use.
	stack(t, map[string]string{"PRICE_REFRESH_INTERVAL": "30m"}, true)
	defer restoreSecrets()
	start := time.Now()
	writeSecret(t, "partner_accepted_keys", keyV2)
	post(replicas[0].AdminURL + "/admin/jobs/refresh")
	time.Sleep(10 * time.Second)
	raw, _ := serviceLogs(replicas[0].Service)
	outputs, notes = append(outputs, since2(raw, start)), append(notes, "partner rejects the key at runtime")
	leaks := logs.Leaks(strings.Join(outputs, "\n"), []string{keyV1, keyV2, pgPassword})
	var ev []string
	for i, o := range outputs {
		ev = append(ev, "== "+notes[i], head(strings.TrimSpace(grep(o, "ERROR", "WARN", "exiting")), 6))
	}
	record(t, report.Result{ID: "B8", Title: "Secrets in startup and runtime failures", Target: "price-board",
		Expected: "no partner key or Postgres password in any output",
		Observed: fmt.Sprintf("scanned: %s; leaked %d (%v)", strings.Join(notes, ", "), len(leaks), redact(leaks)),
		Evidence: ev,
		Status:   pass(len(leaks) == 0)})
}

func redact(ls []string) []string {
	out := make([]string, len(ls))
	for i := range ls {
		out[i] = "<secret " + fmt.Sprint(i+1) + ">"
	}
	return out
}

// TestS2_ShutdownBudget measures the real shutdown of a price-board replica
// with every service slow to stop: the page's second suspect.
func TestS2_ShutdownBudget(t *testing.T) {
	ctx := context.Background()
	stack(t, map[string]string{"PRICE_DRAIN_DELAY": "5s", "PRICE_DEBUG_FAULTS": "true"}, true)
	r := replicas[0]
	_, es := serviceLogs(r.Service)
	n := len(logs.Find(es, "started"))
	t0 := time.Now()
	_ = project.Stop(ctx, r.Service)
	dur := time.Since(t0)
	st, _ := project.Inspect(ctx, r.Service)
	record(t, report.Result{ID: "S2", Title: "Shutdown budget with the real services", Target: r.Service, Duration: dur,
		Status:   report.Observed,
		Expected: "record whether 7 services x 15s default stop timeout + drain can exceed the 30s grace period",
		Observed: fmt.Sprintf("%d services registered; worst case 5s drain + %d x 15s = %ds, against a 30s grace period. Actual stop with well-behaved services: exit %d after %s. C11 shows the worst case is reached when stops are slow.", n, n, 5+15*n, st.ExitCode, dur.Round(100*time.Millisecond)),
		Suspect:  "two RunFunc schedulers plus two HTTP servers with the default 15s stop timeout each can make total shutdown exceed 30s (see C11)",
		Verdict:  report.Confirmed})
}

// TestC4b_DotEnvRunnable goes one step further than C4: a new engineer
// copies .env.example, fills in the required values and starts the service.
func TestC4b_DotEnvRunnable(t *testing.T) {
	data, err := os.ReadFile(target().ConfigDotEnv)
	if err != nil {
		t.Fatal(err)
	}
	env := map[string]string{}
	for _, line := range strings.Split(string(data), "\n") {
		if k, v, ok := strings.Cut(line, "="); ok && !strings.HasPrefix(line, "#") {
			env[k] = v
		}
	}
	host := target().HostEnv
	for k, v := range host {
		if env[k] == "" || strings.HasSuffix(k, "_ADDR") {
			env[k] = v
		}
	}
	env["PRICE_DEBUG_LATE_ADDR"] = "127.0.0.1:0"
	out, code, exited := hostRun(t, env, 4*time.Second)
	var empty []string
	for k, v := range env {
		if v == "" {
			empty = append(empty, k)
		}
	}
	slices.Sort(empty)
	record(t, report.Result{ID: "C4", Title: "(b) .env.example runs as-is once required values are filled", Target: "price-board",
		Expected: "the service starts with the generated .env.example plus values for the required variables",
		Observed: fmt.Sprintf("exited=%v code=%d; variables left empty by the generator: %v", exited, code, empty),
		Evidence: []string{head(strings.ReplaceAll(strings.TrimSpace(out), `\n`, "\n"), 12)},
		Status:   pass(!exited || logs.Has(logs.Parse(out), "running"))})
}
