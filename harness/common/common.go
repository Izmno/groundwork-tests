// Package common implements the checks C1 to C12 from the Tests page. They
// apply to every service that follows the fault-injection contract in the
// harness README.
package common

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"slices"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/Izmno/groundwork-tests/harness/compose"
	"github.com/Izmno/groundwork-tests/harness/logs"
	"github.com/Izmno/groundwork-tests/harness/probe"
	"github.com/Izmno/groundwork-tests/harness/report"
)

// Target is one service under test.
type Target struct {
	// Service is the compose service name.
	Service string
	// Prefix is the conf prefix, e.g. "PARCEL". Contract variables are
	// <Prefix>_START_TIMEOUT, <Prefix>_STOP_TIMEOUT, <Prefix>_DRAIN_DELAY
	// and <Prefix>_DEBUG_*.
	Prefix string
	// Binary is the host path of the service binary, for config checks
	// that run the process directly (C2, C3, C4).
	Binary string
	// HostEnv is a complete, valid environment for running Binary on the
	// host. Nothing else from the process environment is passed.
	HostEnv map[string]string
	// RequiredVar is a required variable to unset in C2.
	RequiredVar string
	// Malformed maps variables to unparsable values for C2.
	Malformed map[string]string
	// TypoVar is a misspelt variable under the prefix for C2 (Strict).
	TypoVar string
	// AdminURL serves /healthz, /readyz and /debug/ (e.g. http://localhost:19090).
	AdminURL string
	// LoadURL is a cheap request used as background traffic.
	LoadURL string
	// LoadHeader is added to load requests (e.g. Authorization).
	LoadHeader http.Header
	// Secrets are values that must never appear in output.
	Secrets []string
	// ConfigMarkdown and ConfigDotEnv are the committed docs for C4.
	ConfigMarkdown, ConfigDotEnv string
	// Grace is the compose stop_grace_period (default 30s).
	Grace time.Duration
	// ReadyTimeout bounds waiting for readiness (default 90s).
	ReadyTimeout time.Duration
}

func (t Target) grace() time.Duration {
	if t.Grace > 0 {
		return t.Grace
	}
	return 30 * time.Second
}

func (t Target) readyTimeout() time.Duration {
	if t.ReadyTimeout > 0 {
		return t.ReadyTimeout
	}
	return 90 * time.Second
}

func (t Target) v(name string) string { return t.Prefix + "_" + name }

// Suite runs common checks against a compose project.
type Suite struct {
	Project *compose.Project
	Report  *report.Report
	Targets []Target
}

// RunAll runs C1 to C13 against every target.
func (s *Suite) RunAll(t *testing.T) {
	checks := []struct {
		name string
		fn   func(*testing.T, Target)
	}{
		{"C1", s.C1}, {"C2", s.C2}, {"C3", s.C3}, {"C4", s.C4},
		{"C5", s.C5}, {"C6", s.C6}, {"C7", s.C7}, {"C8", s.C8},
		{"C9", s.C9}, {"C10", s.C10}, {"C11", s.C11}, {"C12", s.C12},
		{"C13", s.C13},
	}
	for _, tg := range s.Targets {
		for _, c := range checks {
			t.Run(c.name+"/"+tg.Service, func(t *testing.T) { c.fn(t, tg) })
		}
	}
}

func (s *Suite) record(t *testing.T, res report.Result) {
	t.Helper()
	s.Report.Add(res)
	t.Logf("%s %s [%s]: %s", res.ID, res.Title, res.Status, res.Observed)
}

func (s *Suite) errResult(t *testing.T, id, title string, tg Target, err error) {
	t.Helper()
	s.record(t, report.Result{ID: id, Title: title, Target: tg.Service, Status: report.Error, Observed: err.Error()})
}

// fresh recreates the target with the contract's debug env plus env, and
// waits for readiness when wait is true.
func (s *Suite) fresh(ctx context.Context, tg Target, env map[string]string, wait bool) error {
	all := map[string]string{tg.v("DEBUG_FAULTS"): "true"}
	for k, v := range env {
		all[k] = v
	}
	if err := s.Project.SetEnv(map[string]map[string]string{tg.Service: all}); err != nil {
		return err
	}
	if err := s.Project.Up(ctx, tg.Service); err != nil {
		return err
	}
	if !wait {
		return nil
	}
	return probe.WaitFor(ctx, tg.AdminURL+"/readyz", http.StatusOK, tg.readyTimeout())
}

