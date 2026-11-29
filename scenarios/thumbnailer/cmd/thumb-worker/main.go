// Command thumb-worker renders thumbnails for the Thumbnailer scenario.
//
// It pulls jobs from the THUMBS JetStream stream, downloads the original,
// renders 128, 512 and 1024 px WebP thumbnails, uploads them to
// thumbs/{id}/{size}.webp and marks the row ready. A job is acked only after
// the row is ready. A job that fails MaxDeliver times goes to the THUMBS_DLQ
// stream and the row becomes failed.
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"log/slog"
	"net/http"
	"os"
	"runtime"
	"runtime/debug"
	"strconv"
	"sync/atomic"
	"time"

	"github.com/HugoSmits86/nativewebp"
	"github.com/Izmno/groundwork/app"
	"github.com/Izmno/groundwork/conf"
	"github.com/jackc/pgx/v5"
	"github.com/minio/minio-go/v7"
	"github.com/nats-io/nats.go/jetstream"
	"golang.org/x/image/draw"

	"github.com/Izmno/groundwork-tests/harness/faults"
	"github.com/Izmno/groundwork-tests/scenarios/thumbnailer/internal/platform"
)

// Config is the thumb-worker configuration. Variables start with THUMB_,
// except the shared dependency settings, which have absolute names.
type Config struct {
	AdminAddr   string        `env:"ADMIN_ADDR" default:":9090" desc:"Admin listen address (health, readiness, metrics, debug)"`
	Concurrency int           `desc:"Jobs processed at once (0 means GOMAXPROCS)"`
	JobTimeout  time.Duration `default:"30s" desc:"Deadline for one job"`
	AckWait     time.Duration `default:"30s" desc:"JetStream AckWait for the consumer"`
	MaxDeliver  int           `default:"5" desc:"Attempts before a job is dead-lettered"`
	ExtraWork   time.Duration `desc:"Extra simulated processing time per job, standing in for large images"`
	LogLevel    slog.Level    `desc:"Log level"`

	// Not platform.Lifecycle: an embedded struct cannot have a different
	// default per binary, and the spec wants a 25s stop timeout here.
	StartTimeout time.Duration `desc:"Per-service start timeout (0 means none, the groundwork default)"`
	StopTimeout  time.Duration `default:"25s" desc:"Per-service stop timeout"`
	DrainDelay   time.Duration `default:"0s" desc:"Wait between the shutdown request and stopping services"`

	Deps      platform.Deps      `env:",inline"`
	Debug     faults.Config      `env:",inline"`
}

var confOpts = []conf.Option{conf.Prefix("THUMB"), conf.Strict()}

var sizes = []int{128, 512, 1024}

// poisonMarker makes the decoder panic when fault injection is on. Go's
// image decoders return errors on corrupt input rather than panicking, so a
// decoder panic has to be simulated.
var poisonMarker = []byte("GWT-POISON-PANIC")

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
	if cfg.Concurrency <= 0 {
		cfg.Concurrency = runtime.GOMAXPROCS(0)
	}
	logger := platform.Setup(a, cfg.LogLevel, platform.Lifecycle{
		StartTimeout: cfg.StartTimeout, StopTimeout: cfg.StopTimeout, DrainDelay: cfg.DrainDelay,
	})

	db := platform.NewDB(cfg.Deps, logger)
	store := platform.NewStore(cfg.Deps, logger)
	queue := platform.NewQueue(cfg.Deps, logger)
	w := &worker{cfg: cfg, db: db, store: store, queue: queue, logger: logger}
	pool := platform.NewPool("thumb-pool", cfg.Concurrency, func(ctx context.Context) (jetstream.Consumer, error) {
		return queue.JS.CreateOrUpdateConsumer(ctx, platform.Stream, jetstream.ConsumerConfig{
			Durable:       platform.Consumer,
			AckPolicy:     jetstream.AckExplicitPolicy,
			AckWait:       cfg.AckWait,
			MaxDeliver:    cfg.MaxDeliver,
			FilterSubject: platform.JobSubject,
			MaxAckPending: 10000,
		})
	}, w.handle, logger)
	w.pool = pool

	admin := http.NewServeMux()
	platform.Health(admin, a, map[string]platform.Check{
		"postgres": db.Ping, "minio": store.Ping, "nats": queue.Ping, "pool": pool.Ping,
	})
	admin.HandleFunc("GET /metrics", w.metrics)

	a.Add(platform.NewHTTPServer("admin", cfg.AdminAddr, admin, logger))
	a.Add(db)
	a.Add(store)
	a.Add(queue)
	a.Add(pool)
	inj := faults.Register(a, cfg.Debug)
	admin.Handle("/debug/", inj.Handler())

	logger.Info("worker configured", "concurrency", cfg.Concurrency, "job_timeout", cfg.JobTimeout.String(),
		"stop_timeout", cfg.StopTimeout.String(), "extra_work", cfg.ExtraWork.String())
	err = a.Run(ctx)
	faults.AfterRun(cfg.Debug, err)
	return err
}

