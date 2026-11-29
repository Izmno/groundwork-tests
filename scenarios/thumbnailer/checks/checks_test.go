//go:build e2e

// Package checks runs the common checks against both Thumbnailer services
// and the scenario checks T1 to T7. Run with `make check S=thumbnailer`.
package checks

import (
	"context"
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"github.com/Izmno/groundwork-tests/harness/common"
	"github.com/Izmno/groundwork-tests/harness/compose"
	"github.com/Izmno/groundwork-tests/harness/report"
)

const (
	pgPassword  = "thumbs-pg-7c41e2"
	s3AccessKey = "thumbs-ak-31f0c2"
	s3SecretKey = "thumbs-s3-9b0d58aa"

	uploadURL      = "http://localhost:18080"
	uploadAdminURL = "http://localhost:19090"
	workerAdminURL = "http://localhost:19091"
	toxiURL        = "http://localhost:18474"
	natsMonURL     = "http://localhost:18222"
	minioHost      = "localhost:19900"
)

var (
	scenarioDir, _ = filepath.Abs("..")
	repoRoot, _    = filepath.Abs("../../..")
	project        = compose.New(scenarioDir, "gwt-thumbnailer")
	rep            = report.New("thumbnailer")
	secrets        = []string{pgPassword, s3AccessKey, s3SecretKey}
)

func TestMain(m *testing.M) {
	ctx := context.Background()
	keep := os.Getenv("GWT_KEEP") != ""
	if !keep {
		downAll(ctx)
	}
	rep.Groundwork = report.GroundworkFromGoMod(filepath.Join(scenarioDir, "go.mod"))
	code := m.Run()
	if path, err := rep.Write(repoRoot, scenarioDir); err == nil {
		println("report written to", path)
	}
	if !keep {
		downAll(ctx)
	}
	os.Exit(code)
}

// downAll removes the stack including the "scale" profile replicas, which a
// plain `compose down` leaves running.
func downAll(ctx context.Context) {
	_, _ = project.Run(ctx, "--profile", "scale", "down", "-v", "--remove-orphans", "-t", "1")
	_ = project.SetEnv(nil)
}

func hostDeps() map[string]string {
	return map[string]string{
		"DATABASE_URL":  "postgres://thumbs:" + pgPassword + "@127.0.0.1:1/thumbs?sslmode=disable",
		"NATS_URL":      "nats://127.0.0.1:1",
		"S3_ENDPOINT":   "127.0.0.1:1",
		"S3_ACCESS_KEY": s3AccessKey,
		"S3_SECRET_KEY": s3SecretKey,
	}
}

func uploadTarget() common.Target {
	env := hostDeps()
	env["UPLOAD_HTTP_ADDR"] = "127.0.0.1:0"
	env["UPLOAD_ADMIN_ADDR"] = "127.0.0.1:0"
	return common.Target{
		Service:        "upload-api",
		Prefix:         "UPLOAD",
		Binary:         filepath.Join(scenarioDir, "bin", "upload-api"),
		HostEnv:        env,
		RequiredVar:    "DATABASE_URL",
		Malformed:      map[string]string{"UPLOAD_STOP_TIMEOUT": "soon", "UPLOAD_MAX_UPLOAD_BYTES": "lots"},
		TypoVar:        "UPLOAD_HTTP_ADRR",
		AdminURL:       uploadAdminURL,
		LoadURL:        uploadURL + "/images/does-not-exist",
		LoadHeader:     http.Header{},
		Secrets:        secrets,
		ConfigMarkdown: filepath.Join(scenarioDir, "cmd", "upload-api", "CONFIG.md"),
		ConfigDotEnv:   filepath.Join(scenarioDir, "cmd", "upload-api", ".env.example"),
	}
}

func workerTarget() common.Target {
	env := hostDeps()
	env["THUMB_ADMIN_ADDR"] = "127.0.0.1:0"
	return common.Target{
		Service:        "thumb-worker",
		Prefix:         "THUMB",
		Binary:         filepath.Join(scenarioDir, "bin", "thumb-worker"),
		HostEnv:        env,
		RequiredVar:    "NATS_URL",
		Malformed:      map[string]string{"THUMB_JOB_TIMEOUT": "forever", "THUMB_CONCURRENCY": "many"},
		TypoVar:        "THUMB_CONCURENCY",
		AdminURL:       workerAdminURL,
		LoadURL:        workerAdminURL + "/metrics",
		Secrets:        secrets,
		ConfigMarkdown: filepath.Join(scenarioDir, "cmd", "thumb-worker", "CONFIG.md"),
		ConfigDotEnv:   filepath.Join(scenarioDir, "cmd", "thumb-worker", ".env.example"),
	}
}

func TestCommon(t *testing.T) {
	s := &common.Suite{Project: project, Report: rep, Targets: []common.Target{uploadTarget(), workerTarget()}}
	s.RunAll(t)
	downAll(context.Background())
}