func (s *Suite) logs(ctx context.Context, tg Target) (string, []logs.Entry) {
	raw, _ := s.Project.Logs(ctx, tg.Service)
	return raw, logs.Parse(raw)
}

func post(url string) (int, error) {
	resp, err := http.Post(url, "text/plain", nil)
	if err != nil {
		return 0, err
	}
	resp.Body.Close()
	return resp.StatusCode, nil
}

func tail(raw string, n int) string {
	lines := strings.Split(strings.TrimRight(raw, "\n"), "\n")
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	return strings.Join(lines, "\n")
}

// ---- C1 ----

// C1 checks a clean start and a graceful stop with no traffic.
func (s *Suite) C1(t *testing.T, tg Target) {
	ctx := context.Background()
	const id, title = "C1", "Clean start and stop"
	if err := s.fresh(ctx, tg, nil, true); err != nil {
		s.errResult(t, id, title, tg, err)
		return
	}
	start := time.Now()
	stopErr := s.Project.Stop(ctx, tg.Service)
	dur := time.Since(start)
	st, err := s.Project.Inspect(ctx, tg.Service)
	if err != nil || stopErr != nil {
		s.errResult(t, id, title, tg, errors.Join(err, stopErr))
		return
	}
	raw, es := s.logs(ctx, tg)
	starts := logs.Services(es, "starting")
	stops := logs.Services(es, "stopping")
	rev := slices.Clone(starts)
	slices.Reverse(rev)
	orderOK := slices.Equal(rev, stops)
	var gor string
	if ex := logs.Find(es, "exit"); len(ex) > 0 {
		gor = ex[0].Str("goroutines")
	}
	res := report.Result{
		ID: id, Title: title, Target: tg.Service, Duration: dur,
		Expected: "exit 0 well within the grace period; stop order is the reverse of start order",
		Observed: fmt.Sprintf("exit %d after %s; start order %v; stop order %v; goroutines at exit %s",
			st.ExitCode, dur.Round(time.Millisecond), starts, stops, orDash(gor)),
		Evidence: []string{tail(raw, 30)},
	}
	switch {
	case st.ExitCode == 0 && orderOK && dur < tg.grace()/2:
		res.Status = report.Pass
	case st.ExitCode == 0 && orderOK:
		res.Status = report.Partial
	default:
		res.Status = report.Fail
	}
	s.record(t, res)
}

// ---- C2 ----

type hostRun struct {
	code    int
	exited  bool
	out     string
	elapsed time.Duration
}

func runHost(ctx context.Context, bin string, env map[string]string, timeout time.Duration, args ...string) (hostRun, error) {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, args...)
	cmd.Env = []string{}
	keys := make([]string, 0, len(env))
	for k := range env {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		cmd.Env = append(cmd.Env, k+"="+env[k])
	}
	var out bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &out
	start := time.Now()
	err := cmd.Run()
	r := hostRun{out: out.String(), elapsed: time.Since(start)}
	if ctx.Err() != nil {
		r.exited = false
		return r, nil
	}
	r.exited = true
	var ee *exec.ExitError
	switch {
	case err == nil:
		r.code = 0
	case errors.As(err, &ee):
		r.code = ee.ExitCode()
	default:
		return r, err
	}
	return r, nil
}

func clone(m map[string]string) map[string]string {
	out := make(map[string]string, len(m))
	for k, v := range m {
		out[k] = v
	}
	return out
}