type worker struct {
	cfg    Config
	db     *platform.DB
	store  *platform.Store
	queue  *platform.Queue
	pool   *platform.Pool
	logger *slog.Logger

	started, completed, retried, deadLettered, interrupted, panics, skipped atomic.Int64
}

// errSkip marks a job that needs no work: the row is gone or already ready.
var errSkip = errors.New("skip")

func (w *worker) handle(hard context.Context, msg jetstream.Msg) {
	id := string(msg.Data())
	attempt := uint64(1)
	if md, err := msg.Metadata(); err == nil {
		attempt = md.NumDelivered
	}
	w.started.Add(1)
	log := w.logger.With("id", id, "attempt", attempt)
	log.Debug("job started")

	ctx, cancel := context.WithTimeout(hard, w.cfg.JobTimeout)
	defer cancel()
	stopBeat := heartbeat(msg, w.cfg.AckWait/3)
	err := w.safeProcess(ctx, id, int(attempt))
	stopBeat()

	// Acks and nacks must reach the server even when ctx is canceled.
	ackCtx, ackCancel := context.WithTimeout(context.WithoutCancel(hard), 5*time.Second)
	defer ackCancel()
	switch {
	case err == nil:
		if aerr := msg.DoubleAck(ackCtx); aerr != nil {
			log.Warn("ack failed; the job will be redelivered", "err", aerr)
		}
		w.completed.Add(1)
		log.Info("job done")
	case errors.Is(err, errSkip):
		_ = msg.Ack()
		w.skipped.Add(1)
		log.Info("job skipped", "why", err.Error())
	case hard.Err() != nil:
		_ = msg.Nak()
		w.interrupted.Add(1)
		log.Warn("job interrupted by shutdown, nacked", "err", err)
	case int(attempt) >= w.cfg.MaxDeliver:
		w.deadLetter(ackCtx, log, id, int(attempt), err)
		_ = msg.Term()
	default:
		_ = msg.NakWithDelay(time.Duration(attempt) * time.Second)
		w.retried.Add(1)
		log.Warn("job failed, nacked for retry", "err", err)
	}
}

// heartbeat tells JetStream a long job is still alive so AckWait does not
// redeliver it to another worker while it runs.
func heartbeat(msg jetstream.Msg, every time.Duration) func() {
	if every <= 0 {
		return func() {}
	}
	done := make(chan struct{})
	go func() {
		t := time.NewTicker(every)
		defer t.Stop()
		for {
			select {
			case <-done:
				return
			case <-t.C:
				_ = msg.InProgress()
			}
		}
	}()
	return func() { close(done) }
}

// safeProcess recovers a panic per job, so a poison image fails its own job
// and not the process.
func (w *worker) safeProcess(ctx context.Context, id string, attempt int) (err error) {
	defer func() {
		if r := recover(); r != nil {
			w.panics.Add(1)
			w.logger.Error("job panicked", "id", id, "attempt", attempt, "panic", fmt.Sprint(r), "stack", string(debug.Stack()))
			err = fmt.Errorf("panic: %v", r)
		}
	}()
	return w.process(ctx, id, attempt)
}

