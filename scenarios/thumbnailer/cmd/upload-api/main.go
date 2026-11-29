// Command upload-api accepts image uploads for the Thumbnailer scenario.
//
// POST /images stores the original in object storage, inserts a pending row
// and publishes a job to JetStream, then returns 202 with the image ID.
// GET /images/{id} returns the status and, when ready, the thumbnail URLs.
package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"os"
	"strconv"
	"time"

	"github.com/Izmno/groundwork/app"
	"github.com/Izmno/groundwork/conf"
	"github.com/jackc/pgx/v5"
	"github.com/minio/minio-go/v7"
	"github.com/nats-io/nats.go/jetstream"

	"github.com/Izmno/groundwork-tests/harness/faults"
	"github.com/Izmno/groundwork-tests/scenarios/thumbnailer/internal/platform"
)

// Config is the upload-api configuration. Variables start with UPLOAD_,
// except the shared dependency settings, which have absolute names.
type Config struct {
	HTTPAddr       string        `env:"HTTP_ADDR" default:":8080" desc:"API listen address"`
	AdminAddr      string        `env:"ADMIN_ADDR" default:":9090" desc:"Admin listen address (health, readiness, debug)"`
	MaxUploadBytes int64         `default:"20971520" desc:"Largest accepted upload in bytes"`
	PublishTimeout time.Duration `default:"2s" desc:"How long to wait for JetStream to acknowledge a job before answering 503"`
	PublicURL      string        `env:"PUBLIC_URL" default:"http://localhost:19900" desc:"Base URL of the object store for thumbnail links"`
	LogLevel       slog.Level    `desc:"Log level"`

	Lifecycle platform.Lifecycle `env:",inline"`
	Deps      platform.Deps      `env:",inline"`
	Debug     faults.Config      `env:",inline"`
}

var confOpts = []conf.Option{conf.Prefix("UPLOAD"), conf.Strict()}

var sizes = []int{128, 512, 1024}

func main() {
	if faults.ConfigCommand[Config](os.Args, confOpts...) {
		return
	}
	app.Main(run)
}

func run(ctx context.Context, a *app.App) error {
	cfg, err := conf.Load[Config](confOpts...)
	if err != nil {
		return err
	}
	logger := platform.Setup(a, cfg.LogLevel, cfg.Lifecycle)

	db := platform.NewDB(cfg.Deps, logger)
	store := platform.NewStore(cfg.Deps, logger)
	queue := platform.NewQueue(cfg.Deps, logger)
	h := &handler{cfg: cfg, db: db, store: store, queue: queue, logger: logger}

	api := http.NewServeMux()
	api.HandleFunc("POST /images", h.upload)
	api.HandleFunc("GET /images/{id}", h.get)

	admin := http.NewServeMux()
	platform.Health(admin, a, map[string]platform.Check{
		"postgres": db.Ping, "minio": store.Ping, "nats": queue.Ping,
	})

	// Admin first so it stops last; dependencies before the API so the API
	// stops before them. Debug services last (contract).
	a.Add(platform.NewHTTPServer("admin", cfg.AdminAddr, admin, logger))
	a.Add(db)
	a.Add(store)
	a.Add(queue)
	a.Add(platform.NewHTTPServer("api", cfg.HTTPAddr, api, logger))
	inj := faults.Register(a, cfg.Debug)
	admin.Handle("/debug/", inj.Handler())

	err = a.Run(ctx)
	faults.AfterRun(cfg.Debug, err)
	return err
}

type handler struct {
	cfg    Config
	db     *platform.DB
	store  *platform.Store
	queue  *platform.Queue
	logger *slog.Logger
}