// C2 checks that bad configuration stops the process before it starts.
func (s *Suite) C2(t *testing.T, tg Target) {
	ctx := context.Background()
	const id = "C2"
	if tg.Binary == "" {
		s.record(t, report.Result{ID: id, Title: "Missing and invalid configuration", Target: tg.Service, Status: report.Skipped, Observed: "no host binary"})
		return
	}
	fails := func(r hostRun) bool { return r.exited && r.code != 0 }
	started := func(r hostRun) bool { return logs.Has(logs.Parse(r.out), "starting") }

	// (a) required unset
	env := clone(tg.HostEnv)
	delete(env, tg.RequiredVar)
	r, err := runHost(ctx, tg.Binary, env, 5*time.Second)
	if err != nil {
		s.errResult(t, id, "(a) required variable unset", tg, err)
	} else {
		res := report.Result{ID: id, Title: "(a) required variable unset", Target: tg.Service, Duration: r.elapsed,
			Expected: "non-zero exit before any service starts; the message names " + tg.RequiredVar,
			Observed: fmt.Sprintf("exited=%v code=%d after %s; names variable=%v; services started=%v",
				r.exited, r.code, r.elapsed.Round(time.Millisecond), strings.Contains(r.out, tg.RequiredVar), started(r)),
			Evidence: []string{tail(r.out, 15)}}
		res.Status = report.Fail
		if fails(r) && strings.Contains(r.out, tg.RequiredVar) && !started(r) {
			res.Status = report.Pass
		}
		s.record(t, res)
	}

	// (b) several problems at once
	env = clone(tg.HostEnv)
	delete(env, tg.RequiredVar)
	names := []string{tg.RequiredVar}
	for k, v := range tg.Malformed {
		env[k] = v
		names = append(names, k)
	}
	r, err = runHost(ctx, tg.Binary, env, 5*time.Second)
	if err != nil {
		s.errResult(t, id, "(b) every problem in one error", tg, err)
	} else {
		var missing []string
		for _, n := range names {
			if !strings.Contains(r.out, n) {
				missing = append(missing, n)
			}
		}
		res := report.Result{ID: id, Title: "(b) every problem in one error", Target: tg.Service, Duration: r.elapsed,
			Expected: fmt.Sprintf("one error that lists all of %v", names),
			Observed: fmt.Sprintf("exited=%v code=%d; not mentioned: %v", r.exited, r.code, missing),
			Evidence: []string{tail(r.out, 20)}}
		res.Status = report.Fail
		if fails(r) && len(missing) == 0 {
			res.Status = report.Pass
		}
		s.record(t, res)
	}

	// (c) typo under the prefix
	if tg.TypoVar != "" {
		env = clone(tg.HostEnv)
		env[tg.TypoVar] = "x"
		r, err = runHost(ctx, tg.Binary, env, 5*time.Second)
		if err != nil {
			s.errResult(t, id, "(c) typo under the prefix", tg, err)
		} else {
			res := report.Result{ID: id, Title: "(c) typo under the prefix", Target: tg.Service, Duration: r.elapsed,
				Expected: "Strict mode rejects " + tg.TypoVar + " with a did-you-mean hint",
				Observed: fmt.Sprintf("exited=%v code=%d; hint=%v", r.exited, r.code, strings.Contains(r.out, "did you mean")),
				Evidence: []string{tail(r.out, 10)}}
			res.Status = report.Fail
			if fails(r) && strings.Contains(r.out, "did you mean") {
				res.Status = report.Pass
			}
			s.record(t, res)
		}
	}

	// (d) required set to the empty string
	env = clone(tg.HostEnv)
	env[tg.RequiredVar] = ""
	r, err = runHost(ctx, tg.Binary, env, 8*time.Second)
	if err != nil {
		s.errResult(t, id, "(d) required variable empty", tg, err)
	} else {
		what := "kept running for 8s (accepted the empty value)"
		if r.exited {
			what = fmt.Sprintf("exited with code %d after %s", r.code, r.elapsed.Round(time.Millisecond))
		}
		s.record(t, report.Result{ID: id, Title: "(d) required variable empty", Target: tg.Service, Duration: r.elapsed,
			Status:   report.Observed,
			Expected: "`required` means present, so the empty value is accepted by conf; record what the service did with it",
			Observed: what + fmt.Sprintf("; services started=%v", started(r)),
			Evidence: []string{tail(r.out, 15)}})
	}
}

// ---- C3 ----

