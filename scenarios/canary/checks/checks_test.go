//go:build e2e

// Package checks runs the common checks against the canary. It is the
// harness's own end-to-end test. Run with `make check S=canary`.
package checks

import (
	"context"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Izmno/groundwork-tests/harness/common"
	"github.com/Izmno/groundwork-tests/harness/compose"
	"github.com/Izmno/groundwork-tests/harness/probe"
	"github.com/Izmno/groundwork-tests/harness/report"
	"github.com/Izmno/groundwork-tests/harness/toxi"
)

const token = "canary-token-5f3a9c"

var (
	scenarioDir, _ = filepath.Abs("..")
	repoRoot, _    = filepath.Abs("../../..")
	project        = compose.New(scenarioDir, "gwt-canary")
	rep            = report.New("canary")
)

func TestMain(m *testing.M) {
	ctx := context.Background()
	if os.Getenv("GWT_KEEP") == "" {
		defer project.Down(ctx)
	}
	rep.Groundwork = report.GroundworkFromGoMod(filepath.Join(scenarioDir, "go.mod"))
	code := m.Run()
	if path, err := rep.Write(repoRoot, scenarioDir); err == nil {
		println("report written to", path)
	}
	if os.Getenv("GWT_KEEP") == "" {
		_ = project.Down(ctx)
	}
	os.Exit(code)
}

func target() common.Target {
	return common.Target{
		Service: "canary",
		Prefix:  "CANARY",
		Binary:  filepath.Join(scenarioDir, "bin", "canary"),
		HostEnv: map[string]string{
			"CANARY_REDIS_ADDR": "127.0.0.1:1",
			"CANARY_API_TOKEN":  token,
			"CANARY_HTTP_ADDR":  "127.0.0.1:0",
			"CANARY_ADMIN_ADDR": "127.0.0.1:0",
		},
		RequiredVar:    "CANARY_REDIS_ADDR",
		Malformed:      map[string]string{"CANARY_STOP_TIMEOUT": "soon", "CANARY_LOG_LEVEL": "loud"},
		TypoVar:        "CANARY_HTTP_ADRR",
		AdminURL:       "http://localhost:19090",
		LoadURL:        "http://localhost:18080/hello",
		LoadHeader:     http.Header{"Authorization": {"Bearer " + token}},
		Secrets:        []string{token},
		ConfigMarkdown: filepath.Join(scenarioDir, "cmd", "canary", "CONFIG.md"),
		ConfigDotEnv:   filepath.Join(scenarioDir, "cmd", "canary", ".env.example"),
	}
}

func TestCommon(t *testing.T) {
	s := &common.Suite{Project: project, Report: rep, Targets: []common.Target{target()}}
	s.RunAll(t)
}

// TestToxiproxy proves the Toxiproxy wiring: cutting the Redis proxy makes
// the canary not ready, restoring it makes it ready again.
func TestToxiproxy(t *testing.T) {
	ctx := context.Background()
	tg := target()
	if err := project.SetEnv(map[string]map[string]string{"canary": {"CANARY_DEBUG_FAULTS": "true"}}); err != nil {
		t.Fatal(err)
	}
	if err := project.Up(ctx, "canary"); err != nil {
		t.Fatal(err)
	}
	if err := probe.WaitFor(ctx, tg.AdminURL+"/readyz", 200, 60*time.Second); err != nil {
		t.Fatal(err)
	}
	tc := toxi.New("http://localhost:18474")
	defer tc.Reset(ctx)
	res := report.Result{ID: "H1", Title: "Toxiproxy partition flips readiness", Target: "canary",
		Expected: "readyz 503 while the redis proxy is disabled, 200 after"}
	if err := tc.SetEnabled(ctx, "redis", false); err != nil {
		t.Fatal(err)
	}
	down := probe.WaitFor(ctx, tg.AdminURL+"/readyz", 503, 10*time.Second)
	if err := tc.SetEnabled(ctx, "redis", true); err != nil {
		t.Fatal(err)
	}
	up := probe.WaitFor(ctx, tg.AdminURL+"/readyz", 200, 10*time.Second)
	res.Status = report.Pass
	res.Observed = "readiness followed the partition"
	if down != nil || up != nil {
		res.Status = report.Fail
		res.Observed = "down: " + errString(down) + "; up: " + errString(up)
	}
	rep.Add(res)
	if res.Status != report.Pass {
		t.Error(res.Observed)
	}
}

func errString(err error) string {
	if err == nil {
		return "ok"
	}
	return err.Error()
}