func (w *worker) process(ctx context.Context, id string, attempt int) error {
	var status string
	err := w.db.Pool.QueryRow(ctx, `SELECT status FROM images WHERE id = $1`, id).Scan(&status)
	if errors.Is(err, pgx.ErrNoRows) {
		return fmt.Errorf("%w: no row for image", errSkip)
	}
	if err != nil {
		return fmt.Errorf("read row: %w", err)
	}
	if status == "ready" || status == "failed" {
		return fmt.Errorf("%w: already %s", errSkip, status)
	}
	if _, err := w.db.Pool.Exec(ctx,
		`UPDATE images SET status = 'processing', attempts = $2, updated_at = now() WHERE id = $1 AND status IN ('pending', 'processing')`,
		id, attempt); err != nil {
		return fmt.Errorf("mark processing: %w", err)
	}

	obj, err := w.store.Client.GetObject(ctx, w.store.Bucket, "originals/"+id, minio.GetObjectOptions{})
	if err != nil {
		return fmt.Errorf("get original: %w", err)
	}
	data, err := io.ReadAll(io.LimitReader(obj, 32<<20))
	obj.Close()
	if err != nil {
		return fmt.Errorf("read original: %w", err)
	}
	src, err := w.decode(data)
	if err != nil {
		return fmt.Errorf("decode: %w", err)
	}
	if w.cfg.ExtraWork > 0 {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(w.cfg.ExtraWork):
		}
	}
	for _, size := range sizes {
		if err := ctx.Err(); err != nil {
			return err
		}
		var buf bytes.Buffer
		if err := nativewebp.Encode(&buf, resize(src, size), nil); err != nil {
			return fmt.Errorf("encode %d: %w", size, err)
		}
		key := "thumbs/" + id + "/" + strconv.Itoa(size) + ".webp"
		if _, err := w.store.Client.PutObject(ctx, w.store.Bucket, key, &buf, int64(buf.Len()),
			minio.PutObjectOptions{ContentType: "image/webp"}); err != nil {
			return fmt.Errorf("put %s: %w", key, err)
		}
	}
	if _, err := w.db.Pool.Exec(ctx,
		`UPDATE images SET status = 'ready', reason = NULL, completions = completions + 1, updated_at = now() WHERE id = $1`,
		id); err != nil {
		return fmt.Errorf("mark ready: %w", err)
	}
	return nil
}

func (w *worker) decode(data []byte) (image.Image, error) {
	if w.cfg.Debug.Faults && bytes.Contains(data, poisonMarker) {
		var table []int
		_ = table[len(data)] // index out of range, like a decoder bug
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	return img, err
}

func resize(src image.Image, width int) image.Image {
	b := src.Bounds()
	h := max(1, b.Dy()*width/max(1, b.Dx()))
	dst := image.NewNRGBA(image.Rect(0, 0, width, h))
	draw.ApproxBiLinear.Scale(dst, dst.Bounds(), src, b, draw.Src, nil)
	return dst
}

func (w *worker) deadLetter(ctx context.Context, log *slog.Logger, id string, attempt int, cause error) {
	reason := cause.Error()
	body, _ := json.Marshal(map[string]any{"id": id, "attempts": attempt, "reason": reason})
	if _, err := w.queue.JS.Publish(ctx, platform.DLQSubject, body); err != nil {
		log.Error("dead-letter publish failed", "err", err)
	}
	if _, err := w.db.Pool.Exec(ctx,
		`UPDATE images SET status = 'failed', reason = $2, attempts = $3, updated_at = now() WHERE id = $1`,
		id, reason, attempt); err != nil {
		log.Error("mark failed", "err", err)
	}
	w.deadLettered.Add(1)
	log.Error("job dead-lettered", "reason", reason)
}

// metrics serves a few Prometheus text-format series by hand.
func (w *worker) metrics(rw http.ResponseWriter, r *http.Request) {
	var ms runtime.MemStats
	runtime.ReadMemStats(&ms)
	rw.Header().Set("Content-Type", "text/plain; version=0.0.4")
	line := func(name, typ string, v any) {
		fmt.Fprintf(rw, "# TYPE %s %s\n%s %v\n", name, typ, name, v)
	}
	line("thumb_jobs_in_flight", "gauge", w.pool.InFlight())
	line("thumb_concurrency", "gauge", w.cfg.Concurrency)
	line("thumb_jobs_started_total", "counter", w.started.Load())
	line("thumb_jobs_completed_total", "counter", w.completed.Load())
	line("thumb_jobs_retried_total", "counter", w.retried.Load())
	line("thumb_jobs_dead_lettered_total", "counter", w.deadLettered.Load())
	line("thumb_jobs_interrupted_total", "counter", w.interrupted.Load())
	line("thumb_jobs_skipped_total", "counter", w.skipped.Load())
	line("thumb_job_panics_total", "counter", w.panics.Load())
	if c := w.pool.Consumer(); c != nil {
		ctx, cancel := context.WithTimeout(r.Context(), time.Second)
		info, err := c.Info(ctx)
		cancel()
		if err == nil {
			line("thumb_queue_pending", "gauge", info.NumPending)
			line("thumb_queue_ack_pending", "gauge", info.NumAckPending)
			line("thumb_queue_redelivered", "gauge", info.NumRedelivered)
		}
	}
	line("go_goroutines", "gauge", runtime.NumGoroutine())
	line("go_memstats_heap_inuse_bytes", "gauge", ms.HeapInuse)
	line("go_memstats_sys_bytes", "gauge", ms.Sys)
}