// C3 checks that secret values never reach any output.
func (s *Suite) C3(t *testing.T, tg Target) {
	ctx := context.Background()
	const id, title = "C3", "Secrets never leak"
	var outputs []string
	var notes []string
	if tg.Binary != "" {
		env := clone(tg.HostEnv)
		for k, v := range tg.Malformed {
			env[k] = v
		}
		r, err := runHost(ctx, tg.Binary, env, 5*time.Second)
		if err == nil {
			outputs = append(outputs, r.out)
			notes = append(notes, "config error on host")
		}
		env = clone(tg.HostEnv)
		r, err = runHost(ctx, tg.Binary, env, 5*time.Second, "config", "markdown")
		if err == nil {
			outputs = append(outputs, r.out)
			notes = append(notes, "config markdown")
		}
	}
	if err := s.fresh(ctx, tg, nil, true); err != nil {
		s.errResult(t, id, title, tg, fmt.Errorf("service did not become ready (is the secret delivered via _FILE?): %w", err))
		return
	}
	notes = append(notes, "ready with secrets from the compose file")
	_, _ = post(tg.AdminURL + "/debug/panic")
	_, _ = post(tg.AdminURL + "/debug/fail")
	_, _, _ = s.Project.WaitExit(ctx, tg.Service, tg.grace()+10*time.Second)
	raw, _ := s.logs(ctx, tg)
	outputs = append(outputs, raw)
	notes = append(notes, "handler panic + worker failure in docker")
	leaks := logs.Leaks(strings.Join(outputs, "\n"), tg.Secrets)
	res := report.Result{ID: id, Title: title, Target: tg.Service,
		Expected: "no secret value in any log line, error, panic or generated doc",
		Observed: fmt.Sprintf("scanned: %s; leaked %d of %d secrets", strings.Join(notes, ", "), len(leaks), len(tg.Secrets)),
		Status:   report.Pass}
	if len(leaks) > 0 {
		res.Status = report.Fail
		for _, l := range leaks {
			for _, line := range strings.Split(strings.Join(outputs, "\n"), "\n") {
				if strings.Contains(line, l) {
					res.Evidence = append(res.Evidence, strings.ReplaceAll(line, l, "<SECRET>"))
					break
				}
			}
		}
	}
	if len(tg.Secrets) == 0 {
		res.Status = report.Skipped
		res.Observed = "target lists no secrets"
	}
	s.record(t, res)
}

// ---- C4 ----

// C4 checks that the committed CONFIG.md and .env.example match the binary.
func (s *Suite) C4(t *testing.T, tg Target) {
	ctx := context.Background()
	const id, title = "C4", "Config documentation is current"
	if tg.Binary == "" {
		s.record(t, report.Result{ID: id, Title: title, Target: tg.Service, Status: report.Skipped, Observed: "no host binary"})
		return
	}
	var stale []string
	for _, c := range []struct{ format, path string }{{"markdown", tg.ConfigMarkdown}, {"dotenv", tg.ConfigDotEnv}} {
		r, err := runHost(ctx, tg.Binary, nil, 5*time.Second, "config", c.format)
		if err != nil || !r.exited || r.code != 0 {
			stale = append(stale, c.format+": generation failed")
			continue
		}
		want, err := os.ReadFile(c.path)
		if err != nil {
			stale = append(stale, c.path+": missing")
			continue
		}
		if string(want) != r.out {
			stale = append(stale, c.path+": out of date")
		}
	}
	res := report.Result{ID: id, Title: title, Target: tg.Service, Status: report.Pass,
		Expected: "CONFIG.md and .env.example equal `config markdown` / `config dotenv` output",
		Observed: "both match"}
	if len(stale) > 0 {
		res.Status = report.Fail
		res.Observed = strings.Join(stale, "; ")
	}
	s.record(t, res)
}

// ---- C5 ----