func newID() string {
	b := make([]byte, 12)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func fail(w http.ResponseWriter, code int, msg string) {
	writeJSON(w, code, map[string]string{"error": msg})
}

func (h *handler) upload(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, h.cfg.MaxUploadBytes+1<<20)
	mr, err := r.MultipartReader()
	if err != nil {
		fail(w, http.StatusBadRequest, "multipart body required")
		return
	}
	var data []byte
	for {
		part, err := mr.NextPart()
		if err != nil {
			var mbe *http.MaxBytesError
			if errors.As(err, &mbe) {
				fail(w, http.StatusRequestEntityTooLarge, "upload too large")
				return
			}
			if err == io.EOF {
				break
			}
			fail(w, http.StatusBadRequest, "bad multipart body")
			return
		}
		if part.FormName() != "file" {
			continue
		}
		data, err = io.ReadAll(io.LimitReader(part, h.cfg.MaxUploadBytes+1))
		if err != nil {
			var mbe *http.MaxBytesError
			if errors.As(err, &mbe) {
				fail(w, http.StatusRequestEntityTooLarge, "upload too large")
				return
			}
			fail(w, http.StatusBadRequest, "cannot read upload")
			return
		}
		break
	}
	if data == nil {
		fail(w, http.StatusBadRequest, `form field "file" required`)
		return
	}
	if int64(len(data)) > h.cfg.MaxUploadBytes {
		fail(w, http.StatusRequestEntityTooLarge, "upload too large")
		return
	}
	ct := http.DetectContentType(data)
	if ct != "image/jpeg" && ct != "image/png" {
		fail(w, http.StatusUnsupportedMediaType, "JPEG or PNG required")
		return
	}

	ctx := r.Context()
	id := newID()
	key := "originals/" + id
	if _, err := h.store.Client.PutObject(ctx, h.store.Bucket, key, bytes.NewReader(data), int64(len(data)),
		minio.PutObjectOptions{ContentType: ct}); err != nil {
		h.logger.Error("store original", "id", id, "err", err)
		fail(w, http.StatusServiceUnavailable, "object storage unavailable")
		return
	}
	if _, err := h.db.Pool.Exec(ctx,
		`INSERT INTO images (id, status, content_type, size_bytes) VALUES ($1, 'pending', $2, $3)`,
		id, ct, len(data)); err != nil {
		h.logger.Error("insert row", "id", id, "err", err)
		h.cleanup(id, false)
		fail(w, http.StatusServiceUnavailable, "database unavailable")
		return
	}
	pctx, cancel := context.WithTimeout(ctx, h.cfg.PublishTimeout)
	defer cancel()
	if _, err := h.queue.JS.Publish(pctx, platform.JobSubject, []byte(id), jetstream.WithMsgID(id)); err != nil {
		// Never answer 202 for a job that JetStream did not acknowledge. The
		// publish may still have landed; the worker drops jobs whose row is
		// gone.
		h.logger.Error("publish job", "id", id, "err", err)
		h.cleanup(id, true)
		fail(w, http.StatusServiceUnavailable, "queue unavailable")
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]string{"id": id, "status": "pending"})
}

// cleanup removes what a failed upload left behind, best effort.
func (h *handler) cleanup(id string, row bool) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if row {
		if _, err := h.db.Pool.Exec(ctx, `DELETE FROM images WHERE id = $1`, id); err != nil {
			h.logger.Warn("cleanup row", "id", id, "err", err)
		}
	}
	if err := h.store.Client.RemoveObject(ctx, h.store.Bucket, "originals/"+id, minio.RemoveObjectOptions{}); err != nil {
		h.logger.Warn("cleanup original", "id", id, "err", err)
	}
}

func (h *handler) get(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var status string
	var reason *string
	var attempts int
	err := h.db.Pool.QueryRow(r.Context(),
		`SELECT status, reason, attempts FROM images WHERE id = $1`, id).Scan(&status, &reason, &attempts)
	if errors.Is(err, pgx.ErrNoRows) {
		fail(w, http.StatusNotFound, "no such image")
		return
	}
	if err != nil {
		h.logger.Error("get row", "id", id, "err", err)
		fail(w, http.StatusServiceUnavailable, "database unavailable")
		return
	}
	resp := map[string]any{"id": id, "status": status, "attempts": attempts}
	if reason != nil {
		resp["reason"] = *reason
	}
	if status == "ready" {
		urls := map[string]string{}
		for _, s := range sizes {
			urls[strconv.Itoa(s)] = h.cfg.PublicURL + "/" + h.store.Bucket + "/thumbs/" + id + "/" + strconv.Itoa(s) + ".webp"
		}
		resp["thumbnails"] = urls
	}
	writeJSON(w, http.StatusOK, resp)
}