// C5 sends SIGTERM (via docker stop) while a Start call is still blocking.
func (s *Suite) C5(t *testing.T, tg Target) {
	ctx := context.Background()
	const id, title = "C5", "SIGTERM during startup"
	if err := s.fresh(ctx, tg, map[string]string{tg.v("DEBUG_START_DELAY"): "120s"}, false); err != nil {
		s.errResult(t, id, title, tg, err)
		return
	}
	// Wait until the slow debug service is starting.
	deadline := time.Now().Add(tg.readyTimeout())
	for {
		_, es := s.logs(ctx, tg)
		if slices.Contains(logs.Services(es, "starting"), "debug-start-delay") {
			break
		}
		if time.Now().After(deadline) {
			s.errResult(t, id, title, tg, errors.New("debug-start-delay never started"))
			return
		}
		time.Sleep(200 * time.Millisecond)
	}
	time.Sleep(time.Second)
	start := time.Now()
	_ = s.Project.Stop(ctx, tg.Service)
	dur := time.Since(start)
	st, err := s.Project.Inspect(ctx, tg.Service)
	if err != nil {
		s.errResult(t, id, title, tg, err)
		return
	}
	raw, es := s.logs(ctx, tg)
	stops := logs.Services(es, "stopping")
	killed := st.ExitCode == 137 || dur >= tg.grace()-time.Second
	res := report.Result{ID: id, Title: title, Target: tg.Service, Duration: dur,
		Expected: "startup is aborted promptly; services that already started are stopped in reverse; exit within a few seconds",
		Observed: fmt.Sprintf("exit %d after %s; services stopped: %v", st.ExitCode, dur.Round(time.Millisecond), stops),
		Suspect:  "the signal handler is installed only after every service started and the start context ignores Run's context, so SIGTERM during Start is not handled",
		Evidence: []string{tail(raw, 20)}}
	switch {
	case !killed && len(stops) > 0 && dur < 10*time.Second:
		res.Status, res.Verdict = report.Pass, report.Refuted
	case killed || len(stops) == 0:
		res.Status, res.Verdict = report.Fail, report.Confirmed
		if !killed {
			res.Observed += " (the signal terminated the process without stopping started services; exit 2 is Go's default SIGTERM behaviour)"
		} else {
			res.Observed += " (SIGTERM ignored; killed by SIGKILL at the end of the grace period)"
		}
	default:
		res.Status, res.Verdict = report.Partial, report.Inconclusive
	}
	s.record(t, res)
}

// ---- C6 ----

// C6 sends two SIGTERMs one second apart under light load.
func (s *Suite) C6(t *testing.T, tg Target) {
	ctx := context.Background()
	const id, title = "C6", "Double signal"
	if err := s.fresh(ctx, tg, map[string]string{tg.v("DRAIN_DELAY"): "5s"}, true); err != nil {
		s.errResult(t, id, title, tg, err)
		return
	}
	stopLoad, loadRes := startLoad(tg)
	time.Sleep(2 * time.Second)
	_ = s.Project.Kill(ctx, tg.Service, "TERM")
	time.Sleep(time.Second)
	second := time.Now()
	_ = s.Project.Kill(ctx, tg.Service, "TERM")
	st, dur, err := s.Project.WaitExit(ctx, tg.Service, tg.grace())
	stopLoad()
	if err != nil {
		s.errResult(t, id, title, tg, err)
		return
	}
	_ = second
	raw, es := s.logs(ctx, tg)
	forced := logs.Has(es, "second signal, forcing exit")
	res := report.Result{ID: id, Title: title, Target: tg.Service, Duration: dur,
		Expected: "second signal forces exit 1 immediately and says so in the log",
		Observed: fmt.Sprintf("exit %d %s after the second signal; logged=%v; load: %s", st.ExitCode, dur.Round(time.Millisecond), forced, loadRes().Summary()),
		Evidence: []string{tail(raw, 15)}}
	res.Status = report.Fail
	if st.ExitCode == 1 && forced && dur < 3*time.Second {
		res.Status = report.Pass
	}
	s.record(t, res)
}

func startLoad(tg Target) (stop func(), result func() *loadResult) {
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan *loadResult, 1)
	go func() { done <- runLoad(ctx, tg) }()
	var res *loadResult
	return cancel, func() *loadResult {
		if res == nil {
			res = <-done
		}
		return res
	}
}

// ---- C7 ----

// C7 injects panics in a handler, in app.Go, and in a bare goroutine.
func (s *Suite) C7(t *testing.T, tg Target) {
	ctx := context.Background()
	const id = "C7"

	// (a) handler panic
	if err := s.fresh(ctx, tg, nil, true); err != nil {
		s.errResult(t, id, "(a) handler panic", tg, err)
	} else {
		code, perr := post(tg.AdminURL + "/debug/panic")
		time.Sleep(time.Second)
		st, _ := s.Project.Inspect(ctx, tg.Service)
		hz, _ := httpStatus(tg.AdminURL + "/healthz")
		raw, es := s.logs(ctx, tg)
		jsonStack := logs.StackInJSON(es)
		res := report.Result{ID: id, Title: "(a) handler panic", Target: tg.Service,
			Expected: "process keeps running; the panic and its stack are logged as structured JSON",
			Observed: fmt.Sprintf("response %d (err %v); running=%v healthz=%d; stack in JSON log=%v; non-JSON lines=%d",
				code, errStr(perr), st.Running, hz, jsonStack, len(logs.NonJSON(es))),
			Evidence: []string{tail(raw, 12)}}
		switch {
		case st.Running && jsonStack:
			res.Status = report.Pass
		case st.Running:
			res.Status = report.Partial
		default:
			res.Status = report.Fail
		}
		s.record(t, res)
	}

	// (b) app.Go panic
	if err := s.fresh(ctx, tg, nil, true); err != nil {
		s.errResult(t, id, "(b) app.Go panic", tg, err)
	} else {
		_, _ = post(tg.AdminURL + "/debug/panic-appgo")
		st, dur, err := s.Project.WaitExit(ctx, tg.Service, tg.grace())
		raw, es := s.logs(ctx, tg)
		res := report.Result{ID: id, Title: "(b) app.Go panic", Target: tg.Service, Duration: dur,
			Expected: "graceful shutdown, stack in the JSON log, exit 1",
			Observed: fmt.Sprintf("exit %d after %s (wait err %v); stack in JSON=%v; services stopped=%v",
				st.ExitCode, dur.Round(time.Millisecond), errStr(err), logs.StackInJSON(es), logs.Services(es, "stopping")),
			Evidence: []string{tail(raw, 15)}}
		res.Status = report.Fail
		if err == nil && st.ExitCode == 1 && logs.StackInJSON(es) && len(logs.Services(es, "stopping")) > 0 {
			res.Status = report.Pass
		}
		s.record(t, res)
	}

	// (c) bare goroutine panic
	if err := s.fresh(ctx, tg, nil, true); err != nil {
		s.errResult(t, id, "(c) bare goroutine panic", tg, err)
	} else {
		_, _ = post(tg.AdminURL + "/debug/panic-go")
		st, dur, err := s.Project.WaitExit(ctx, tg.Service, 10*time.Second)
		raw, es := s.logs(ctx, tg)
		s.record(t, report.Result{ID: id, Title: "(c) bare goroutine panic", Target: tg.Service, Duration: dur,
			Status:   report.Observed,
			Expected: "Go semantics: the process crashes (exit 2) with a raw stack and no graceful stop",
			Observed: fmt.Sprintf("exit %d after %s (wait err %v); raw crash dump=%v; services stopped=%v",
				st.ExitCode, dur.Round(time.Millisecond), errStr(err), logs.RawCrash(es), logs.Services(es, "stopping")),
			Evidence: []string{tail(raw, 10)}})
	}
}

// ---- C8 ----

// C8 makes a RunFunc worker return nil while the app keeps running.
func (s *Suite) C8(t *testing.T, tg Target) {
	ctx := context.Background()
	const id, title = "C8", "A worker that quietly exits"
	if err := s.fresh(ctx, tg, nil, true); err != nil {
		s.errResult(t, id, title, tg, err)
		return
	}
	p := probe.Start(tg.AdminURL+"/readyz", 250*time.Millisecond)
	_, _ = post(tg.AdminURL + "/debug/worker-exit")
	time.Sleep(5 * time.Second)
	trans := p.Stop()
	st, _ := s.Project.Inspect(ctx, tg.Service)
	ready := len(trans) > 0 && trans[len(trans)-1].Status == http.StatusOK
	raw, _ := s.logs(ctx, tg)
	res := report.Result{ID: id, Title: title, Target: tg.Service,
		Expected: "the app shuts down, or readiness turns false, so the orchestrator notices the dead worker",
		Observed: fmt.Sprintf("after 5s: running=%v, ready=%v", st.Running, ready),
		Suspect:  "groundwork only logs a warning and stays in StateRunning",
		Evidence: []string{formatTrans(trans), tail(raw, 8)}}
	if st.Running && ready {
		res.Status, res.Verdict = report.Fail, report.Confirmed
	} else {
		res.Status, res.Verdict = report.Pass, report.Refuted
	}
	s.record(t, res)
	_ = s.Project.Stop(ctx, tg.Service)
}

// ---- C9 ----

// C9 triggers a failure during the drain delay of a graceful shutdown.
func (s *Suite) C9(t *testing.T, tg Target) {
	ctx := context.Background()
	const id, title = "C9", "Failure during shutdown"
	if err := s.fresh(ctx, tg, map[string]string{tg.v("DRAIN_DELAY"): "4s"}, true); err != nil {
		s.errResult(t, id, title, tg, err)
		return
	}
	_ = s.Project.Kill(ctx, tg.Service, "TERM")
	time.Sleep(500 * time.Millisecond)
	code, perr := post(tg.AdminURL + "/debug/fail-after?d=500ms")
	st, dur, err := s.Project.WaitExit(ctx, tg.Service, tg.grace())
	if err != nil {
		s.errResult(t, id, title, tg, err)
		return
	}
	raw, es := s.logs(ctx, tg)
	logged := logs.Has(es, "service failure")
	res := report.Result{ID: id, Title: title, Target: tg.Service, Duration: dur,
		Expected: "the failure is logged and the process exits non-zero",
		Observed: fmt.Sprintf("fail request %d (err %v); exit %d; failure logged=%v", code, errStr(perr), st.ExitCode, logged),
		Suspect:  "Run stops reading failures once shutdown started, so the process exits 0",
		Evidence: []string{tail(raw, 15)}}
	switch {
	case st.ExitCode != 0:
		res.Status, res.Verdict = report.Pass, report.Refuted
	case logged:
		res.Status, res.Verdict = report.Fail, report.Confirmed
	default:
		res.Status, res.Verdict = report.Fail, report.Inconclusive
		res.Observed += " (failure was not even logged; did the fail request reach the service during drain?)"
	}
	s.record(t, res)
}

// ---- C10 ----

// C10 makes a Start outlive the start timeout and then succeed.
func (s *Suite) C10(t *testing.T, tg Target) {
	ctx := context.Background()
	const id, title = "C10", "Start timeout leak"
	env := map[string]string{
		tg.v("START_TIMEOUT"):    "2s",
		tg.v("DEBUG_LATE_START"): "5s",
		tg.v("DEBUG_LINGER"):     "8s",
	}
	if err := s.fresh(ctx, tg, env, false); err != nil {
		s.errResult(t, id, title, tg, err)
		return
	}
	st, dur, err := s.Project.WaitExit(ctx, tg.Service, 60*time.Second)
	if err != nil {
		s.errResult(t, id, title, tg, err)
		return
	}
	raw, es := s.logs(ctx, tg)
	failed := logs.Has(es, "start failed")
	opened := logs.Has(es, "debug-late-start opened listener")
	res := report.Result{ID: id, Title: title, Target: tg.Service, Duration: dur,
		Expected: "startup fails with a timeout; anything the timed-out Start opened is closed",
		Observed: fmt.Sprintf("exit %d; start failed logged=%v; late Start opened its listener after the timeout=%v (and nothing stopped it)", st.ExitCode, failed, opened),
		Suspect:  "the timed-out Start keeps running and nothing calls Stop on what it opens",
		Evidence: []string{tail(raw, 15)}}
	switch {
	case !failed:
		res.Status, res.Verdict = report.Fail, report.Inconclusive
	case opened:
		res.Status, res.Verdict = report.Fail, report.Confirmed
	default:
		res.Status, res.Verdict = report.Pass, report.Refuted
	}
	s.record(t, res)
}

// ---- C11 ----

// C11 compares the worst-case shutdown with the grace period.
func (s *Suite) C11(t *testing.T, tg Target) {
	ctx := context.Background()
	const id, title = "C11", "Shutdown budget vs grace period"
	env := map[string]string{
		tg.v("DRAIN_DELAY"):      "5s",
		tg.v("DEBUG_SLOW_STOPS"): "4",
		tg.v("DEBUG_SLOW_STOP"):  "60s",
	}
	if err := s.fresh(ctx, tg, env, true); err != nil {
		s.errResult(t, id, title, tg, err)
		return
	}
	start := time.Now()
	_ = s.Project.Stop(ctx, tg.Service)
	dur := time.Since(start)
	st, _ := s.Project.Inspect(ctx, tg.Service)
	raw, _ := s.logs(ctx, tg)
	killed := st.ExitCode == 137
	res := report.Result{ID: id, Title: title, Target: tg.Service, Duration: dur,
		Expected: fmt.Sprintf("shutdown fits the %s grace period, or the app warns at startup that it cannot", tg.grace()),
		Observed: fmt.Sprintf("4 slow services + 5s drain: exit %d after %s", st.ExitCode, dur.Round(time.Millisecond)),
		Suspect:  "stop timeouts are per service with no total budget, so the container is SIGKILLed",
		Evidence: []string{tail(raw, 15)}}
	if killed {
		res.Status, res.Verdict = report.Fail, report.Confirmed
	} else {
		res.Status, res.Verdict = report.Pass, report.Refuted
	}
	s.record(t, res)
}

// ---- C12 ----

// C12 records whether the drain delay also applies to a failure.
func (s *Suite) C12(t *testing.T, tg Target) {
	ctx := context.Background()
	const id, title = "C12", "Drain delay on a failure"
	if err := s.fresh(ctx, tg, map[string]string{tg.v("DRAIN_DELAY"): "5s"}, true); err != nil {
		s.errResult(t, id, title, tg, err)
		return
	}
	p := probe.Start(tg.AdminURL+"/readyz", 250*time.Millisecond)
	start := time.Now()
	_, _ = post(tg.AdminURL + "/debug/fail")
	st, dur, err := s.Project.WaitExit(ctx, tg.Service, tg.grace())
	trans := p.Stop()
	if err != nil {
		s.errResult(t, id, title, tg, err)
		return
	}
	_ = start
	drained := dur >= 5*time.Second
	s.record(t, report.Result{ID: id, Title: title, Target: tg.Service, Duration: dur,
		Status:   report.Observed,
		Expected: "a judgment call: record whether a fatal failure waits out the drain delay",
		Observed: fmt.Sprintf("exit %d after %s; drain delay applied=%v", st.ExitCode, dur.Round(time.Millisecond), drained),
		Evidence: []string{formatTrans(trans)}})
}

// ---- C13 ----

// C13 checks that a RunFunc worker keeps running when a start timeout is
// configured. Found by the first canary run: groundwork derives the start
// context with WithTimeout and cancels it when Start returns, and RunFunc
// derives its run context from that start context.
func (s *Suite) C13(t *testing.T, tg Target) {
	ctx := context.Background()
	const id, title = "C13", "RunFunc survives a start timeout"
	if err := s.fresh(ctx, tg, map[string]string{tg.v("START_TIMEOUT"): "30s"}, true); err != nil {
		s.errResult(t, id, title, tg, err)
		return
	}
	time.Sleep(time.Second)
	_, _ = post(tg.AdminURL + "/debug/fail")
	st, dur, err := s.Project.WaitExit(ctx, tg.Service, 10*time.Second)
	raw, _ := s.logs(ctx, tg)
	res := report.Result{ID: id, Title: title, Target: tg.Service, Duration: dur,
		Expected: "with WithStartTimeout set, the debug RunFunc worker is still running and its failure shuts the app down",
		Suspect:  "WithStartTimeout cancels the context every RunFunc runs under as soon as Start returns, so workers stop silently right after startup",
		Evidence: []string{tail(raw, 12)}}
	if err == nil {
		res.Status, res.Verdict = report.Pass, report.Refuted
		res.Observed = fmt.Sprintf("worker failure shut the app down (exit %d after %s)", st.ExitCode, dur.Round(time.Millisecond))
	} else {
		res.Status, res.Verdict = report.Fail, report.Confirmed
		res.Observed = "worker did not react to /debug/fail within 10s: it had already stopped after startup, with nothing logged"
		_ = s.Project.Stop(ctx, tg.Service)
	}
	s.record(t, res)
}

// ---- helpers ----

func httpStatus(url string) (int, error) {
	c := &http.Client{Timeout: 2 * time.Second}
	resp, err := c.Get(url)
	if err != nil {
		return 0, err
	}
	resp.Body.Close()
	return resp.StatusCode, nil
}

func formatTrans(trans []probe.Transition) string {
	if len(trans) == 0 {
		return "readyz: no samples"
	}
	var b strings.Builder
	t0 := trans[0].At
	for _, tr := range trans {
		fmt.Fprintf(&b, "readyz +%6s  %d %s\n", tr.At.Sub(t0).Round(10*time.Millisecond), tr.Status, tr.Err)
	}
	return b.String()
}

func errStr(err error) string {
	if err == nil {
		return "none"
	}
	return err.Error()
}

func orDash(s string) string {
	if s == "" {
		return "-"
	}
	return s
}
